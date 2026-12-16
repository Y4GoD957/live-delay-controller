package main

import (
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/bluenviron/gortmplib"
	"github.com/bluenviron/gortmplib/pkg/message"
)

// sink is an RTMP server that checks timestamps and discards the media.
type sink struct {
	name string
	addr string

	mu        sync.Mutex
	ln        net.Listener
	conns     map[net.Conn]bool
	sessions  int
	packets   uint64
	backwards int           // DTS not strictly increasing within a session
	frame     time.Duration // published frame interval
	offGrid   int
	sharedPTS int // video frames presented in the slot of another frame
	maxDrift  time.Duration
	endDrift  time.Duration // signed: positive is ahead of the clock
	maxAhead  time.Duration // the furthest ahead, apart from how far behind
	maxSkew   time.Duration
	note      func(format string, args ...any) // when something leaves its range
	trace     *trace                           // only with -trace
}

type sinkStats struct {
	Sessions  int    `json:"sessions"`
	Packets   uint64 `json:"packets"`
	Backwards int    `json:"dtsViolations"`
	// MaxSkewMS is the largest gap between the audio and video timestamps
	// received one after the other, which is mostly interleaving. Pauses of the
	// whole stream do not count.
	MaxSkewMS int64 `json:"maxAudioVideoGapMS"`
	// OffGrid counts video timestamp steps that are not a whole number of
	// frames, which is what a delay change cut between two frames looks like.
	OffGrid int `json:"videoStepsOffFrameGrid"`
	// SharedSlots counts video frames whose presentation time falls in the frame
	// slot of an earlier one, counting slots from the first frame as a decoder at
	// a constant frame rate does. FFmpeg reports these as timestamps that do not
	// increase even when every decoding timestamp does (issue #48).
	SharedSlots int `json:"videoFramesSharingASlot"`
	// DriftMS is how far the video timestamps ran ahead of or behind the clock
	// since the session started: media sent too fast or too slowly.
	DriftMS int64 `json:"maxPacingDriftMS"`
	// EndDriftMS is the same at the last packet, positive when ahead of the
	// clock: a passing stall returns to zero, a pacing fault stays.
	EndDriftMS int64 `json:"lastPacingDriftMS"`
	// MaxAheadMS tells timestamps run ahead of the clock from media that
	// arrived late, which DriftMS counts alike
	MaxAheadMS int64 `json:"maxPacingAheadMS"`
}

// episode reports when a value leaves its range and when it comes back.
type episode struct{ out bool }

// add returns true when v goes above enter, and again when it falls below leave.
func (e *episode) add(v, enter, leave time.Duration) (changed bool) {
	switch {
	case !e.out && v > enter:
		e.out = true
	case e.out && v < leave:
		e.out = false
	default:
		return false
	}
	return true
}

func startSink(name, addr string, frame time.Duration) (*sink, error) {
	s := &sink{name: name, addr: addr, frame: frame, conns: map[net.Conn]bool{}}
	return s, s.up()
}

func (s *sink) up() error {
	ln, err := net.Listen("tcp", s.addr)
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.ln, s.addr = ln, ln.Addr().String()
	s.mu.Unlock()
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			s.mu.Lock()
			s.conns[conn] = true
			s.mu.Unlock()
			go s.handle(conn)
		}
	}()
	return nil
}

// gridSlack covers the millisecond rounding of RTMP timestamps; a cut half a
// frame off is further away than this at up to 120 frames per second.
const gridSlack = 3 * time.Millisecond

// offGrid reports whether a video step is not a whole number of frames.
func offGrid(step, frame time.Duration) bool {
	if frame <= 0 {
		return false
	}
	frames := (step + frame/2) / frame
	return (step - frames*frame).Abs() > gridSlack
}

// slotTracker numbers the presentation times of one session in frame slots, the
// way a decoder at a constant frame rate does, and notices a slot used twice.
type slotTracker struct {
	started bool
	origin  time.Duration
	used    map[int64]bool
	top     int64
}

// add reports whether pts falls in a slot that already holds a frame.
func (t *slotTracker) add(pts, frame time.Duration) bool {
	if frame <= 0 {
		return false
	}
	if !t.started {
		t.started, t.origin, t.used = true, pts, map[int64]bool{}
	}
	slot := int64((pts - t.origin + frame/2) / frame)
	dup := t.used[slot]
	t.used[slot] = true
	if slot > t.top {
		t.top = slot
		delete(t.used, slot-600) // frames reorder by a few places, not by seconds
	}
	return dup
}

// pacer compares the timestamps of one session with the clock.
type pacer struct {
	started bool
	dts     time.Duration
	at      time.Time
}

func (p *pacer) drift(dts time.Duration, now time.Time) time.Duration {
	if !p.started {
		p.started, p.dts, p.at = true, dts, now
		return 0
	}
	return dts - p.dts - now.Sub(p.at)
}

// pause is a jump of the timestamps that means both streams were silent.
const pause = 500 * time.Millisecond

// skewMeter follows the distance between audio and video timestamps. After a
// pause the first packet of one stream is far ahead of the last of the other,
// without anything being out of sync, so the comparison starts over.
type skewMeter struct {
	video, audio time.Duration
	started      [2]bool
	worst        time.Duration
	last         time.Duration // video ahead of audio at the last packet
}

func (m *skewMeter) add(isVideo bool, dts time.Duration) {
	var newest time.Duration
	if m.started[0] {
		newest = m.video
	}
	if m.started[1] {
		newest = max(newest, m.audio)
	}
	if (m.started[0] || m.started[1]) && dts-newest > pause {
		m.started = [2]bool{}
	}
	if isVideo {
		m.video, m.started[0] = dts, true
	} else {
		m.audio, m.started[1] = dts, true
	}
	m.last = 0
	if m.started[0] && m.started[1] {
		m.last = m.video - m.audio
		m.worst = max(m.worst, m.last.Abs())
	}
}

// down stops listening and drops publishers, like a platform outage.
func (s *sink) down() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ln.Close()
	for c := range s.conns {
		c.Close()
		delete(s.conns, c)
	}
}

func (s *sink) stats() sinkStats {
	s.mu.Lock()
	defer s.mu.Unlock()
	return sinkStats{s.sessions, s.packets, s.backwards, s.maxSkew.Milliseconds(), s.offGrid, s.sharedPTS,
		s.maxDrift.Milliseconds(), s.endDrift.Milliseconds(), s.maxAhead.Milliseconds()}
}

func (s *sink) handle(conn net.Conn) {
	defer conn.Close()
	sc := &gortmplib.ServerConn{RW: conn}
	if sc.Initialize() != nil || sc.AcceptConn() != nil || !sc.Publish || sc.AcceptAction() != nil {
		return
	}
	s.mu.Lock()
	s.sessions++
	tr := s.trace
	s.mu.Unlock()
	if tr != nil {
		tr.session(s.name)
	}

	var video, audio time.Duration = -1, -1
	var slots slotTracker
	var skew skewMeter
	var pace pacer
	var drifting, skewed episode
	for {
		msg, err := sc.Read()
		if err != nil {
			return
		}
		var last *time.Duration
		var dts time.Duration
		var sound []byte
		switch m := msg.(type) {
		case *message.Video:
			if m.PacketType != message.VideoPacketTypeAU {
				continue
			}
			last, dts = &video, m.DTS
			if slots.add(m.DTS+m.PTSDelta, s.frame) {
				s.mu.Lock()
				s.sharedPTS++
				s.mu.Unlock()
			}
		case *message.Audio:
			if m.AACType != message.AudioAACTypeAU {
				continue
			}
			last, dts, sound = &audio, m.DTS, m.AU
		default:
			continue
		}
		s.mu.Lock()
		s.packets++
		if dts <= *last {
			s.backwards++
		} else if last == &video && *last >= 0 && offGrid(dts-*last, s.frame) {
			s.offGrid++
		}
		*last = dts
		var driftNote, skewNote bool
		if last == &video {
			s.endDrift = pace.drift(dts, time.Now())
			s.maxDrift = max(s.maxDrift, s.endDrift.Abs())
			s.maxAhead = max(s.maxAhead, s.endDrift)
			driftNote = drifting.add(s.endDrift.Abs(), 500*time.Millisecond, 250*time.Millisecond)
		}
		skew.add(last == &video, dts)
		s.maxSkew = max(s.maxSkew, skew.worst)
		skewNote = skewed.add(skew.last.Abs(), 200*time.Millisecond, 100*time.Millisecond)
		drift, note, gapNow := s.endDrift, s.note, skew.last
		s.mu.Unlock()
		if tr != nil {
			tr.packet(s.name, last == &video, dts, drift, gapNow, sound)
		}
		if note != nil && driftNote {
			note("%s: video timestamps %+d ms from the clock (at %v)", s.name, drift.Milliseconds(), dts.Round(time.Millisecond))
		}
		if note != nil && skewNote {
			note("%s: video %+d ms ahead of audio (at %v)", s.name, skew.last.Milliseconds(), dts.Round(time.Millisecond))
		}
	}
}

// proxy forwards TCP to a sink and injects network trouble.
type proxy struct {
	target string
	ln     net.Listener

	latency atomic.Int64 // added to every chunk, in nanoseconds
	rate    atomic.Int64 // bytes per second toward the sink; 0 is unlimited
	stalled atomic.Bool

	mu    sync.Mutex
	conns []net.Conn
}

func startProxy(target string) (*proxy, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	p := &proxy{target: target, ln: ln}
	go p.accept()
	return p, nil
}

func (p *proxy) accept() {
	for {
		in, err := p.ln.Accept()
		if err != nil {
			return
		}
		out, err := net.Dial("tcp", p.target)
		if err != nil {
			in.Close()
			continue
		}
		p.mu.Lock()
		p.conns = append(p.conns, in, out)
		p.mu.Unlock()
		go p.pipe(out, in, true)
		go p.pipe(in, out, false)
	}
}

func (p *proxy) pipe(dst, src net.Conn, upload bool) {
	defer dst.Close()
	defer src.Close()
	buf := make([]byte, 16<<10)
	for {
		n, err := src.Read(buf)
		if n > 0 {
			for upload && p.stalled.Load() {
				time.Sleep(100 * time.Millisecond)
			}
			time.Sleep(time.Duration(p.latency.Load()))
			if rate := p.rate.Load(); upload && rate > 0 {
				time.Sleep(time.Duration(n) * time.Second / time.Duration(rate))
			}
			if _, werr := dst.Write(buf[:n]); werr != nil {
				return
			}
		}
		if err != nil {
			return
		}
	}
}

// reset closes every connection abruptly.
func (p *proxy) reset() {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, c := range p.conns {
		c.Close()
	}
	p.conns = nil
}

func (p *proxy) heal() {
	p.latency.Store(0)
	p.rate.Store(0)
	p.stalled.Store(false)
}

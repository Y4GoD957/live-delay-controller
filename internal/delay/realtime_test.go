package delay

import (
	"fmt"
	"testing"
	"time"

	"github.com/Y4GoD957/live-delay-controller/internal/buffer"
	"github.com/Y4GoD957/live-delay-controller/internal/media"
)

// A source with the timing of the failed soaks: 720p60 video and 48 kHz AAC
// audio, every timestamp a whole millisecond as RTMP carries them.
const (
	v60 = time.Second / 60
	a48 = 1024 * time.Second / 48000
)

type cover60 struct{ n int }

func (c *cover60) FrameInterval() time.Duration { return v60 }
func (c *cover60) AudioInterval() time.Duration { return a48 }
func (c *cover60) Restart()                     { c.n = 0 }
func (c *cover60) Audio() *media.Packet         { return &media.Packet{Kind: media.KindAudio} }
func (c *cover60) Video(time.Duration) *media.Packet {
	p := &media.Packet{Kind: media.KindVideo, Keyframe: c.n%120 == 0}
	c.n++
	return p
}

type realSim struct {
	buf    *buffer.Buffer
	engine *Engine
	now    time.Time
	v, a   int
	out    []sent
	cfg    *media.Config
}

func newRealSim() *realSim {
	buf := buffer.New(buffer.Limits{MaxAge: 11 * time.Minute, MaxBytes: 1 << 40})
	s := &realSim{buf: buf, engine: New(buf, 10*time.Minute, t0), now: t0, cfg: &media.Config{}}
	s.engine.SetCover(func(*media.Config, time.Duration) (Cover, error) { return &cover60{}, nil }, true)
	return s
}

func ms(d time.Duration) time.Duration { return d.Round(time.Millisecond) }

// run advances the virtual clock in 1 ms steps, publishing as a real encoder does.
func (s *realSim) run(d time.Duration) {
	for end := s.now.Add(d); s.now.Before(end); s.now = s.now.Add(time.Millisecond) {
		at := s.now.Sub(t0)
		// interleaved by timestamp, as a publisher sends even a backlog
		for {
			video, audio := ms(time.Duration(s.v)*v60), ms(time.Duration(s.a)*a48)
			switch {
			case video <= at && video <= audio:
				off := 50 * time.Millisecond
				s.buf.Append(&media.Packet{Kind: media.KindVideo, Session: 1, DTS: video, PTSOffset: off,
					Keyframe: s.v%120 == 0, Data: []byte{1}, Arrival: s.now, Config: s.cfg})
				s.v++
				continue
			case audio <= at:
				s.buf.Append(&media.Packet{Kind: media.KindAudio, Session: 1, DTS: audio,
					Data: []byte{1}, Arrival: s.now, Config: s.cfg})
				s.a++
				continue
			}
			break
		}
		frames, _ := s.engine.Poll(s.now)
		for _, f := range frames {
			s.out = append(s.out, sent{f, s.now})
		}
	}
}

// gridOrigin is the first video timestamp of the stream: a decoder at a constant
// frame rate counts slots from there.
var gridOrigin time.Duration

// gridSlot is the frame number a decoder gives a timestamp: the nearest, since a
// source whose timestamps are whole milliseconds is up to half a millisecond off.
func gridSlot(d time.Duration) int64 {
	d -= gridOrigin
	return (int64(d)*60 + int64(time.Second)/2) / int64(time.Second)
}

// collisions counts consecutive frames of one kind that land on the same value
// once converted: to whole milliseconds, and to the frame grid a decoder uses.
func collisions(out []sent, kind media.Kind) (ms1, grid, n int) {
	var prev time.Duration
	first := true
	for _, f := range out {
		if f.Packet.Kind != kind {
			continue
		}
		n++
		if !first {
			if f.DTS.Milliseconds() == prev.Milliseconds() {
				ms1++
			}
			if gridSlot(f.DTS) == gridSlot(prev) {
				grid++
			}
		}
		prev, first = f.DTS, false
	}
	return
}

// Protection raised from an applied delay, with the timing of the failed soaks.
// It reports what the output looks like instead of assuming: see issue #48.
func TestProtectionFromAnAppliedDelayAtSoakTiming(t *testing.T) {
	for _, protection := range []time.Duration{60 * time.Second, 120 * time.Second, 300 * time.Second, 600 * time.Second} {
		t.Run(protection.String(), func(t *testing.T) {
			s := newRealSim()
			s.run(10 * time.Second)
			if err := s.engine.SetDelay(30*time.Second, s.now); err != nil {
				t.Fatal(err)
			}
			s.run(80 * time.Second)
			before := len(s.out)
			if err := s.engine.Protect(protection, s.now); err != nil {
				t.Fatal(err)
			}
			s.run(protection + 120*time.Second)

			after := s.out[before:]
			for _, kind := range []media.Kind{media.KindVideo, media.KindAudio} {
				m, g, n := collisions(after, kind)
				t.Logf("kind %d: %d frames, %d equal in whole ms, %d on the same 1/60 s grid slot", kind, n, m, g)
				if m != 0 {
					t.Errorf("kind %d: %d consecutive frames became equal in milliseconds", kind, m)
				}
			}
			var cov int
			for _, f := range after {
				if f.Cover && f.Packet.Kind == media.KindVideo {
					cov++
				}
			}
			t.Logf("cover video frames: %d (%.1f s); status %+v", cov, float64(cov)/60, fmt.Sprint(s.engine.Status(s.now).Protection))
		})
	}
}

// The rewind: delay lowered after a higher one, then protection raised again to the
// higher value. The history is still there, so the engine jumps back to a keyframe
// of older content, the transition that preceded the failures of issue #48. The
// decoder grid is checked for several phases of the 16/17 ms source timestamps.
func TestProtectionRaisedAgainAfterLoweringKeepsTheFrameGrid(t *testing.T) {
	worst := 0
	for phase := range 24 {
		s := newRealSim()
		s.run(5 * time.Second)
		if err := s.engine.SetDelay(60*time.Second, s.now); err != nil {
			t.Fatal(err)
		}
		s.run(90 * time.Second)
		if err := s.engine.SetDelay(30*time.Second, s.now); err != nil {
			t.Fatal(err)
		}
		s.run(40*time.Second + time.Duration(phase)*time.Millisecond*3)
		before := len(s.out)
		if err := s.engine.Protect(60*time.Second, s.now); err != nil {
			t.Fatal(err)
		}
		s.run(150 * time.Second)
		for _, f := range s.out {
			if f.Packet.Kind == media.KindVideo {
				gridOrigin = f.DTS
				break
			}
		}
		jumps, ptsDup := 0, 0
		seen := map[int64]bool{}
		var prevSrc time.Duration
		for i, f := range s.out[before:] {
			if f.Packet.Kind != media.KindVideo || f.Cover {
				continue
			}
			if i > 0 && (f.Packet.DTS < prevSrc || f.Packet.DTS-prevSrc > 40*time.Millisecond) {
				jumps++
			}
			prevSrc = f.Packet.DTS
			slot := gridSlot(f.DTS + f.Packet.PTSOffset)
			if seen[slot] {
				ptsDup++
			}
			seen[slot] = true
		}
		t.Logf("phase %2d: %d jumps in source position, %d presentation slots used twice", phase, jumps, ptsDup)
		_, g, n := collisions(s.out[before:], media.KindVideo)
		if g > worst {
			worst = g
		}
		t.Logf("phase %2d: %d video frames after the change, %d on a shared grid slot", phase, n, g)
	}
	if worst != 0 {
		t.Errorf("up to %d frames shared a decoder grid slot", worst)
	}
}

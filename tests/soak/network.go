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
	backwards int // DTS not strictly increasing within a session
	maxSkew   time.Duration
}

type sinkStats struct {
	Sessions  int    `json:"sessions"`
	Packets   uint64 `json:"packets"`
	Backwards int    `json:"dtsViolations"`
	// MaxSkewMS is the largest gap between the audio and video timestamps
	// received one after the other, which is mostly interleaving.
	MaxSkewMS int64 `json:"maxAudioVideoGapMS"`
}

func startSink(name, addr string) (*sink, error) {
	s := &sink{name: name, addr: addr, conns: map[net.Conn]bool{}}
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
	return sinkStats{s.sessions, s.packets, s.backwards, s.maxSkew.Milliseconds()}
}

func (s *sink) handle(conn net.Conn) {
	defer conn.Close()
	sc := &gortmplib.ServerConn{RW: conn}
	if sc.Initialize() != nil || sc.AcceptConn() != nil || !sc.Publish || sc.AcceptAction() != nil {
		return
	}
	s.mu.Lock()
	s.sessions++
	s.mu.Unlock()

	var video, audio time.Duration = -1, -1
	for {
		msg, err := sc.Read()
		if err != nil {
			return
		}
		var last *time.Duration
		var dts time.Duration
		switch m := msg.(type) {
		case *message.Video:
			if m.PacketType != message.VideoPacketTypeAU {
				continue
			}
			last, dts = &video, m.DTS
		case *message.Audio:
			if m.AACType != message.AudioAACTypeAU {
				continue
			}
			last, dts = &audio, m.DTS
		default:
			continue
		}
		s.mu.Lock()
		s.packets++
		if dts <= *last {
			s.backwards++
		}
		*last = dts
		if video >= 0 && audio >= 0 {
			s.maxSkew = max(s.maxSkew, (video - audio).Abs())
		}
		s.mu.Unlock()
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

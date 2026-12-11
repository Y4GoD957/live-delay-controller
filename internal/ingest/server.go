// Package ingest accepts the local RTMP publisher (OBS) and turns its messages
// into media packets.
package ingest

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/bluenviron/gortmplib"
	"github.com/bluenviron/gortmplib/pkg/message"

	"github.com/Y4GoD957/live-delay-controller/internal/media"
)

const ioTimeout = 10 * time.Second

// Config configures the ingest endpoint.
type Config struct {
	App       string // application name in rtmp://host:port/<app>
	StreamKey string // required stream key; empty accepts any
}

// Status describes the current publisher.
type Status struct {
	Publishing    bool
	Since         time.Time
	BytesReceived uint64
	LastError     string
	// KeyframeInterval is the distance between the last two video keyframes,
	// which is where a delay change can happen. Zero until there are two.
	KeyframeInterval time.Duration
}

// Server accepts one publisher at a time.
type Server struct {
	cfg  Config
	sink func(*media.Packet)
	log  *slog.Logger

	mu      sync.Mutex
	session uint64
	active  *gortmplib.ServerConn
	since   time.Time
	lastErr string

	keyed    bool          // a keyframe was seen in this session
	lastKey  time.Duration // its timestamp
	interval time.Duration
}

// New returns a server that hands every received packet to sink. sink is called
// from a single goroutine and must not block.
func New(cfg Config, sink func(*media.Packet), log *slog.Logger) *Server {
	return &Server{cfg: cfg, sink: sink, log: log}
}

// Status returns a snapshot of the ingest state.
func (s *Server) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()

	st := Status{LastError: s.lastErr}
	if s.active != nil {
		st.Publishing = true
		st.Since = s.since
		st.KeyframeInterval = s.interval
		st.BytesReceived = s.active.BytesReceived()
	}
	return st
}

// Serve accepts connections until ctx is cancelled. It closes the listener.
func (s *Server) Serve(ctx context.Context, ln net.Listener) error {
	var wg sync.WaitGroup
	defer wg.Wait()

	stop := context.AfterFunc(ctx, func() { ln.Close() })
	defer stop()

	for {
		conn, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("accept ingest connection: %w", err)
		}

		wg.Add(1)
		go func() {
			defer wg.Done()
			defer conn.Close()
			stopConn := context.AfterFunc(ctx, func() { conn.Close() })
			defer stopConn()

			err := s.handle(conn)
			if err != nil && ctx.Err() == nil && !errors.Is(err, io.EOF) {
				s.log.Warn("ingest connection closed", "remote", conn.RemoteAddr().String(), "error", err)
				s.mu.Lock()
				s.lastErr = err.Error()
				s.mu.Unlock()
			}
		}()
	}
}

func (s *Server) handle(conn net.Conn) error {
	if err := conn.SetDeadline(time.Now().Add(ioTimeout)); err != nil {
		return err
	}

	sc := &gortmplib.ServerConn{RW: conn}
	if err := sc.Initialize(); err != nil {
		return fmt.Errorf("handshake: %w", err)
	}
	if err := sc.AcceptConn(); err != nil {
		return fmt.Errorf("connect: %w", err)
	}

	if !sc.Publish {
		return errors.Join(errors.New("playback is not supported"), sc.RejectAction())
	}
	if !s.authorized(sc.URL.Path) {
		return errors.Join(errors.New("wrong application or stream key"), sc.RejectAction())
	}

	session, ok := s.claim(sc)
	if !ok {
		return errors.Join(errors.New("another publisher is already connected"), sc.RejectAction())
	}
	defer s.release()

	if err := sc.AcceptAction(); err != nil {
		return fmt.Errorf("publish: %w", err)
	}
	s.log.Info("publisher connected", "remote", conn.RemoteAddr().String(), "session", session)
	defer s.log.Info("publisher disconnected", "session", session)

	d := &demuxer{session: session}
	for {
		if err := conn.SetDeadline(time.Now().Add(ioTimeout)); err != nil {
			return err
		}
		msg, err := sc.Read()
		if err != nil {
			return err
		}
		if cmd, ok := msg.(*message.CommandAMF0); ok && (cmd.Name == "deleteStream" || cmd.Name == "FCUnpublish") {
			return nil
		}

		p, err := d.demux(msg, time.Now())
		if err != nil {
			return err
		}
		if p != nil {
			s.observe(p)
			s.sink(p)
		}
	}
}

// observe measures the keyframe interval of what is being received.
func (s *Server) observe(p *media.Packet) {
	if !p.IsVideoKeyframe() {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.keyed && p.DTS > s.lastKey {
		s.interval = p.DTS - s.lastKey
	}
	s.keyed, s.lastKey = true, p.DTS
}

func (s *Server) authorized(path string) bool {
	app, key, _ := strings.Cut(strings.Trim(path, "/"), "/")
	if app != s.cfg.App {
		return false
	}
	return s.cfg.StreamKey == "" || subtle.ConstantTimeCompare([]byte(key), []byte(s.cfg.StreamKey)) == 1
}

func (s *Server) claim(sc *gortmplib.ServerConn) (uint64, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.active != nil {
		return 0, false
	}
	s.active = sc
	s.since = time.Now()
	s.lastErr = ""
	s.keyed, s.interval = false, 0
	s.session++
	return s.session, true
}

func (s *Server) release() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.active = nil
}

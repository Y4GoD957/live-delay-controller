package e2e

import (
	"crypto/sha256"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/bluenviron/gortmplib"
	"github.com/bluenviron/gortmplib/pkg/message"

	"github.com/Y4GoD957/live-delay-controller/internal/media"
)

type hash = [sha256.Size]byte

type received struct {
	kind     media.Kind
	dts      time.Duration
	hash     hash
	at       time.Time
	keyframe bool
}

// recorder is a minimal RTMP server that records everything published to it.
type recorder struct {
	ln net.Listener

	mu       sync.Mutex
	sessions int
	closed   int
	packets  []received
	conn     net.Conn
}

func newRecorder(t *testing.T, addr string) *recorder {
	t.Helper()
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatalf("recorder listen: %v", err)
	}
	r := &recorder{ln: ln}
	t.Cleanup(r.close)

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go r.handle(conn)
		}
	}()
	return r
}

func (r *recorder) url() string {
	return "rtmp://" + r.ln.Addr().String() + "/live"
}

// close stops listening and drops the current publisher, like a platform outage.
func (r *recorder) close() {
	r.ln.Close()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.conn != nil {
		r.conn.Close()
	}
}

func (r *recorder) snapshot() (sessions, closed int, packets []received) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.sessions, r.closed, append([]received(nil), r.packets...)
}

func (r *recorder) handle(conn net.Conn) {
	defer conn.Close()

	sc := &gortmplib.ServerConn{RW: conn}
	if sc.Initialize() != nil || sc.AcceptConn() != nil || !sc.Publish || sc.AcceptAction() != nil {
		return
	}

	r.mu.Lock()
	r.sessions++
	r.conn = conn
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		r.closed++
		r.mu.Unlock()
	}()

	for {
		msg, err := sc.Read()
		if err != nil {
			return
		}

		var p received
		switch m := msg.(type) {
		case *message.Video:
			if m.PacketType != message.VideoPacketTypeAU {
				continue
			}
			p = received{kind: media.KindVideo, dts: m.DTS, hash: sha256.Sum256(m.AU),
				keyframe: m.FrameType == message.VideoFrameTypeKeyFrame}
		case *message.Audio:
			if m.AACType != message.AudioAACTypeAU {
				continue
			}
			p = received{kind: media.KindAudio, dts: m.DTS, hash: sha256.Sum256(m.AU)}
		default:
			continue
		}
		p.at = time.Now()

		r.mu.Lock()
		r.packets = append(r.packets, p)
		r.mu.Unlock()
	}
}

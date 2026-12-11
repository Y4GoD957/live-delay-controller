package ingest

// The ingest port is the one place that parses bytes sent by another program.
// A panic there would end the application and the broadcast with it.

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/bluenviron/gortmplib"
	"github.com/bluenviron/gortmplib/pkg/codecs"
	"github.com/bluenviron/mediacommon/v2/pkg/codecs/mpeg4audio"

	"github.com/Y4GoD957/live-delay-controller/internal/media"
)

type recorder struct {
	net.Conn
	mu   *sync.Mutex
	read *bytes.Buffer
}

func (r recorder) Read(p []byte) (int, error) {
	n, err := r.Conn.Read(p)
	r.mu.Lock()
	r.read.Write(p[:n])
	r.mu.Unlock()
	return n, err
}

// replay hands recorded bytes to the server and discards its answers.
type replay struct {
	net.Conn
	in io.Reader
}

func (r replay) Read(p []byte) (int, error)  { return r.in.Read(p) }
func (r replay) Write(p []byte) (int, error) { return len(p), nil }
func (r replay) SetDeadline(time.Time) error { return nil }
func (r replay) RemoteAddr() net.Addr        { return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)} }
func (r replay) Close() error                { return nil }

// session records what a real client sends while publishing video and audio.
func session(tb testing.TB) []byte {
	tb.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		tb.Fatal(err)
	}
	defer l.Close()
	var mu sync.Mutex
	var recorded bytes.Buffer
	packets := make(chan struct{}, 64)
	s := New(Config{App: "live"}, func(*media.Packet) { packets <- struct{}{} }, slog.New(slog.DiscardHandler))
	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, err := l.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_ = s.handle(recorder{Conn: conn, mu: &mu, read: &recorded})
	}()

	u, err := url.Parse("rtmp://" + l.Addr().String() + "/live/key")
	if err != nil {
		tb.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	client := &gortmplib.Client{URL: u, Publish: true}
	if err := client.Initialize(ctx); err != nil {
		tb.Fatal(err)
	}
	video := &gortmplib.Track{Codec: &codecs.H264{
		SPS: []byte{0x67, 0x42, 0xc0, 0x28, 0xd9, 0x00, 0x78, 0x02, 0x27, 0xe5, 0x84, 0x00, 0x00, 0x03, 0x00, 0x04, 0x00, 0x00, 0x03, 0x00, 0xf0, 0x3c, 0x60, 0xc9, 0x20},
		PPS: []byte{0x68, 0xce, 0x3c, 0x80},
	}}
	audio := &gortmplib.Track{Codec: &codecs.MPEG4Audio{Config: &mpeg4audio.AudioSpecificConfig{
		Type: mpeg4audio.ObjectTypeAACLC, SampleRate: 48000, ChannelConfig: 2, ChannelCount: 2,
	}}}
	w := &gortmplib.Writer{Conn: client, Tracks: []*gortmplib.Track{video, audio}}
	if err := w.Initialize(); err != nil {
		tb.Fatal(err)
	}
	for i := range 4 {
		at := time.Duration(i) * 33 * time.Millisecond
		if err := w.WriteH264(video, at, at, [][]byte{{0x65, 0x88, 0x84, byte(i)}}); err != nil {
			tb.Fatal(err)
		}
		if err := w.WriteMPEG4Audio(audio, at, []byte{0x21, 0x10, 0x04}); err != nil {
			tb.Fatal(err)
		}
	}
	for range 8 {
		select {
		case <-packets:
		case <-ctx.Done():
			tb.Fatal("the recorded session never arrived")
		}
	}
	client.Close()
	<-done
	mu.Lock()
	defer mu.Unlock()
	return bytes.Clone(recorded.Bytes())
}

func FuzzPublisher(f *testing.F) {
	whole := session(f)
	f.Add(whole)
	f.Add(whole[:len(whole)/2])
	// the handshake is fixed in size: also start the search right after it
	f.Fuzz(func(t *testing.T, data []byte) {
		received := 0
		s := New(Config{App: "live"}, func(p *media.Packet) {
			if p.Config == nil {
				t.Error("media without its configuration reached the buffer")
			}
			received++
		}, slog.New(slog.DiscardHandler))
		_ = s.handle(replay{in: bytes.NewReader(data)}) // any error is fine, a panic is not
		if s.Status().Publishing {
			t.Error("the publisher slot was not released")
		}
	})
}

// The recorded bytes are only a useful starting point if replaying them works.
func TestRecordedSessionReplays(t *testing.T) {
	data := session(t)
	received := 0
	s := New(Config{App: "live"}, func(*media.Packet) { received++ }, slog.New(slog.DiscardHandler))
	_ = s.handle(replay{in: bytes.NewReader(data)})
	if received != 8 {
		t.Fatalf("%d packets from %d bytes", received, len(data))
	}
}

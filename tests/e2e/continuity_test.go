// Package e2e exercises the whole pipeline with FFmpeg as the publisher and
// local RTMP servers as destinations. It never contacts a real platform.
package e2e

import (
	"bytes"
	"context"
	"crypto/sha256"
	"io"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Y4GoD957/live-delay-controller/internal/app"
	"github.com/Y4GoD957/live-delay-controller/internal/delay"
	"github.com/Y4GoD957/live-delay-controller/internal/ingest"
	"github.com/Y4GoD957/live-delay-controller/internal/media"
	"github.com/Y4GoD957/live-delay-controller/internal/output"
)

const (
	keyframeInterval = 2 * time.Second
	// "ffmpeg" may be a launcher (as installed by Chocolatey): killing it leaves
	// the real process holding the output pipe, and Wait would block forever
	pipeTimeout = 2 * time.Second
)

func requireFFmpeg(t *testing.T) {
	t.Helper()
	if testing.Short() {
		t.Skip("end-to-end test skipped in short mode")
	}
	for _, tool := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s not found on PATH", tool)
		}
	}
}

func freeAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().String()
}

// source remembers when every ingested packet arrived, keyed by content.
type source struct {
	mu      sync.Mutex
	packets map[hash]*media.Packet
	repeats map[hash]bool
}

func (s *source) observe(p *media.Packet) {
	h := sha256.Sum256(p.Data)
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.packets[h]; ok {
		s.repeats[h] = true
	}
	s.packets[h] = p
}

func (s *source) lookup(h hash) (*media.Packet, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.packets[h]
	return p, ok && !s.repeats[h]
}

type harness struct {
	t        *testing.T
	pipeline *app.Pipeline
	source   *source
	rtmpURL  string
	// verticalURL is where the second video is published, with two lanes
	verticalURL string
}

func newHarness(t *testing.T, options ...func(*app.Options)) *harness {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	if testing.Verbose() {
		log = slog.New(slog.NewTextHandler(os.Stderr, nil))
	}

	src := &source{packets: map[hash]*media.Packet{}, repeats: map[hash]bool{}}
	opts := app.Options{
		Ingest:   ingest.Config{App: "live"},
		MaxDelay: time.Minute,
		MaxBytes: 256 << 20,
		Retry:    output.Policy{InitialBackoff: 200 * time.Millisecond, MaxBackoff: time.Second},
		Logger:   log,
		OnIngest: src.observe,
	}
	for _, o := range options {
		o(&opts)
	}
	pipeline := app.New(opts)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var second net.Listener
	verticalURL := ""
	if opts.Second {
		if second, err = net.Listen("tcp", "127.0.0.1:0"); err != nil {
			t.Fatal(err)
		}
		verticalURL = "rtmp://" + second.Addr().String() + "/live/vertical"
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- pipeline.RunLanes(ctx, ln, second) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("pipeline: %v", err)
		}
	})

	return &harness{t: t, pipeline: pipeline, source: src, rtmpURL: "rtmp://" + ln.Addr().String() + "/live/obs",
		verticalURL: verticalURL}
}

// publish starts FFmpeg sending a test pattern with a running timer and noise
// audio (unique frames, so content can be traced), encoded like OBS would.
func (h *harness) publish() {
	h.t.Helper()
	h.publishTo(h.rtmpURL, "1280x720")
}

func (h *harness) publishTo(url, size string) {
	h.t.Helper()
	// Paced like -re but without its initial burst of half a second: media made
	// faster than real time is held by the engine until the clock reaches it,
	// which showed as extra delay whenever a loaded computer put off the jump
	// that removes it.
	cmd := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-readrate", "1", "-readrate_initial_burst", "0.001",
		"-f", "lavfi", "-i", "testsrc2=size="+size+":rate=30",
		"-f", "lavfi", "-i", "anoisesrc=sample_rate=48000:amplitude=0.2",
		"-c:v", "libx264", "-preset", "veryfast", "-pix_fmt", "yuv420p", "-b:v", "3M",
		"-g", "60", "-keyint_min", "60", "-sc_threshold", "0", "-bf", "2",
		"-c:a", "aac", "-b:a", "160k", "-ac", "2",
		"-f", "flv", url)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	cmd.WaitDelay = pipeTimeout
	if err := cmd.Start(); err != nil {
		h.t.Fatal(err)
	}
	h.t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		if h.t.Failed() {
			h.t.Logf("publisher stderr: %s", stderr.String())
		}
	})
}

func (h *harness) add(id, url string) {
	h.t.Helper()
	err := h.pipeline.Outputs.Set(output.Destination{ID: id, Name: id, URL: url, StreamKey: "test-key", Enabled: true})
	if err != nil {
		h.t.Fatal(err)
	}
}

func (h *harness) status(id string) output.Status {
	h.t.Helper()
	for _, s := range h.pipeline.Outputs.Statuses() {
		if s.ID == id {
			return s
		}
	}
	h.t.Fatalf("no output %s", id)
	return output.Status{}
}

// change requests a delay and waits until the engine reports it applied.
func (h *harness) change(d, timeout time.Duration) {
	h.t.Helper()
	// zero is "return to live", asked for by name: it also ends protection
	if d == 0 {
		h.pipeline.Engine.GoLive(time.Now())
	} else if err := h.pipeline.Engine.SetDelay(d, time.Now()); err != nil {
		h.t.Fatal(err)
	}
	want := delay.StateDelayed
	if d == 0 {
		want = delay.StateLive
	}

	start := time.Now()
	for time.Since(start) < timeout {
		if st := h.pipeline.Engine.Status(time.Now()); st.State == want {
			h.t.Logf("delay %v applied after %v", d, time.Since(start).Round(10*time.Millisecond))
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	h.t.Fatalf("delay %v not applied within %v: %+v", d, timeout, h.pipeline.Engine.Status(time.Now()))
}

// measuredDelay returns how long the most recent video packets spent between
// ingest and the destination.
func (h *harness) measuredDelay(r *recorder) (lowest, highest time.Duration) {
	h.t.Helper()
	_, _, packets := r.snapshot()
	n := 0
	for i := len(packets) - 1; i >= 0 && n < 30; i-- {
		p := packets[i]
		src, ok := h.source.lookup(p.hash)
		if p.kind != media.KindVideo || !ok {
			continue
		}
		d := p.at.Sub(src.Arrival)
		if n == 0 || d < lowest {
			lowest = d
		}
		highest = max(highest, d)
		n++
	}
	if n < 30 {
		h.t.Fatalf("only %d traceable video packets", n)
	}
	return lowest, highest
}

func (h *harness) expectDelay(r *recorder, want time.Duration) {
	h.t.Helper()
	time.Sleep(1500 * time.Millisecond)
	lo, hi := h.measuredDelay(r)
	h.t.Logf("requested %v, measured at destination %v..%v", want, lo.Round(time.Millisecond), hi.Round(time.Millisecond))
	if lo < want-100*time.Millisecond || hi > want+300*time.Millisecond {
		h.t.Fatalf("measured delay %v..%v, want %v", lo, hi, want)
	}
}

// checkStream verifies monotonic timestamps and audio/video synchronization as
// seen by the destination.
func (h *harness) checkStream(packets []received) {
	h.t.Helper()

	last := map[media.Kind]time.Duration{}
	var videoOffset time.Duration // output DTS minus source DTS
	haveOffset := false
	var worstSkew time.Duration
	checked := 0

	for i, p := range packets {
		if prev, ok := last[p.kind]; ok && p.dts <= prev {
			h.t.Fatalf("packet %d: DTS of stream %d went from %v to %v", i, p.kind, prev, p.dts)
		}
		last[p.kind] = p.dts

		src, ok := h.source.lookup(p.hash)
		if !ok {
			continue
		}
		offset := p.dts - src.DTS
		if p.kind == media.KindVideo {
			if haveOffset && (offset-videoOffset).Abs() > 2*time.Millisecond && !p.keyframe {
				h.t.Fatalf("packet %d: timeline jumped on a non-keyframe", i)
			}
			videoOffset, haveOffset = offset, true
			continue
		}
		// audio sent just after a cut may precede the video of its segment
		if haveOffset && (offset-videoOffset).Abs() < 500*time.Millisecond {
			worstSkew = max(worstSkew, (offset - videoOffset).Abs())
			checked++
		}
	}

	h.t.Logf("A/V offset difference: worst %v over %d audio packets", worstSkew, checked)
	if checked == 0 || worstSkew > 2*time.Millisecond {
		h.t.Fatalf("audio and video lost synchronization")
	}
}

func decodeCheck(t *testing.T, path string) {
	t.Helper()
	out, err := exec.Command("ffmpeg", "-hide_banner", "-v", "error", "-i", path, "-f", "null", "-").CombinedOutput()
	if err != nil || len(out) > 0 {
		t.Fatalf("decoding the recording reported errors (%v):\n%s", err, out)
	}

	for _, stream := range []string{"v:0", "a:0"} {
		out, err := exec.Command("ffprobe", "-v", "error", "-select_streams", stream,
			"-show_entries", "packet=dts", "-of", "csv=p=0", path).Output()
		if err != nil {
			t.Fatalf("ffprobe: %v", err)
		}
		prev, n := -1, 0
		for _, line := range strings.Fields(string(out)) {
			dts, err := strconv.Atoi(strings.TrimRight(line, ","))
			if err != nil {
				continue
			}
			if dts <= prev {
				t.Fatalf("stream %s: DTS %d follows %d", stream, dts, prev)
			}
			prev, n = dts, n+1
		}
		t.Logf("recording stream %s: %d packets, last DTS %d ms", stream, n, prev)
		if n == 0 {
			t.Fatalf("stream %s is empty", stream)
		}
	}
}

func TestDelayChangesKeepOutputSessionsConnected(t *testing.T) {
	requireFFmpeg(t)
	h := newHarness(t)

	rec := newRecorder(t, "127.0.0.1:0")

	// FFmpeg as an independent RTMP server; it exits if the publisher leaves
	recording := filepath.Join(t.TempDir(), "received.flv")
	addr := freeAddr(t)
	server := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-listen", "1",
		"-i", "rtmp://"+addr+"/live/test-key", "-c", "copy", "-f", "flv", recording)
	var serverLog bytes.Buffer
	server.Stderr = &serverLog
	server.WaitDelay = pipeTimeout
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	serverDone := make(chan error, 1)
	go func() { serverDone <- server.Wait() }()
	t.Cleanup(func() { _ = server.Process.Kill() })
	time.Sleep(time.Second) // let it listen

	h.add("recorder", rec.url())
	h.add("ffmpeg", "rtmp://"+addr+"/live") // direct, see issue #3
	h.pipeline.Outputs.Start()
	h.publish()

	time.Sleep(10 * time.Second)
	h.expectDelay(rec, 0)

	h.change(5*time.Second, 5*time.Second) // enable
	h.expectDelay(rec, 5*time.Second)

	h.change(8*time.Second, 5*time.Second) // increase
	h.expectDelay(rec, 8*time.Second)

	h.change(3*time.Second, 5*time.Second) // decrease
	h.expectDelay(rec, 3*time.Second)

	h.change(0, 5*time.Second) // return to live
	h.expectDelay(rec, 0)

	for range 2 { // repeated toggling
		h.change(6*time.Second, 5*time.Second)
		time.Sleep(keyframeInterval)
		h.change(0, 5*time.Second)
		time.Sleep(keyframeInterval)
	}

	for _, id := range []string{"recorder", "ffmpeg"} {
		st := h.status(id)
		t.Logf("%s: state=%s connections=%d dropped=%d bytes=%d bitrate=%.0f", id, st.State, st.Connections, st.Dropped, st.BytesSent, st.BitrateBps)
		if st.State != output.StateConnected || st.Connections != 1 || st.Dropped != 0 {
			t.Errorf("%s did not keep one clean session: %+v", id, st)
		}
	}
	if sessions, closed, _ := rec.snapshot(); sessions != 1 || closed != 0 {
		t.Errorf("destination saw %d sessions, %d closed", sessions, closed)
	}
	select {
	case err := <-serverDone:
		t.Fatalf("ffmpeg destination lost the publisher: %v\n%s", err, serverLog.String())
	default:
	}
	if st := h.pipeline.Engine.Status(time.Now()); st.Resyncs != 0 || st.Clamps != 0 {
		t.Errorf("engine had to repair the stream: %+v", st)
	}

	_, _, packets := rec.snapshot()
	h.checkStream(packets)

	h.pipeline.Outputs.Stop()
	select {
	case <-serverDone:
	case <-time.After(15 * time.Second):
		t.Fatal("ffmpeg destination did not finish the recording")
	}
	if serverLog.Len() > 0 {
		t.Logf("ffmpeg destination stderr:\n%s", serverLog.String())
	}
	decodeCheck(t, recording)
}

func TestFailingDestinationDoesNotAffectOthers(t *testing.T) {
	requireFFmpeg(t)
	h := newHarness(t)

	healthy := newRecorder(t, "127.0.0.1:0")
	flakyAddr := freeAddr(t)
	flaky := newRecorder(t, flakyAddr)

	h.add("healthy", healthy.url())
	h.add("flaky", flaky.url())
	h.add("unreachable", "rtmp://"+freeAddr(t)+"/live")
	h.pipeline.Outputs.Start()
	h.publish()

	time.Sleep(6 * time.Second)
	flaky.close() // outage
	time.Sleep(3 * time.Second)

	if st := h.status("flaky"); st.State == output.StateConnected || st.LastError == "" {
		t.Errorf("outage not reported: %+v", st)
	}

	restored := newRecorder(t, flakyAddr)
	time.Sleep(6 * time.Second)

	if st := h.status("flaky"); st.State != output.StateConnected || st.Connections != 2 {
		t.Errorf("did not reconnect: %+v", st)
	}
	_, _, again := restored.snapshot()
	if len(again) == 0 || again[0].kind != media.KindVideo || !again[0].keyframe {
		t.Error("reconnected stream does not start with a keyframe")
	}
	if st := h.status("unreachable"); st.Connections != 0 || st.LastError == "" || strings.Contains(st.LastError, "test-key") {
		t.Errorf("unreachable destination: %+v", st)
	}

	st := h.status("healthy")
	if st.Connections != 1 || st.Dropped != 0 {
		t.Errorf("healthy destination affected: %+v", st)
	}
	sessions, closed, packets := healthy.snapshot()
	if sessions != 1 || closed != 0 {
		t.Errorf("healthy destination saw %d sessions, %d closed", sessions, closed)
	}
	for i := 1; i < len(packets); i++ {
		if gap := packets[i].at.Sub(packets[i-1].at); gap > 500*time.Millisecond {
			t.Errorf("healthy destination stalled for %v", gap)
		}
	}
	h.checkStream(packets)
}

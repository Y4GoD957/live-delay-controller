package e2e

import (
	"bytes"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/Y4GoD957/live-delay-controller/internal/delay"
)

// Issue #48: in a 3 hour soak, protection raised while a smaller delay was
// already applied (state "arming") was followed by FFmpeg reporting equal
// timestamps for the whole window the transition screen was on air. This
// reproduces that path with short times and checks what the destination decodes.
func TestProtectionRaisedFromAnAppliedDelay(t *testing.T) {
	requireFFmpeg(t)
	h := newHarness(t, withSlate)
	rec := newRecorder(t, "127.0.0.1:0")
	h.add("recorder", rec.url())
	h.pipeline.Outputs.Start()
	h.publish()
	time.Sleep(6 * time.Second)

	h.change(3*time.Second, 10*time.Second) // a delay applied, as in the soak (30 s)
	time.Sleep(3 * time.Second)
	arming := false
	at := h.protect(20 * time.Second) // more than is buffered: the screen fills in
	for end := time.Now().Add(30 * time.Second); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		switch h.pipeline.Engine.Status(time.Now()).Protection {
		case delay.ProtectionArming:
			arming = true
		case delay.ProtectionProtected:
			end = time.Now() // stop waiting
		}
		if h.pipeline.Engine.Status(time.Now()).Protection == delay.ProtectionProtected {
			break
		}
	}
	t.Logf("arming state seen: %v", arming)
	time.Sleep(3 * time.Second)

	h.checkOneSession(rec, "recorder")
	_, _, packets := rec.snapshot()
	game, screen := h.checkWindow(packets, at, time.Now(), 20*time.Second)
	t.Logf("%d gameplay and %d screen frames", game, screen)
	h.checkStream(packets)
	h.pipeline.Outputs.Stop()
	decodeCheck(t, rec.save(t))
}

// TestProtectionRaisedFromAnAppliedDelayLiveDecoder is the same path at 720p60,
// with FFmpeg as a live RTMP destination decoding everything, which is what the
// soak does and where the warnings were seen.
func TestProtectionRaisedFromAnAppliedDelayLiveDecoder(t *testing.T) {
	requireFFmpeg(t)
	h := newHarness(t, withSlate)
	addr := freeAddr(t)
	var log bytes.Buffer
	dec := exec.Command("ffmpeg", "-hide_banner", "-nostdin", "-v", "error", "-listen", "1",
		"-i", "rtmp://"+addr+"/live/key", "-map", "0", "-f", "null", "-")
	dec.Stderr = &log
	if err := dec.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = dec.Process.Kill(); _ = dec.Wait() })
	time.Sleep(time.Second)
	h.add("decoder", "rtmp://"+addr+"/live")
	h.pipeline.Outputs.Start()

	pub := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-re",
		"-f", "lavfi", "-i", "testsrc2=size=1280x720:rate=60",
		"-f", "lavfi", "-i", "anoisesrc=sample_rate=48000:amplitude=0.2",
		"-c:v", "libx264", "-preset", "veryfast", "-pix_fmt", "yuv420p", "-b:v", "6M",
		"-g", "120", "-keyint_min", "120", "-sc_threshold", "0", "-bf", "2",
		"-c:a", "aac", "-b:a", "160k", "-ac", "2", "-f", "flv", h.rtmpURL)
	if err := pub.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pub.Process.Kill(); _ = pub.Wait() })
	time.Sleep(8 * time.Second)

	h.change(4*time.Second, 10*time.Second)
	time.Sleep(3 * time.Second)
	h.protect(25 * time.Second)
	h.waitProtected(40 * time.Second)
	time.Sleep(3 * time.Second)

	_ = pub.Process.Kill() // ends the run: the decoder reads until the destination goes
	h.pipeline.Outputs.Stop()
	time.Sleep(2 * time.Second)
	_ = dec.Process.Kill()
	_ = dec.Wait()
	out := log.String()
	n := strings.Count(out, "non monotonically increasing dts")
	t.Logf("decoder warnings: %d\n%.600s", n, out)
	if n > 0 {
		t.Errorf("the decoder reported %d equal or decreasing timestamps", n)
	}
}

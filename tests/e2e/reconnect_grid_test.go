package e2e

import (
	"bytes"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// Issue #48 with real media: the hole each publisher reconnection leaves is
// replayed under the delay behind the transition screen, and a live FFmpeg
// destination decodes everything. Every exit from the screen used to move the
// output a millisecond further off the frame grid; after about eight of them the
// decoder reported equal timestamps on one picture in three.
//
// It takes about four minutes, so it runs only with LDC_LONG=1.
func TestReconnectionsUnderDelayKeepTheFrameGrid(t *testing.T) {
	if os.Getenv("LDC_LONG") == "" {
		t.Skip("set LDC_LONG=1 to run")
	}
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

	publish := func() *exec.Cmd {
		pub := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-re",
			"-f", "lavfi", "-i", "testsrc2=size=1280x720:rate=60",
			"-f", "lavfi", "-i", "anoisesrc=sample_rate=48000:amplitude=0.2",
			"-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p", "-b:v", "6M",
			"-g", "120", "-keyint_min", "120", "-sc_threshold", "0",
			"-c:a", "aac", "-b:a", "160k", "-ac", "2", "-f", "flv", h.rtmpURL)
		if err := pub.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = pub.Process.Kill(); _ = pub.Wait() })
		return pub
	}

	pub := publish()
	time.Sleep(8 * time.Second)
	h.change(6*time.Second, 10*time.Second)
	for range 14 {
		time.Sleep(12 * time.Second)
		_ = pub.Process.Kill()
		_ = pub.Wait()
		time.Sleep(2 * time.Second)
		pub = publish()
	}
	time.Sleep(12 * time.Second)

	_ = pub.Process.Kill()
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

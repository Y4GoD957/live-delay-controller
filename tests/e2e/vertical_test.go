package e2e

import (
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/Y4GoD957/live-delay-controller/internal/app"
	"github.com/Y4GoD957/live-delay-controller/internal/delay"
	"github.com/Y4GoD957/live-delay-controller/internal/output"
)

// Two videos, one protection: neither destination may receive young gameplay,
// and each keeps its own picture and session.
func TestProtectionCoversTheVerticalVideoToo(t *testing.T) {
	requireFFmpeg(t)
	h := newHarness(t, withSlate, func(o *app.Options) { o.Second = true })
	wide, tall := newRecorder(t, "127.0.0.1:0"), newRecorder(t, "127.0.0.1:0")
	h.add("wide", wide.url())
	if err := h.pipeline.Outputs.Set(output.Destination{ID: "tall", Name: "tall", URL: tall.url(), StreamKey: "test-key",
		Enabled: true, Vertical: true}); err != nil {
		t.Fatal(err)
	}
	h.pipeline.Outputs.Start()
	h.publish()
	h.publishTo(h.verticalURL, "720x1280")
	time.Sleep(6 * time.Second)

	const d = 10 * time.Second
	at := h.protect(d)
	h.waitProtected(16 * time.Second)
	time.Sleep(5 * time.Second)
	end := time.Now()
	if st := h.pipeline.Second.Engine.Status(end); st.Protection != delay.ProtectionProtected {
		t.Errorf("reported protected while the vertical video is %v", st.Protection)
	}

	for id, rec := range map[string]*recorder{"wide": wide, "tall": tall} {
		h.checkOneSession(rec, id)
		_, _, packets := rec.snapshot()
		game, screen := h.checkWindow(packets, at, end, d)
		t.Logf("%s: %d gameplay and %d screen frames", id, game, screen)
		if game < 60 || screen < 60 {
			t.Errorf("%s: expected both the screen and delayed gameplay", id)
		}
		h.checkStream(packets)
	}
	h.pipeline.Outputs.Stop()
	for _, check := range []struct {
		rec  *recorder
		size string
	}{{wide, "1280,720"}, {tall, "720,1280"}} {
		path := check.rec.save(t)
		decodeCheck(t, path)
		out, err := exec.Command("ffprobe", "-v", "error", "-select_streams", "v:0", "-show_entries", "stream=width,height",
			"-of", "csv=p=0", path).Output()
		if err != nil || !strings.HasPrefix(strings.TrimSpace(string(out)), check.size) {
			t.Errorf("recording is %q (%v), want %s", out, err, check.size)
		}
	}
}

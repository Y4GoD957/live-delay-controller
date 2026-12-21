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
// and each keeps its own picture and session. The sizes include a vertical
// canvas taller than 1440 pixels, which once had no transition screen.
func TestProtectionCoversTheVerticalVideoToo(t *testing.T) {
	for _, tc := range []struct {
		name       string
		wide, tall string // as ffmpeg takes them
		onlyTall   bool   // nothing is published for the horizontal video
	}{
		{"720p with 720x1280", "1280x720", "720x1280", false},
		{"1080p with 1080x1920", "1920x1080", "1080x1920", false},
		{"vertical 1080x1920 alone", "", "1080x1920", true},
		{"vertical 720x1280 alone", "", "720x1280", true},
	} {
		t.Run(tc.name, func(t *testing.T) { verticalProtection(t, tc.wide, tc.tall, tc.onlyTall) })
	}
}

func verticalProtection(t *testing.T, wideSize, tallSize string, onlyTall bool) {
	requireFFmpeg(t)
	h := newHarness(t, withSlate, func(o *app.Options) { o.Second = true })
	wide, tall := newRecorder(t, "127.0.0.1:0"), newRecorder(t, "127.0.0.1:0")
	recorders := map[string]*recorder{"tall": tall}
	if !onlyTall {
		h.add("wide", wide.url())
		recorders["wide"] = wide
	}
	if err := h.pipeline.Outputs.Set(output.Destination{ID: "tall", Name: "tall", URL: tall.url(), StreamKey: "test-key",
		Enabled: true, Vertical: true}); err != nil {
		t.Fatal(err)
	}
	h.pipeline.Outputs.Start()
	if !onlyTall {
		h.publishTo(h.rtmpURL, wideSize)
	}
	h.publishTo(h.verticalURL, tallSize)
	time.Sleep(6 * time.Second)

	const d = 10 * time.Second
	var at time.Time
	if onlyTall {
		// the horizontal lane has no publisher: only the vertical one is judged
		at = time.Now()
		if err := h.pipeline.Second.Engine.Protect(d, at); err != nil {
			t.Fatal(err)
		}
		deadline := time.Now().Add(16 * time.Second)
		for h.pipeline.Second.Engine.Status(time.Now()).Protection != delay.ProtectionProtected {
			if time.Now().After(deadline) {
				t.Fatalf("vertical lane never protected: %+v", h.pipeline.Second.Engine.Status(time.Now()))
			}
			time.Sleep(200 * time.Millisecond)
		}
	} else {
		at = h.protect(d)
		h.waitProtected(16 * time.Second)
	}
	time.Sleep(5 * time.Second)
	end := time.Now()
	if st := h.pipeline.Second.Engine.Status(end); st.Protection != delay.ProtectionProtected {
		t.Errorf("reported protected while the vertical video is %v", st.Protection)
	}

	for id, rec := range recorders {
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
	for id, rec := range recorders {
		size := strings.ReplaceAll(tallSize, "x", ",")
		if id == "wide" {
			size = strings.ReplaceAll(wideSize, "x", ",")
		}
		path := rec.save(t)
		decodeCheck(t, path)
		out, err := exec.Command("ffprobe", "-v", "error", "-select_streams", "v:0", "-show_entries", "stream=width,height",
			"-of", "csv=p=0", path).Output()
		if err != nil || !strings.HasPrefix(strings.TrimSpace(string(out)), size) {
			t.Errorf("%s recording is %q (%v), want %s", id, out, err, size)
		}
	}
}

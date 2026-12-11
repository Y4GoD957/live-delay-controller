package e2e

import (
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

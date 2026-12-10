package e2e

import (
	"testing"
	"time"

	"github.com/Y4GoD957/live-delay-controller/internal/app"
	"github.com/Y4GoD957/live-delay-controller/internal/delay"
	"github.com/Y4GoD957/live-delay-controller/internal/media"
	"github.com/Y4GoD957/live-delay-controller/internal/output"
	"github.com/Y4GoD957/live-delay-controller/internal/slate"
)

func withSlate(o *app.Options) {
	o.Cover = app.SlateCover(slate.DefaultStyle(), nil)
	o.StartupCover = true
}

// inFlight is how long after a request packets already on the wire may arrive.
const inFlight = 200 * time.Millisecond

func (h *harness) protect(d time.Duration) time.Time {
	h.t.Helper()
	at := time.Now()
	h.pipeline.Outputs.Flush()
	if err := h.pipeline.Engine.Protect(d, at); err != nil {
		h.t.Fatal(err)
	}
	return at
}

func (h *harness) waitProtected(timeout time.Duration) {
	h.t.Helper()
	start := time.Now()
	for time.Since(start) < timeout {
		if h.pipeline.Engine.Status(time.Now()).Protection == delay.ProtectionProtected {
			h.t.Logf("protected after %v", time.Since(start).Round(100*time.Millisecond))
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	h.t.Fatalf("not protected within %v: %+v", timeout, h.pipeline.Engine.Status(time.Now()))
}

// checkWindow verifies what the destination received between from and to: no
// gameplay younger than d, and returns how many video frames were gameplay and
// how many came from the transition screen.
func (h *harness) checkWindow(packets []received, from, to time.Time, d time.Duration) (gameplay, screen int) {
	h.t.Helper()
	for _, p := range packets {
		if p.at.Before(from.Add(inFlight)) || p.at.After(to) {
			continue
		}
		src, ok := h.source.lookup(p.hash)
		if ok {
			if age := p.at.Sub(src.Arrival); age < d-50*time.Millisecond {
				h.t.Fatalf("destination received gameplay only %v old while %v was required", age, d)
			}
		}
		if p.kind == media.KindVideo {
			if ok {
				gameplay++
			} else {
				screen++
			}
		}
	}
	return gameplay, screen
}

func checkNoStall(t *testing.T, packets []received, from time.Time) {
	t.Helper()
	var worst time.Duration
	for i := 1; i < len(packets); i++ {
		if packets[i].at.After(from) {
			worst = max(worst, packets[i].at.Sub(packets[i-1].at))
		}
	}
	t.Logf("longest silence at the destination: %v", worst.Round(time.Millisecond))
	// a flush may cost up to one keyframe interval of the screen
	if worst > 2500*time.Millisecond {
		t.Errorf("destination received nothing for %v", worst)
	}
}

func (h *harness) checkOneSession(r *recorder, id string) {
	h.t.Helper()
	st := h.status(id)
	if st.State != output.StateConnected || st.Connections != 1 || st.Dropped != 0 {
		h.t.Errorf("did not keep one clean session: %+v", st)
	}
	if sessions, closed, _ := r.snapshot(); sessions != 1 || closed != 0 {
		h.t.Errorf("destination saw %d sessions, %d closed", sessions, closed)
	}
}

func TestProtectionNeverSendsYoungGameplay(t *testing.T) {
	requireFFmpeg(t)
	h := newHarness(t, withSlate)
	rec := newRecorder(t, "127.0.0.1:0")
	h.add("recorder", rec.url())
	h.pipeline.Outputs.Start()
	h.publish()
	time.Sleep(6 * time.Second)

	// more than is buffered: the screen has to fill in
	first := h.protect(10 * time.Second)
	h.waitProtected(15 * time.Second)
	time.Sleep(3 * time.Second)

	// raise it while protected
	raised := h.protect(14 * time.Second)
	h.waitProtected(15 * time.Second)
	time.Sleep(2 * time.Second)

	// explicit return to live, then protect again with enough history
	live := time.Now()
	h.change(0, 5*time.Second)
	time.Sleep(4 * time.Second)
	again := h.protect(8 * time.Second)
	h.waitProtected(6 * time.Second)
	time.Sleep(3 * time.Second)
	end := time.Now()

	h.checkOneSession(rec, "recorder")
	_, _, packets := rec.snapshot()

	game, screen := h.checkWindow(packets, first, raised, 10*time.Second)
	t.Logf("protect 10 s: %d gameplay and %d screen frames", game, screen)
	if screen < 60 || game < 60 {
		t.Errorf("expected both the screen and delayed gameplay")
	}
	game, screen = h.checkWindow(packets, raised, live, 14*time.Second)
	t.Logf("raise to 14 s: %d gameplay and %d screen frames", game, screen)
	game, screen = h.checkWindow(packets, again, end, 8*time.Second)
	t.Logf("protect again: %d gameplay and %d screen frames", game, screen)
	if game < 60 {
		t.Errorf("no delayed gameplay after protecting again")
	}

	checkNoStall(t, packets, first)
	h.checkStream(packets)
	if st := h.pipeline.Engine.Status(time.Now()); st.Clamps != 0 || st.Resyncs != 0 {
		t.Errorf("engine had to repair the stream: %+v", st)
	}
	h.pipeline.Outputs.Stop()
	decodeCheck(t, rec.save(t))
}

func TestDelayedStartupSendsTheScreenFirst(t *testing.T) {
	requireFFmpeg(t)
	h := newHarness(t, withSlate)
	rec := newRecorder(t, "127.0.0.1:0")
	h.add("recorder", rec.url())

	const d = 15 * time.Second
	if err := h.pipeline.Engine.SetDelay(d, time.Now()); err != nil {
		t.Fatal(err)
	}
	h.pipeline.Outputs.Start()
	start := time.Now()
	h.publish()
	time.Sleep(d + 8*time.Second)

	h.checkOneSession(rec, "recorder")
	_, _, packets := rec.snapshot()
	if len(packets) == 0 {
		t.Fatal("nothing received")
	}
	t.Logf("first packet reached the destination after %v", packets[0].at.Sub(start).Round(10*time.Millisecond))
	if wait := packets[0].at.Sub(start); wait > 5*time.Second {
		t.Errorf("destination waited %v for the first media", wait)
	}
	game, screen := h.checkWindow(packets, start, time.Now(), d)
	t.Logf("%d screen frames, then %d gameplay frames", screen, game)
	if screen < 10*30 || game < 5*30 {
		t.Errorf("expected about 15 s of screen followed by gameplay")
	}
	h.expectDelay(rec, d)
	checkNoStall(t, packets, packets[0].at)
	h.checkStream(packets)
	h.pipeline.Outputs.Stop()
	decodeCheck(t, rec.save(t))
}

package app

import (
	"testing"
	"time"

	"github.com/Y4GoD957/live-delay-controller/internal/delay"
	"github.com/Y4GoD957/live-delay-controller/internal/media"
	"github.com/Y4GoD957/live-delay-controller/internal/output"
)

func TestTheLessProtectedLaneIsReported(t *testing.T) {
	safe := delay.Status{Protection: delay.ProtectionProtected, State: delay.StateDelayed, Applied: time.Minute, Progress: 1}
	arming := delay.Status{Protection: delay.ProtectionArming, State: delay.StateBuffering, Applied: time.Second,
		Progress: 0.2, Remaining: 40 * time.Second, Exposed: true}
	for _, got := range []delay.Status{merge(safe, arming), merge(arming, safe)} {
		if got.Protection != delay.ProtectionArming || got.State != delay.StateBuffering || !got.Exposed ||
			got.Applied != time.Second || got.Remaining != 40*time.Second || got.Progress != 0.2 {
			t.Errorf("merged %+v", got)
		}
	}
}

func TestAVerticalDestinationNeverGetsTheMainVideo(t *testing.T) {
	p := New(Options{MaxDelay: time.Minute, MaxBytes: 1 << 20, Retry: output.DefaultPolicy()})
	d := output.Destination{ID: "a", Name: "A", URL: "rtmp://127.0.0.1:1/live", StreamKey: "k", Enabled: true, Vertical: true}
	if err := p.Outputs.Set(d); err != nil {
		t.Fatal(err)
	}
	if got := p.Outputs.Destinations(); len(got) != 1 || got[0].Enabled {
		t.Fatalf("without a second lane it must stay off: %+v", got)
	}
	// moving it to the main video and back leaves one copy
	for _, vertical := range []bool{false, true, false} {
		d.Vertical = vertical
		if err := p.Outputs.Set(d); err != nil {
			t.Fatal(err)
		}
		if got := p.Outputs.Destinations(); len(got) != 1 || got[0].Vertical != vertical {
			t.Fatalf("vertical=%v: %+v", vertical, got)
		}
	}
	if err := p.Outputs.Remove("a"); err != nil || len(p.Outputs.Destinations()) != 0 {
		t.Fatalf("remove: %v", err)
	}
}

type stillCover struct{}

func (stillCover) FrameInterval() time.Duration { return 33 * time.Millisecond }
func (stillCover) AudioInterval() time.Duration { return 0 }
func (stillCover) Restart()                     {}
func (stillCover) Audio() *media.Packet         { return nil }
func (stillCover) Video(time.Duration) *media.Packet {
	return &media.Packet{Kind: media.KindVideo, Keyframe: true}
}

func TestACoveredLaneDoesNotKeepTheOtherFromBeingFlushed(t *testing.T) {
	p := New(Options{MaxDelay: time.Minute, MaxBytes: 1 << 20, Retry: output.DefaultPolicy(), Second: true})
	now := time.Now()
	p.Engine.main.SetCover(func(*media.Config, time.Duration) (delay.Cover, error) { return stillCover{}, nil }, true)
	p.Buffer.Append(&media.Packet{Kind: media.KindVideo, Keyframe: true, Config: &media.Config{}, Arrival: now})
	if err := p.Engine.Protect(30*time.Second, now); err != nil {
		t.Fatal(err)
	}
	p.Engine.main.Poll(now)

	if !p.Engine.main.Status(now).Covering {
		t.Fatal("the main lane should be showing its screen")
	}
	if main, second := p.sendingYounger(30*time.Second, now); main || !second {
		t.Fatalf("flush main=%v second=%v, want only the lane without a screen", main, second)
	}
}

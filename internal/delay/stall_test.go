package delay

import (
	"testing"
	"time"

	"github.com/Y4GoD957/live-delay-controller/internal/media"
)

// outputLead is how far the video timestamps advanced beyond the time that
// passed since the first packet sent.
func outputLead(out []sent) time.Duration {
	for i := len(out) - 1; ; i-- {
		if o := out[i]; o.Packet.Kind == media.KindVideo {
			return (o.DTS - out[0].DTS) - o.at.Sub(out[0].at)
		}
	}
}

// widestAV is the largest gap between audio and video timestamps sent one after
// the other, starting over after a pause of the whole stream.
func widestAV(out []sent) (worst time.Duration) {
	var last [3]time.Duration
	var seen [3]bool
	var newest time.Duration
	for _, o := range out {
		if o.DTS-newest > 500*time.Millisecond {
			seen = [3]bool{}
		}
		last[o.Packet.Kind], seen[o.Packet.Kind] = o.DTS, true
		newest = max(newest, o.DTS)
		if seen[media.KindVideo] && seen[media.KindAudio] {
			worst = max(worst, (last[media.KindVideo] - last[media.KindAudio]).Abs())
		}
	}
	return worst
}

// When the computer stalls, the publisher's media arrives late and all at once.
// Nothing is missing from it, so covering the hole with the transition screen
// added the screen's time to the output timestamps on top of the media's, and
// they stayed that far ahead of the clock (issue #48).
func TestALateBurstDoesNotRunTheOutputAheadOfTheClock(t *testing.T) {
	const held = 5 * time.Second
	for name, apply := range map[string]func(*realSim) error{
		"delay":      func(s *realSim) error { return s.engine.SetDelay(held, s.now) },
		"protection": func(s *realSim) error { return s.engine.Protect(held, s.now) },
	} {
		t.Run(name, func(t *testing.T) {
			s := newRealSim()
			s.run(20 * time.Second)
			if err := apply(s); err != nil {
				t.Fatal(err)
			}
			s.run(40 * time.Second)
			settled := len(s.out)

			for range 3 { // stalls add up if any one of them leaves a lead
				s.now = s.now.Add(2500 * time.Millisecond)
				s.run(20 * time.Second)
			}

			after := s.out[settled:]
			var lastVideo time.Duration
			var video, lost int
			for _, o := range after {
				if o.Cover {
					t.Fatal("the screen covered media that was only late")
				}
				if age := o.at.Sub(o.Packet.Arrival); age < held {
					t.Fatalf("a packet left %v after it arrived, under %v", age, held)
				}
				if o.Packet.Kind != media.KindVideo {
					continue
				}
				if video > 0 && o.Packet.DTS-lastVideo > 20*time.Millisecond {
					lost++
				}
				lastVideo, video = o.Packet.DTS, video+1
			}
			if lead := outputLead(s.out); lead.Abs() > 100*time.Millisecond {
				t.Errorf("output timestamps are %v from the clock", lead)
			}
			if lost != 0 {
				t.Errorf("%d holes in the media sent", lost)
			}
			if av := widestAV(after); av > 100*time.Millisecond {
				t.Errorf("audio and video %v apart", av)
			}
		})
	}
}

// Media that does not exist is still covered: the publisher's own timestamps
// show that time went by without it.
func TestAGapInTheSourceIsStillCovered(t *testing.T) {
	s := newRealSim()
	s.run(20 * time.Second)
	if err := s.engine.SetDelay(5*time.Second, s.now); err != nil {
		t.Fatal(err)
	}
	s.run(20 * time.Second)
	// the encoder skips three seconds: its timestamps move on, nothing is sent
	s.now = s.now.Add(3 * time.Second)
	s.v += int(3 * time.Second / v60)
	s.a += int(3 * time.Second / a48)
	s.run(20 * time.Second)

	for _, o := range s.out {
		if o.Cover {
			if lead := outputLead(s.out); lead.Abs() > 100*time.Millisecond {
				t.Errorf("output timestamps are %v from the clock", lead)
			}
			return
		}
	}
	t.Error("a gap in the source was not covered")
}

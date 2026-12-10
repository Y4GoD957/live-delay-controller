package delay

import (
	"errors"
	"math/rand"
	"testing"
	"time"

	"github.com/Y4GoD957/live-delay-controller/internal/buffer"
	"github.com/Y4GoD957/live-delay-controller/internal/media"
)

// fakeCover produces cover packets with the timing of the simulated source.
type fakeCover struct{ n int }

func (c *fakeCover) FrameInterval() time.Duration { return frame }
func (c *fakeCover) AudioInterval() time.Duration { return frame }
func (c *fakeCover) Restart()                     { c.n = 0 }
func (c *fakeCover) Audio() *media.Packet         { return &media.Packet{Kind: media.KindAudio} }
func (c *fakeCover) Video(time.Duration) *media.Packet {
	p := &media.Packet{Kind: media.KindVideo, Keyframe: c.n%int(gop/frame) == 0}
	c.n++
	return p
}

// covered returns a simulation with a transition screen installed. The packets
// of the simulated source carry a configuration so the cover can be built.
func covered(t *testing.T, startup bool) *sim {
	s := defaultSim(t)
	s.config = &media.Config{}
	s.engine.SetCover(func(*media.Config, time.Duration) (Cover, error) { return &fakeCover{}, nil }, startup)
	return s
}

func (s *sim) protect(d time.Duration) {
	s.t.Helper()
	if err := s.engine.Protect(d, s.now); err != nil {
		s.t.Fatalf("Protect(%v): %v", d, err)
	}
}

// since returns the frames sent from index n on, split by kind of content.
func (s *sim) since(n int) (gameplay, screen []sent) {
	for _, f := range s.sent[n:] {
		if f.Cover {
			screen = append(screen, f)
		} else {
			gameplay = append(gameplay, f)
		}
	}
	return gameplay, screen
}

// assertAge fails if any gameplay sent from index n on is younger than d.
func (s *sim) assertAge(n int, d time.Duration) {
	s.t.Helper()
	gameplay, _ := s.since(n)
	for _, f := range gameplay {
		if age := f.at.Sub(f.Packet.Arrival); age < d {
			s.t.Fatalf("gameplay %v old was sent while %v was required (source %v)", age, d, f.Packet.DTS)
		}
	}
}

// longestSilence is the largest wall clock gap between frames from index n on.
func (s *sim) longestSilence(n int) time.Duration {
	var worst time.Duration
	for i := max(n, 1); i < len(s.sent); i++ {
		worst = max(worst, s.sent[i].at.Sub(s.sent[i-1].at))
	}
	return worst
}

func TestProtectionWithEnoughHistoryRewinds(t *testing.T) {
	s := covered(t, true)
	s.run(61 * time.Second) // between keyframes, so the cut has to wait

	armed := len(s.sent)
	s.protect(30 * time.Second)
	if st := s.status(); st.Protection != ProtectionArming {
		t.Fatalf("protection = %s before anything was sent", st.Protection)
	}
	s.run(5 * time.Second)

	s.assertAge(armed, 30*time.Second)
	if _, screen := s.since(armed); len(screen) == 0 {
		t.Error("no transition screen while waiting for the keyframe")
	}
	st := s.status()
	if st.Protection != ProtectionProtected || st.Covering || st.Exposed || !applied(st.Applied, 30*time.Second) {
		t.Errorf("status = %+v", st)
	}
	if gap := s.longestSilence(armed); gap > 3*frame {
		t.Errorf("output went silent for %v", gap)
	}
	s.checkContinuity()
	s.checkSync()
}

func TestProtectionWithoutHistoryShowsTheScreen(t *testing.T) {
	s := covered(t, true)
	s.run(10 * time.Second)

	armed := len(s.sent)
	s.protect(30 * time.Second)
	s.run(15 * time.Second)

	st := s.status()
	if st.Protection != ProtectionArming || !st.Covering || st.Exposed || st.State != StateBuffering {
		t.Fatalf("status while accumulating = %+v", st)
	}
	if st.Remaining <= 0 || st.Remaining > 20*time.Second {
		t.Errorf("remaining = %v", st.Remaining)
	}
	if gameplay, _ := s.since(armed); len(gameplay) != 0 {
		t.Fatalf("%d gameplay packets sent while accumulating", len(gameplay))
	}

	s.run(15 * time.Second)
	s.assertAge(armed, 30*time.Second)
	if st := s.status(); st.Protection != ProtectionProtected || st.Covering {
		t.Errorf("status = %+v", st)
	}
	if gap := s.longestSilence(armed); gap > 3*frame {
		t.Errorf("output went silent for %v", gap)
	}
	s.checkContinuity()
	s.checkSync()
}

func TestRaisingAndLoweringTheProtectedDelay(t *testing.T) {
	s := covered(t, true)
	s.run(20 * time.Second)
	s.protect(10 * time.Second)
	s.run(10 * time.Second)

	raised := len(s.sent)
	s.set(40 * time.Second) // more than is buffered
	if st := s.status(); st.Protection != ProtectionTransitioning {
		t.Errorf("protection = %s", st.Protection)
	}
	s.run(30 * time.Second)
	s.assertAge(raised, 40*time.Second)
	if st := s.status(); st.Protection != ProtectionProtected || !applied(st.Applied, 40*time.Second) {
		t.Errorf("status = %+v", st)
	}

	lowered := len(s.sent)
	s.set(15 * time.Second)
	s.run(10 * time.Second)
	s.assertAge(lowered, 15*time.Second)
	if _, screen := s.since(lowered); len(screen) != 0 {
		t.Error("lowering the delay needs no transition screen")
	}
	s.checkContinuity()
}

func TestReturningToLiveEndsProtection(t *testing.T) {
	s := covered(t, true)
	s.run(5 * time.Second)
	s.protect(60 * time.Second)
	s.run(5 * time.Second)

	live := len(s.sent)
	s.set(0)
	s.run(5 * time.Second)

	st := s.status()
	if st.Protection != ProtectionDisabled || st.State != StateLive || !st.Exposed || st.Covering {
		t.Errorf("status = %+v", st)
	}
	if gap := s.longestSilence(live); gap > 3*frame {
		t.Errorf("output went silent for %v", gap)
	}
	s.checkContinuity()
}

func TestLeavingProtectionDoesNotExposeGameplay(t *testing.T) {
	s := covered(t, false)
	s.run(5 * time.Second)
	s.protect(30 * time.Second)
	s.run(5 * time.Second)

	n := len(s.sent)
	s.engine.Unprotect(s.now)
	s.run(40 * time.Second)

	s.assertAge(n, 30*time.Second)
	if st := s.status(); st.Protection != ProtectionDisabled || st.State != StateDelayed {
		t.Errorf("status = %+v", st)
	}
}

func TestProtectionNeverFallsBackWhenMemoryIsTooSmall(t *testing.T) {
	s := newSim(t, buffer.Limits{MaxAge: 11 * time.Minute, MaxBytes: 1000})
	s.config = &media.Config{}
	s.engine.SetCover(func(*media.Config, time.Duration) (Cover, error) { return &fakeCover{}, nil }, true)
	s.size = 10 // room for about 5 s
	s.run(10 * time.Second)

	armed := len(s.sent)
	s.protect(60 * time.Second)
	s.run(120 * time.Second)

	if gameplay, _ := s.since(armed); len(gameplay) != 0 {
		t.Fatalf("%d gameplay packets sent although the delay cannot be held", len(gameplay))
	}
	st := s.status()
	if st.Protection != ProtectionError || st.Warning == "" || !st.Covering || st.Exposed {
		t.Errorf("status = %+v", st)
	}
	s.checkContinuity()
}

func TestProtectionSendsNothingWithoutATransitionScreen(t *testing.T) {
	s := defaultSim(t)
	s.config = &media.Config{}
	s.engine.SetCover(func(*media.Config, time.Duration) (Cover, error) {
		return nil, errors.New("unsupported source")
	}, true)
	s.run(5 * time.Second)

	armed := len(s.sent)
	s.protect(30 * time.Second)
	s.run(10 * time.Second)

	if len(s.sent) != armed {
		t.Fatalf("%d packets sent", len(s.sent)-armed)
	}
	st := s.status()
	if st.Protection != ProtectionError || st.Warning == "" || st.Exposed {
		t.Errorf("status = %+v", st)
	}
}

func TestProtectionRequiresADelay(t *testing.T) {
	s := covered(t, true)
	if err := s.engine.Protect(0, s.now); !errors.Is(err, ErrNoDelay) {
		t.Errorf("err = %v", err)
	}
}

func TestDelayedStartupShowsTheScreenUntilReady(t *testing.T) {
	for _, d := range []time.Duration{15, 30, 60, 120, 300, 600} {
		d *= time.Second
		t.Run(d.String(), func(t *testing.T) {
			s := covered(t, true)
			s.set(d) // before the publisher connects
			s.run(d - time.Second)

			gameplay, screen := s.since(0)
			if len(gameplay) != 0 || len(screen) == 0 {
				t.Fatalf("while accumulating: %d gameplay and %d screen packets", len(gameplay), len(screen))
			}
			if gap := s.longestSilence(0); gap > 2*frame {
				t.Errorf("screen went silent for %v", gap)
			}
			st := s.status()
			if !st.Covering || st.Exposed || st.Remaining <= 0 || st.Remaining > 2*time.Second {
				t.Errorf("status = %+v", st)
			}

			s.run(10 * time.Second)
			s.assertAge(0, d)
			gameplay, _ = s.since(0)
			if len(gameplay) == 0 || gameplay[0].Packet.DTS != 0 {
				t.Fatalf("gameplay does not start at the beginning of the stream")
			}
			if st := s.status(); st.State != StateDelayed || st.Covering {
				t.Errorf("status = %+v", st)
			}
			if gap := s.longestSilence(0); gap > 3*frame {
				t.Errorf("output went silent for %v", gap)
			}
			s.checkContinuity()
			s.checkSync()
		})
	}
}

func TestStartupScreenCanBeTurnedOff(t *testing.T) {
	s := covered(t, false)
	s.set(30 * time.Second)
	s.run(20 * time.Second)
	if len(s.sent) != 0 {
		t.Fatalf("%d packets sent", len(s.sent))
	}
}

func TestScreenStopsWhenTheStreamEnds(t *testing.T) {
	s := covered(t, true)
	s.set(60 * time.Second)
	s.run(10 * time.Second)

	s.ingest = false
	s.run(10 * time.Second)
	n := len(s.sent)
	s.run(10 * time.Second)
	if len(s.sent) != n {
		t.Fatalf("screen still on air %v after the stream ended", 20*time.Second)
	}
}

func TestReconnectingPublisherIsCoveredWhileDelayed(t *testing.T) {
	s := covered(t, true)
	s.run(20 * time.Second)
	s.set(10 * time.Second)
	s.run(10 * time.Second)

	s.ingest = false
	s.run(20 * time.Second) // the delayed content drains
	s.ingest, s.session, s.dts = true, 2, 0
	n := len(s.sent)
	s.run(20 * time.Second)

	s.assertAge(n, 10*time.Second)
	gameplay, screen := s.since(n)
	if len(screen) == 0 || len(gameplay) == 0 {
		t.Fatalf("after reconnecting: %d screen and %d gameplay packets", len(screen), len(gameplay))
	}
	s.checkContinuity()
}

// TestProtectionInvariantUnderRandomUse applies random actions and checks the
// guarantee on every packet.
func TestProtectionInvariantUnderRandomUse(t *testing.T) {
	delays := []time.Duration{0, 1, 5, 12, 30}
	for seed := range int64(40) {
		r := rand.New(rand.NewSource(seed))
		s := covered(t, r.Intn(2) == 0)
		strict, floor := false, time.Duration(0)

		for range 60 {
			d := delays[r.Intn(len(delays))] * time.Second
			switch r.Intn(5) {
			case 0:
				if d > 0 {
					s.protect(d)
					strict, floor = true, d
				}
			case 1:
				s.set(d)
				strict, floor = strict && d > 0, d
			case 2:
				s.engine.Unprotect(s.now)
				strict = false
			case 3:
				if r.Intn(4) == 0 {
					s.ingest = !s.ingest
					if s.ingest {
						s.session++
						s.dts = 0
					}
				}
			}
			n := len(s.sent)
			s.run(time.Duration(r.Intn(8000)) * time.Millisecond)
			if strict {
				s.assertAge(n, floor)
				if st := s.status(); st.Protection == ProtectionProtected && st.Exposed {
					t.Fatalf("seed %d: reported protected while exposed", seed)
				}
			}
			if t.Failed() {
				t.Fatalf("seed %d", seed)
			}
		}
		s.checkContinuity()
	}
}

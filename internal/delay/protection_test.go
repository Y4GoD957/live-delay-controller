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
	s.lower(15 * time.Second)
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
	s.engine.GoLive(s.now)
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
	for seed := range int64(80) {
		r := rand.New(rand.NewSource(seed))
		s := covered(t, r.Intn(2) == 0)
		small := seed%2 == 1 // a buffer that a high bit rate overflows
		if small {
			s = newSim(t, buffer.Limits{MaxAge: 11 * time.Minute, MaxBytes: 60_000})
			s.config, s.size = &media.Config{}, 10
			s.engine.SetCover(func(*media.Config, time.Duration) (Cover, error) { return &fakeCover{}, nil }, true)
		}
		strict, floor := false, time.Duration(0)
		s.run(time.Second) // enough to know the frame rate

		for range 60 {
			d := delays[r.Intn(len(delays))] * time.Second
			switch r.Intn(10) {
			case 0:
				if d > 0 && (!strict || d >= floor) {
					s.protect(d)
					strict, floor = true, d
				}
			case 1: // a change that names what it does
				switch {
				case d == 0:
					s.engine.GoLive(s.now)
					strict = false
				case strict:
					s.lower(d)
					floor = d
				default:
					s.set(d)
				}
			case 9: // an ordinary command never takes anything from protection
				if strict && d < floor {
					if err := s.engine.SetDelay(d, s.now); !errors.Is(err, ErrWouldWeaken) {
						t.Fatalf("seed %d: SetDelay(%v) under %v: %v", seed, d, floor, err)
					}
					if d > 0 {
						if err := s.engine.Protect(d, s.now); !errors.Is(err, ErrWouldWeaken) {
							t.Fatalf("seed %d: Protect(%v) under %v: %v", seed, d, floor, err)
						}
					}
					if got := s.status().Requested; got != floor {
						t.Fatalf("seed %d: a refused change left %v requested, want %v", seed, got, floor)
					}
				} else {
					s.set(d)
					floor = max(floor, d)
				}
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
			case 4:
				if small {
					s.size = []int{10, 40, 200, 600}[r.Intn(4)]
				}
			case 6: // the encoder changes its parameters during the broadcast
				s.config = &media.Config{}
			case 7: // the screen is edited while on air
				s.engine.SetCover(func(*media.Config, time.Duration) (Cover, error) { return &fakeCover{}, nil }, r.Intn(2) == 0)
			case 8: // a screen that cannot be built: nothing may take its place
				s.engine.SetCover(func(*media.Config, time.Duration) (Cover, error) {
					return nil, errors.New("unsupported source")
				}, true)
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
		if t.Failed() {
			t.Fatalf("seed %d", seed)
		}
	}
}

// The bit rate can grow after the delay was reached, until the buffer no longer
// holds it. Under protection nothing younger may be sent, not even one frame.
func TestBufferOverflowWhileProtectedSendsNothingYounger(t *testing.T) {
	s := newSim(t, buffer.Limits{MaxAge: 11 * time.Minute, MaxBytes: 40_000})
	s.config = &media.Config{}
	s.engine.SetCover(func(*media.Config, time.Duration) (Cover, error) { return &fakeCover{}, nil }, true)
	s.size = 10
	s.run(20 * time.Second)
	s.protect(10 * time.Second)
	s.run(10 * time.Second)
	if st := s.status(); st.Protection != ProtectionProtected {
		t.Fatalf("setup: %+v", st)
	}

	n := len(s.sent)
	s.size = 400 // the buffer now holds only a few seconds
	s.run(60 * time.Second)

	s.assertAge(n, 10*time.Second)
	st := s.status()
	if st.Protection != ProtectionError || st.Warning == "" || st.Exposed {
		t.Errorf("status = %+v", st)
	}
	if gap := s.longestSilence(n); gap > 3*frame {
		t.Errorf("output went silent for %v", gap)
	}
	s.checkContinuity()
}

// Asking again after an overflow brings the delayed gameplay back once it fits.
func TestProtectionRecoversWhenRequestedAgain(t *testing.T) {
	s := newSim(t, buffer.Limits{MaxAge: 11 * time.Minute, MaxBytes: 40_000})
	s.config = &media.Config{}
	s.engine.SetCover(func(*media.Config, time.Duration) (Cover, error) { return &fakeCover{}, nil }, true)
	s.size = 10
	s.run(20 * time.Second)
	s.protect(10 * time.Second)
	s.run(10 * time.Second)
	s.size = 400
	s.run(30 * time.Second)

	s.size = 10 // the bit rate went back down
	s.run(30 * time.Second)
	n := len(s.sent)
	s.protect(10 * time.Second)
	s.run(30 * time.Second)

	s.assertAge(n, 10*time.Second)
	if st := s.status(); st.Protection != ProtectionProtected || st.Warning != "" {
		t.Errorf("status = %+v", st)
	}
	s.checkContinuity()
}

// A stream that returns with another configuration while the protected delay is
// held must not expose it.
func TestPublisherRestartWhileProtected(t *testing.T) {
	s := covered(t, true)
	s.run(20 * time.Second)
	s.protect(10 * time.Second)
	s.run(10 * time.Second)

	n := len(s.sent)
	s.ingest = false
	s.run(2 * time.Second)
	s.ingest, s.session, s.dts, s.config = true, 2, 0, &media.Config{}
	s.run(30 * time.Second)

	s.assertAge(n, 10*time.Second)
	if st := s.status(); st.Protection != ProtectionProtected || st.Exposed {
		t.Errorf("status = %+v", st)
	}
	s.checkContinuity()
	s.checkSync()
}

// The two failures together: the buffer overflows under protection, then the
// publisher leaves and returns. Every audio and video packet of gameplay is
// measured, from the first failure until protection holds again.
func TestProtectedAgeThroughOverflowAndPublisherRecovery(t *testing.T) {
	const protected = 10 * time.Second
	for _, outage := range []time.Duration{500 * time.Millisecond, 3 * time.Second, 25 * time.Second} {
		t.Run(outage.String(), func(t *testing.T) {
			s := newSim(t, buffer.Limits{MaxAge: 11 * time.Minute, MaxBytes: 40_000})
			s.config = &media.Config{}
			s.engine.SetCover(func(*media.Config, time.Duration) (Cover, error) { return &fakeCover{}, nil }, true)
			s.size = 10
			s.run(20 * time.Second)
			s.protect(protected)
			s.run(15 * time.Second)

			start := len(s.sent)
			s.size = 400 // overflow: only a few seconds fit
			s.run(20 * time.Second)
			s.ingest = false
			s.run(outage)
			s.ingest, s.session, s.dts, s.size = true, 2, 0, 10
			s.run(5 * time.Second)
			s.protect(protected)
			s.run(40 * time.Second)

			s.assertAge(start, protected)
			gameplay, screen := s.since(start)
			var video, audio int
			for _, f := range gameplay {
				// only what arrived after the publisher returned counts as recovery
				if f.Packet.Session != 2 {
					continue
				}
				if f.Packet.Kind == media.KindVideo {
					video++
				} else {
					audio++
				}
			}
			if video == 0 || audio == 0 || len(screen) == 0 {
				t.Fatalf("after recovery: %d video and %d audio packets, %d screen packets", video, audio, len(screen))
			}
			if st := s.status(); st.Protection != ProtectionProtected || st.Exposed {
				t.Errorf("status = %+v", st)
			}
			s.checkContinuity()
			s.checkSync()
		})
	}
}

// A transition screen that cannot be built (a picture size it does not support)
// costs availability, never privacy: nothing younger than the protection delay
// goes out, whether protection arms from nothing or the delay is raised on air.
func TestProtectionFailsClosedWithoutTransitionScreen(t *testing.T) {
	broken := func() *sim {
		s := defaultSim(t)
		s.config = &media.Config{}
		s.engine.SetCover(func(*media.Config, time.Duration) (Cover, error) {
			return nil, errors.New("unsupported source resolution")
		}, true)
		return s
	}

	t.Run("arming without history", func(t *testing.T) {
		s := broken()
		s.run(10 * time.Second)
		armed := len(s.sent)
		s.protect(30 * time.Second)
		s.run(8 * time.Second)
		if st := s.status(); st.Protection == ProtectionProtected || st.Exposed {
			t.Fatalf("status = %+v", st)
		}
		if gameplay, _ := s.since(armed); len(gameplay) != 0 {
			t.Fatalf("%d gameplay packets sent while accumulating", len(gameplay))
		}
		if st := s.status(); st.Warning == "" || st.Protection != ProtectionError {
			t.Errorf("the missing screen is not reported: %+v", st)
		}
		s.run(40 * time.Second)
		s.assertAge(armed, 30*time.Second)
		if st := s.status(); st.Protection != ProtectionProtected {
			t.Errorf("protection never held once the history was there: %+v", st)
		}
	})

	t.Run("raising the delay on air", func(t *testing.T) {
		s := broken()
		s.run(40 * time.Second)
		s.protect(10 * time.Second)
		s.run(15 * time.Second)
		raised := len(s.sent)
		s.protect(30 * time.Second)
		s.run(60 * time.Second)
		s.assertAge(raised, 10*time.Second) // never younger than what was held
		if st := s.status(); st.Exposed {
			t.Errorf("exposed: %+v", st)
		}
	})
}

package delay

import (
	"errors"
	"sync"
	"testing"
	"time"
)

// The reported sequence: nothing ordinary may shorten what protection holds, and
// a refusal leaves everything as it was.
func TestOrdinaryChangesNeverShortenProtection(t *testing.T) {
	s := covered(t, true)
	s.run(60 * time.Second)
	s.protect(30 * time.Second)
	s.run(40 * time.Second)
	armed := len(s.sent)

	for _, d := range []time.Duration{29, 15, 1, 0} {
		for name, change := range map[string]func() error{
			"SetDelay": func() error { return s.engine.SetDelay(d*time.Second, s.now) },
			"Protect":  func() error { return s.engine.Protect(d*time.Second, s.now) },
		} {
			err := change()
			if d == 0 && name == "Protect" {
				if !errors.Is(err, ErrNoDelay) {
					t.Errorf("Protect(0): %v", err)
				}
				continue
			}
			if !errors.Is(err, ErrWouldWeaken) {
				t.Errorf("%s(%ds) = %v, want ErrWouldWeaken", name, d, err)
			}
			s.run(time.Second)
			st := s.status()
			if st.Requested != 30*time.Second || st.Protection != ProtectionProtected || st.Exposed || st.Covering {
				t.Fatalf("after %s(%ds): %+v", name, d, st)
			}
		}
	}
	s.assertAge(armed, 30*time.Second)
	s.checkContinuity()
}

// A change asked for by name lowers or ends protection, in one step.
func TestProtectionIsLoweredOnlyByName(t *testing.T) {
	s := covered(t, true)
	s.run(60 * time.Second)
	s.protect(30 * time.Second)
	s.run(40 * time.Second)

	lowered := len(s.sent)
	s.lower(10 * time.Second)
	s.run(10 * time.Second)
	s.assertAge(lowered, 10*time.Second)
	if st := s.status(); st.Protection != ProtectionProtected || st.Requested != 10*time.Second {
		t.Fatalf("after lowering: %+v", st)
	}
	// and it holds at the new value
	if err := s.engine.SetDelay(5*time.Second, s.now); !errors.Is(err, ErrWouldWeaken) {
		t.Fatalf("SetDelay(5s) = %v", err)
	}

	s.engine.GoLive(s.now)
	s.run(5 * time.Second)
	if st := s.status(); st.Protection != ProtectionDisabled || st.State != StateLive {
		t.Fatalf("after going live: %+v", st)
	}
}

// Protection is not claimed once there is nothing on air, and the request is
// kept for when the video comes back.
func TestProtectionIsNotClaimedWithNothingOnAir(t *testing.T) {
	s := covered(t, true)
	s.run(30 * time.Second)
	s.protect(10 * time.Second)
	s.run(20 * time.Second)
	if st := s.status(); st.Protection != ProtectionProtected {
		t.Fatalf("before the publisher left: %+v", st)
	}

	s.ingest = false
	s.run(5 * time.Second)
	if st := s.status(); st.Protection != ProtectionProtected {
		t.Errorf("delayed gameplay still on air, reported %s", st.Protection)
	}
	s.run(30 * time.Second)
	st := s.status()
	if st.Protection != ProtectionArming || st.State != StateIdle || st.Covering {
		t.Errorf("drained: %+v", st)
	}
	if st.Requested != 10*time.Second {
		t.Errorf("the requested protection was forgotten: %v", st.Requested)
	}
}

// Time passing without video fills no buffer.
func TestBufferingDoesNotAdvanceWithoutVideo(t *testing.T) {
	s := covered(t, false)
	s.ingest = false
	s.set(5 * time.Second)
	s.run(20 * time.Second)
	if st := s.status(); st.Progress != 0 || st.Remaining != 5*time.Second || st.State == StateDelayed {
		t.Errorf("with no video: %+v", st)
	}
}

// Changes from several callers at once, while media is being sent, never leave
// less protected than the longest ordinary request made.
func TestConcurrentChangesKeepTheMinimum(t *testing.T) {
	s := covered(t, true)
	s.run(30 * time.Second)
	s.protect(10 * time.Second)

	var wg sync.WaitGroup
	for worker := range 8 {
		wg.Go(func() {
			for i := range 200 {
				d := time.Duration(1+(worker*7+i)%20) * time.Second
				if i%2 == 0 {
					_ = s.engine.SetDelay(d, s.now)
				} else {
					_ = s.engine.Protect(d, s.now)
				}
				if st := s.engine.Status(s.now); st.Requested < 10*time.Second ||
					st.Protection == ProtectionDisabled {
					t.Errorf("protection weakened: %+v", st)
					return
				}
			}
		})
	}
	wg.Wait()
	if st := s.status(); st.Requested != 20*time.Second {
		t.Errorf("requested %v, want the longest asked for", st.Requested)
	}
}

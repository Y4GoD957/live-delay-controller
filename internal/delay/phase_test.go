package delay

import (
	"fmt"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/Y4GoD957/live-delay-controller/internal/media"
)

// Issue #48: a destination decoding at a constant frame rate counts frame slots
// from the first picture it receives. Every cut may land slightly off those
// slots, and the error must not add up over the many cuts of a long stream: at
// half a frame, the 16/17 ms timestamps of the source put every third picture in
// the slot of its neighbour.
// publish advances the clock with a publisher session that began at start: its
// timestamps count from zero again, as after a reconnection. A nil start is a
// publisher that is away.
func (s *realSim) publish(d time.Duration, session uint64, start time.Time) {
	for end := s.now.Add(d); s.now.Before(end); s.now = s.now.Add(time.Millisecond) {
		if session != 0 {
			at := s.now.Sub(start)
			for ms(time.Duration(s.v)*v60) <= at {
				s.buf.Append(&media.Packet{Kind: media.KindVideo, Session: session, DTS: ms(time.Duration(s.v) * v60),
					Keyframe: s.v%120 == 0, Data: []byte{1}, Arrival: s.now, Config: s.cfg})
				s.v++
			}
			for ms(time.Duration(s.a)*a48) <= at {
				s.buf.Append(&media.Packet{Kind: media.KindAudio, Session: session, DTS: ms(time.Duration(s.a) * a48),
					Data: []byte{1}, Arrival: s.now, Config: s.cfg})
				s.a++
			}
		}
		frames, _ := s.engine.Poll(s.now)
		for _, f := range frames {
			s.out = append(s.out, sent{f, s.now})
		}
	}
}

// offTheGrid is how far the output presentation times get from the frame slots a
// constant frame rate decoder counts from the first picture, and how many
// pictures land in a slot already used. Timestamps are cut to whole
// milliseconds, as they are on the wire.
func offTheGrid(out []sent) (worst time.Duration, shared int) {
	var origin time.Duration
	used := map[int64]bool{}
	first := true
	var base time.Duration
	for _, f := range out {
		if first {
			base = f.DTS
		}
		if f.Packet.Kind != media.KindVideo {
			first = false
			continue
		}
		pts := (f.DTS - base).Truncate(time.Millisecond) + f.Packet.PTSOffset.Truncate(time.Millisecond)
		if first || len(used) == 0 {
			origin, first = pts, false
		}
		slot := (int64(pts-origin)*60 + int64(time.Second)/2) / int64(time.Second)
		at := origin + time.Duration(slot/60)*time.Second + time.Duration(slot%60)*time.Second/60
		worst = max(worst, (pts - at).Abs())
		if used[slot] {
			shared++
		}
		used[slot] = true
	}
	return worst, shared
}

// Issue #48: the failed soaks reported equal timestamps where the hole left by a
// publisher reconnection was replayed under a delay, after many delay changes.
// A destination at a constant frame rate counts slots from the first picture it
// receives, so no cut may leave the output between those slots, and the error
// must not add up over a long stream.
func TestOutputStaysOnTheDecoderGridAcrossReconnections(t *testing.T) {
	for _, seed := range []uint64{1, 2, 3, 4} {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			rng := rand.New(rand.NewPCG(seed, 48))
			s := newRealSim()
			session, start := uint64(1), s.now
			s.publish(12*time.Second, session, start)
			for i := range 40 {
				d := []time.Duration{2, 3, 5, 7}[rng.IntN(4)] * time.Second
				var err error
				if i%2 == 0 {
					err = s.engine.Protect(d, s.now)
				} else {
					err = s.engine.SetDelay(d, s.now)
				}
				if err != nil {
					t.Fatal(err)
				}
				s.publish(12*time.Second+time.Duration(rng.IntN(1000))*time.Millisecond, session, start)
				s.publish(time.Duration(1500+rng.IntN(2000))*time.Millisecond, 0, start)
				session, start, s.v, s.a = session+1, s.now, 0, 0
				s.publish(10*time.Second+time.Duration(rng.IntN(1000))*time.Millisecond, session, start)
			}
			worst, shared := offTheGrid(s.out)
			t.Logf("%d pictures sharing a slot, worst distance from the grid %v", shared, worst)
			if shared != 0 {
				t.Errorf("%d pictures share a decoder frame slot, up to %v off the grid", shared, worst)
			}
		})
	}
}

// Issue #48, the second finding: each entry into and exit from the transition
// screen spliced the next frames in at once, so the output timestamps ran ahead
// of the clock by up to a frame per splice, without limit over reconnections.
func TestReconnectionsDoNotRunTheOutputAheadOfTheClock(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	s := newRealSim()
	session, start := uint64(1), s.now
	s.publish(12*time.Second, session, start)
	if err := s.engine.SetDelay(6*time.Second, s.now); err != nil {
		t.Fatal(err)
	}
	s.publish(14*time.Second, session, start)
	for i := range 40 {
		s.publish(time.Duration(1500+rng.IntN(2000))*time.Millisecond, 0, start)
		session, start, s.v, s.a = session+1, s.now, 0, 0
		s.publish(14*time.Second+time.Duration(rng.IntN(1000))*time.Millisecond, session, start)

		first, last := s.out[0], s.out[len(s.out)-1]
		ahead := (last.DTS - first.DTS) - last.at.Sub(first.at)
		if ahead.Abs() > 2*v60 {
			t.Fatalf("after reconnection %d the output is %v from real time", i+1, ahead)
		}
	}
}

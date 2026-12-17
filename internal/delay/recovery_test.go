package delay

import (
	"fmt"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/Y4GoD957/live-delay-controller/internal/media"
)

// feed is a 720p60 publisher that can fall behind the clock and catch up.
type feed struct {
	*realSim
	pos    time.Duration // how much of its media the publisher has sent
	rate   float64       // how fast it catches up, in media per real time
	jitter time.Duration // unevenness of arrival
}

// gradual is the catch-up of the FFmpeg test publisher, burst sends everything
// at once, as a socket that was not being read.
const (
	gradual = 1.05
	burst   = 1e6
)

func newFeed(rate float64) *feed { return &feed{realSim: newRealSim(), rate: rate} }

func (f *feed) play(d time.Duration, stalled bool) {
	var late time.Duration
	for end := f.now.Add(d); f.now.Before(end); f.now = f.now.Add(time.Millisecond) {
		if f.jitter > 0 && f.now.Sub(t0)%(100*time.Millisecond) == 0 {
			late = rand.N(f.jitter)
		}
		if !stalled {
			want := f.now.Sub(t0) - late
			f.pos = max(f.pos, min(want, f.pos+time.Duration(f.rate*float64(time.Millisecond))))
		}
		for {
			video, audio := ms(time.Duration(f.v)*v60), ms(time.Duration(f.a)*a48)
			if video <= f.pos && video <= audio {
				f.buf.Append(&media.Packet{Kind: media.KindVideo, Session: 1, DTS: video, PTSOffset: 50 * time.Millisecond,
					Keyframe: f.v%120 == 0, Data: []byte{1}, Arrival: f.now, Config: f.cfg})
				f.v++
			} else if audio <= f.pos {
				f.buf.Append(&media.Packet{Kind: media.KindAudio, Session: 1, DTS: audio,
					Data: []byte{1}, Arrival: f.now, Config: f.cfg})
				f.a++
			} else {
				break
			}
		}
		frames, _ := f.engine.Poll(f.now)
		for _, fr := range frames {
			f.out = append(f.out, sent{fr, f.now})
		}
	}
}

// leads returns how far the video timestamps got ahead of the clock at most, and
// where they ended.
func leads(out []sent) (worst, end time.Duration) {
	for _, o := range out {
		if o.Packet.Kind != media.KindVideo {
			continue
		}
		end = (o.DTS - out[0].DTS) - o.at.Sub(out[0].at)
		worst = max(worst, end)
	}
	return worst, end
}

// skipped counts the jumps forward in the gameplay sent, and how much they left out.
func skipped(out []sent) (jumps int, total time.Duration) {
	var last time.Duration
	seen := false
	for _, o := range out {
		if o.Cover || o.Packet.Kind != media.KindVideo {
			continue
		}
		if seen && o.Packet.DTS-last > 20*time.Millisecond {
			jumps, total = jumps+1, total+o.Packet.DTS-last-v60
		}
		last, seen = o.Packet.DTS, true
	}
	return jumps, total
}

// desync is the largest difference between the offset that turned source into
// output timestamps for audio and the one for the video sent before it. They
// share one offset, so anything above zero moves sound against picture.
func desync(out []sent) (worst time.Duration) {
	var video time.Duration
	seen := false
	for _, o := range out {
		offset := o.DTS - o.Packet.DTS
		switch {
		case o.Cover:
			seen = false
		case o.Packet.Kind == media.KindVideo:
			video, seen = offset, true
		case seen:
			worst = max(worst, (offset - video).Abs())
		}
	}
	return worst
}

// check verifies what must hold after any recovery.
func check(t *testing.T, f *feed, want time.Duration) {
	t.Helper()
	worst, end := leads(f.out)
	if worst > 150*time.Millisecond || end > 150*time.Millisecond {
		t.Errorf("output ran %v ahead of the clock, %v at the end", worst, end)
	}
	s := f.engine.Status(f.now)
	if s.Requested != want || s.State == StateError || s.Resyncs != 0 || s.Clamps != 0 {
		t.Errorf("status: %+v", s)
	}
	if extra := s.Applied - want; extra > 300*time.Millisecond || extra < -20*time.Millisecond {
		t.Errorf("applied delay %v, requested %v", s.Applied, want)
	}
	var last [3]time.Duration
	var sentKind [3]bool
	for _, o := range f.out {
		if k := o.Packet.Kind; sentKind[k] && o.DTS <= last[k] {
			t.Fatalf("timestamps went from %v to %v", last[k], o.DTS)
		} else {
			last[k], sentKind[k] = o.DTS, true
		}
	}
	if apart := desync(f.out); apart != 0 {
		t.Errorf("audio and video offsets %v apart", apart)
	}
	if worst, shared := offTheGrid(f.out); worst > 2*time.Millisecond || shared != 0 {
		t.Errorf("%v off the frame grid, %d slots shared", worst, shared)
	}
}

// protected fails if gameplay younger than held left from the index on.
func protected(t *testing.T, out []sent, from int, held time.Duration) {
	t.Helper()
	for _, o := range out[from:] {
		if !o.Cover && o.at.Sub(o.Packet.Arrival) < held {
			t.Fatalf("under protection a packet left %v after it arrived, under %v", o.at.Sub(o.Packet.Arrival), held)
		}
	}
}

type delayChange struct {
	name    string
	protect bool // on before the stall
	apply   func(e *Engine, now time.Time) error
	want    time.Duration
}

var changes = []delayChange{
	{name: "no change", want: 5 * time.Second},
	{name: "delay raised", want: 8 * time.Second,
		apply: func(e *Engine, now time.Time) error { return e.SetDelay(8*time.Second, now) }},
	{name: "delay lowered", want: 2 * time.Second,
		apply: func(e *Engine, now time.Time) error { return e.SetDelay(2*time.Second, now) }},
	{name: "back to live", want: 0,
		apply: func(e *Engine, now time.Time) error { return e.SetDelay(0, now) }},
	{name: "protection turned on", want: 8 * time.Second,
		apply: func(e *Engine, now time.Time) error { return e.Protect(8*time.Second, now) }},
	{name: "protection raised", protect: true, want: 8 * time.Second,
		apply: func(e *Engine, now time.Time) error { return e.Protect(8*time.Second, now) }},
	{name: "protection lowered", protect: true, want: 2 * time.Second,
		apply: func(e *Engine, now time.Time) error { return e.ChangeProtection(2*time.Second, now) }},
}

// The defect of issue #48: after a stall, timestamps ran ahead of the clock and
// stayed there, above all when the delay was changed meanwhile.
func TestOutputRecoversAfterStalls(t *testing.T) {
	publishers := map[string]struct {
		rate     float64
		computer bool // the application stops too
	}{
		"computer stalls": {burst, true},
		"publisher burst": {burst, false},
		"publisher slow":  {gradual, false},
	}
	for name, pub := range publishers {
		for _, stall := range []time.Duration{500 * time.Millisecond, time.Second, 2500 * time.Millisecond, 5 * time.Second, 10 * time.Second} {
			for _, c := range changes {
				for _, after := range []time.Duration{500 * time.Millisecond, 2 * time.Second, 6 * time.Second} {
					t.Run(fmt.Sprintf("%s/%v/%s/%v later", name, stall, c.name, after), func(t *testing.T) {
						f := newFeed(pub.rate)
						f.play(20*time.Second, false)
						start := f.engine.SetDelay
						if c.protect {
							start = f.engine.Protect
						}
						if err := start(5*time.Second, f.now); err != nil {
							t.Fatal(err)
						}
						f.play(20*time.Second, false)
						guarded := len(f.out)

						if pub.computer {
							f.now = f.now.Add(stall)
						} else {
							f.play(stall, true)
						}
						f.play(after, false)
						if c.apply != nil {
							if err := c.apply(f.engine, f.now); err != nil {
								t.Fatal(err)
							}
						}
						// a slow publisher needs twenty times the stall to catch up
						f.play(40*time.Second+22*stall, false)

						check(t, f, c.want)
						if c.protect {
							protected(t, f.out, guarded, min(5*time.Second, c.want))
						}
						if c.apply != nil && c.want >= 5*time.Second {
							protected(t, f.out, len(f.out)-600, c.want)
						}
						s := f.engine.Status(f.now)
						// only what a lowered delay and the surplus of the stall
						// leave no room for is skipped, up to the next keyframe
						allowed := max(5*time.Second-c.want, 0) + stall + 2*time.Second
						if _, lost := skipped(f.out[guarded:]); lost > allowed {
							t.Errorf("%v of gameplay left out, at most %v expected", lost, allowed)
						}
						if c.apply == nil {
							// nothing to jump over: every frame goes out, once
							if jumps, lost := skipped(f.out[guarded:]); jumps != 0 || s.Recoveries != 0 {
								t.Errorf("%d jumps (%v left out), %d recoveries without a delay change", jumps, lost, s.Recoveries)
							}
						}
						if s.Recoveries > 3 {
							t.Errorf("%d recoveries", s.Recoveries)
						}
					})
				}
			}
		}
	}
}

// Stalls must not add up, however many there are.
func TestRepeatedStallsDoNotAccumulate(t *testing.T) {
	for _, rate := range []float64{burst, gradual} {
		f := newFeed(rate)
		f.play(20*time.Second, false)
		want := 5 * time.Second
		if err := f.engine.Protect(want, f.now); err != nil {
			t.Fatal(err)
		}
		f.play(20*time.Second, false)
		guarded := len(f.out)
		for i := range 20 {
			f.play(2500*time.Millisecond, true)
			f.play(time.Duration(i%5)*time.Second+500*time.Millisecond, false)
			want = []time.Duration{8, 5, 3, 6}[i%4] * time.Second
			if err := f.engine.ChangeProtection(want, f.now); err != nil {
				t.Fatal(err)
			}
			f.play(20*time.Second, false)
		}
		f.play(20*time.Minute, false) // 50 s were lost, repaid at a twentieth
		check(t, f, want)
		protected(t, f.out, guarded, 3*time.Second)
		if s := f.engine.Status(f.now); s.Protection != ProtectionProtected {
			t.Errorf("protection %s", s.Protection)
		}
	}
}

// A new publisher session in the middle of a recovery starts from the clock.
func TestReconnectionDuringRecovery(t *testing.T) {
	f := newFeed(burst)
	f.play(20*time.Second, false)
	if err := f.engine.ChangeProtection(5*time.Second, f.now); err != nil {
		t.Fatal(err)
	}
	f.play(20*time.Second, false)
	f.play(2500*time.Millisecond, true)
	f.play(time.Second, false)
	if err := f.engine.ChangeProtection(2*time.Second, f.now); err != nil {
		t.Fatal(err)
	}
	f.play(2*time.Second, false)
	f.publish(5*time.Second, 0, time.Time{})
	f.publish(60*time.Second, 2, f.now)

	if worst, _ := leads(f.out); worst > 150*time.Millisecond {
		t.Errorf("output ran %v ahead of the clock", worst)
	}
	s := f.engine.Status(f.now)
	if extra := s.Applied - 2*time.Second; extra > 300*time.Millisecond || extra < -20*time.Millisecond {
		t.Errorf("applied delay %v", s.Applied)
	}
}

// An hour with an uneven publisher and no stall must not trigger anything.
func TestHealthyUnevenPublisherIsLeftAlone(t *testing.T) {
	f := newFeed(burst)
	f.jitter = 80 * time.Millisecond
	f.play(20*time.Second, false)
	if err := f.engine.SetDelay(5*time.Second, f.now); err != nil {
		t.Fatal(err)
	}
	f.play(time.Hour, false)

	s := f.engine.Status(f.now)
	if s.Recoveries != 0 {
		t.Errorf("%d recoveries with a healthy publisher", s.Recoveries)
	}
	if jumps, lost := skipped(f.out[5000:]); jumps != 0 {
		t.Errorf("%d jumps, %v left out", jumps, lost)
	}
	if worst, _ := leads(f.out); worst > 200*time.Millisecond {
		t.Errorf("output ran %v ahead of the clock", worst)
	}
}

// The jump back is the engine's own business: what is on air is still delayed at
// least as much as asked, so protection must not appear to drop meanwhile.
func TestRecoveryKeepsTheStateAndProtection(t *testing.T) {
	f := newFeed(burst)
	f.play(20*time.Second, false)
	if err := f.engine.Protect(5*time.Second, f.now); err != nil {
		t.Fatal(err)
	}
	f.play(20*time.Second, false)
	f.play(2500*time.Millisecond, true)
	// six seconds later, six seconds of delay starts inside what arrived at once
	f.play(6*time.Second, false)
	if err := f.engine.Protect(6*time.Second, f.now); err != nil {
		t.Fatal(err)
	}
	for f.engine.Status(f.now).Protection != ProtectionProtected {
		f.play(100*time.Millisecond, false)
	}
	during := 0
	for range 600 {
		f.play(100*time.Millisecond, false)
		s := f.engine.Status(f.now)
		if s.State != StateDelayed || s.Protection != ProtectionProtected || s.Exposed {
			t.Fatalf("after %d recoveries: %+v", s.Recoveries, s)
		}
		if f.engine.recovering() {
			during++
		}
	}
	if during == 0 {
		t.Fatal("no recovery was observed")
	}
}

package delay

import (
	"errors"
	"testing"
	"time"

	"github.com/Y4GoD957/live-delay-controller/internal/buffer"
	"github.com/Y4GoD957/live-delay-controller/internal/media"
)

const (
	tick  = 10 * time.Millisecond
	frame = 100 * time.Millisecond // video frame interval of the simulated source
	gop   = 2 * time.Second
	cts   = 200 * time.Millisecond // PTS offset of keyframes (B-frame reordering)
	// a cut may add up to this much delay so timestamps stay on the wall clock
	settle = 2*frame + tick
)

var t0 = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// sim drives the engine with a virtual clock and a synthetic publisher that
// emits video and audio every 100 ms with a keyframe every 2 s.
type sim struct {
	t       *testing.T
	buf     *buffer.Buffer
	engine  *Engine
	now     time.Time
	dts     time.Duration
	session uint64
	ingest  bool
	polling bool
	size    int       // payload bytes per packet
	slot    time.Time // nominal arrival of the next source frame
	config  *media.Config
	sent    []sent
}

type sent struct {
	Frame
	at time.Time
}

func newSim(t *testing.T, limits buffer.Limits) *sim {
	buf := buffer.New(limits)
	return &sim{
		t:       t,
		buf:     buf,
		engine:  New(buf, 10*time.Minute, t0),
		now:     t0,
		slot:    t0,
		session: 1,
		ingest:  true,
		polling: true,
		size:    1,
	}
}

func defaultSim(t *testing.T) *sim {
	return newSim(t, buffer.Limits{MaxAge: 11 * time.Minute, MaxBytes: 1 << 30})
}

func (s *sim) run(d time.Duration) {
	for end := s.now.Add(d); s.now.Before(end); s.now = s.now.Add(tick) {
		if s.ingest && s.slot.Before(s.now.Add(-frame)) {
			s.slot = s.now // publisher resumed after a pause
		}
		// real arrivals jitter: 0, 20 or 40 ms after the nominal instant
		jitter := time.Duration(s.dts/frame%3) * 2 * tick
		if s.ingest && !s.now.Before(s.slot.Add(jitter)) {
			s.slot = s.slot.Add(frame)
			key := s.dts%gop == 0
			offset := frame
			if key {
				offset = cts
			}
			s.buf.Append(&media.Packet{
				Kind: media.KindVideo, Session: s.session, DTS: s.dts, PTSOffset: offset,
				Keyframe: key, Data: make([]byte, s.size), Arrival: s.now, Config: s.config,
			})
			s.buf.Append(&media.Packet{
				Kind: media.KindAudio, Session: s.session, DTS: s.dts, Data: make([]byte, s.size), Arrival: s.now,
				Config: s.config,
			})
			s.dts += frame
		}

		if !s.polling {
			continue
		}
		frames, _ := s.engine.Poll(s.now)
		for _, f := range frames {
			s.sent = append(s.sent, sent{f, s.now})
		}
	}
}

func (s *sim) set(d time.Duration) {
	if err := s.engine.SetDelay(d, s.now); err != nil {
		s.t.Fatalf("SetDelay(%v): %v", d, err)
	}
}

// lower is the deliberate change of what protection holds.
func (s *sim) lower(d time.Duration) {
	if err := s.engine.ChangeProtection(d, s.now); err != nil {
		s.t.Fatalf("ChangeProtection(%v): %v", d, err)
	}
}

func (s *sim) status() Status { return s.engine.Status(s.now) }

// checkContinuity verifies the guarantees that hold across any sequence of
// delay changes.
func (s *sim) checkContinuity() {
	t := s.t
	t.Helper()

	var last [3]time.Duration
	var seen [3]bool
	var maxPTS time.Duration
	var prev sent

	for i, f := range s.sent {
		p := f.Packet
		if seen[p.Kind] && f.DTS <= last[p.Kind] {
			t.Fatalf("frame %d: DTS of stream %d not increasing: %v after %v", i, p.Kind, f.DTS, last[p.Kind])
		}
		last[p.Kind], seen[p.Kind] = f.DTS, true

		// decoders round to the frame rate, so a cut needs a full frame of spacing
		if p.IsVideoKeyframe() && i > 0 && f.DTS+p.PTSOffset < maxPTS+frame {
			t.Fatalf("frame %d: keyframe presented at %v, less than a frame after %v", i, f.DTS+p.PTSOffset, maxPTS)
		}
		if p.Kind == media.KindVideo {
			maxPTS = max(maxPTS, f.DTS+p.PTSOffset)

			// a jump in source position may only happen at a keyframe
			if prev.Packet != nil && (p.Session != prev.Packet.Session || p.DTS != prev.Packet.DTS+frame) && !p.Keyframe {
				t.Fatalf("frame %d: jumped from %v to %v without a keyframe", i, prev.Packet.DTS, p.DTS)
			}
			if prev.Packet != nil && f.DTS-prev.DTS < frame {
				t.Fatalf("frame %d: video DTS advanced only %v", i, f.DTS-prev.DTS)
			}
			prev = f
		}

		if i > 0 {
			gotOutput := f.DTS - s.sent[0].DTS
			gotWall := f.at.Sub(s.sent[0].at)
			if drift := gotOutput - gotWall; drift < -time.Second || drift > time.Second {
				t.Fatalf("frame %d: output timeline drifted %v from the wall clock", i, drift)
			}
		}
	}
}

// checkSync checks that audio and video of the same source instant keep
// the same output timestamp.
func (s *sim) checkSync() {
	s.t.Helper()
	video := map[time.Time]time.Duration{}
	for _, f := range s.sent {
		if f.Packet.Kind == media.KindVideo {
			video[f.Packet.Arrival] = f.DTS
			continue
		}
		if v, ok := video[f.Packet.Arrival]; ok && v != f.DTS {
			s.t.Fatalf("A/V skew of %v at source %v", f.DTS-v, f.Packet.DTS)
		}
	}
}

func (s *sim) lastAge() time.Duration {
	f := s.sent[len(s.sent)-1]
	return f.at.Sub(f.Packet.Arrival)
}

// applied reports whether got is the requested delay: never meaningfully less,
// and at most the settle time more.
func applied(got, want time.Duration) bool {
	return got >= want-tick && got <= want+settle
}

func TestLiveModeIsPassThrough(t *testing.T) {
	s := defaultSim(t)
	s.run(5 * time.Second)

	for _, f := range s.sent {
		if age := f.at.Sub(f.Packet.Arrival); age != 0 {
			t.Fatalf("live frame held for %v", age)
		}
	}
	if len(s.sent) != 100 {
		t.Errorf("sent %d frames, want 100", len(s.sent))
	}
	if st := s.status(); st.State != StateLive || st.Applied != 0 {
		t.Errorf("status = %+v", st)
	}
	s.checkContinuity()
}

func TestEnableDelayRewindsToExactDelay(t *testing.T) {
	s := defaultSim(t)
	s.run(60 * time.Second)
	before := s.sent[len(s.sent)-1].Packet.DTS

	s.set(30 * time.Second)
	if st := s.status(); st.State != StateTransition {
		t.Errorf("state after request = %s, want transition", st.State)
	}
	s.run(gop + tick)

	if st := s.status(); st.State != StateDelayed || !applied(st.Applied, 30*time.Second) {
		t.Fatalf("status = %+v", st)
	}
	if got := s.sent[len(s.sent)-1].Packet.DTS; got >= before {
		t.Errorf("did not rewind: source position %v, was %v", got, before)
	}
	s.run(20 * time.Second)
	if !applied(s.lastAge(), 30*time.Second) {
		t.Errorf("age = %v, want 30s", s.lastAge())
	}
	s.checkContinuity()
	s.checkSync()
}

func TestDisableDelayReturnsToLive(t *testing.T) {
	s := defaultSim(t)
	s.run(30 * time.Second)
	s.set(10 * time.Second)
	s.run(10 * time.Second)

	s.set(0)
	s.run(gop + tick)

	if st := s.status(); st.State != StateLive || !applied(st.Applied, 0) {
		t.Fatalf("status = %+v", st)
	}
	s.run(5 * time.Second)
	if !applied(s.lastAge(), 0) {
		t.Errorf("still %v behind live", s.lastAge())
	}
	s.checkContinuity()
	s.checkSync()
}

func TestDelayBeyondBufferKeepsSendingUntilAccumulated(t *testing.T) {
	s := defaultSim(t)
	s.run(5 * time.Second)

	s.set(15 * time.Second)
	s.run(time.Second)
	st := s.status()
	if st.State != StateBuffering || st.Progress <= 0 || st.Progress >= 1 || st.Remaining <= 0 {
		t.Fatalf("status = %+v", st)
	}
	if s.lastAge() != 0 {
		t.Errorf("output should still be live while buffering, age = %v", s.lastAge())
	}

	s.run(12 * time.Second)
	if st := s.status(); st.State != StateDelayed || !applied(st.Applied, 15*time.Second) {
		t.Fatalf("status = %+v", st)
	}
	s.checkContinuity()
}

func TestRepeatedChangesStayContinuous(t *testing.T) {
	s := defaultSim(t)
	s.run(20 * time.Second)

	steps := []struct {
		delay time.Duration
		wait  time.Duration
	}{
		{5 * time.Second, 3 * time.Second},
		{15 * time.Second, 3 * time.Second},
		{10 * time.Second, 300 * time.Millisecond}, // superseded before it applies
		{0, 100 * time.Millisecond},
		{12 * time.Second, 5 * time.Second},
		{5 * time.Second, 5 * time.Second},
		{0, 5 * time.Second},
		{20 * time.Second, 7 * time.Second},
		{0, 3 * time.Second},
	}
	for _, step := range steps {
		s.set(step.delay)
		s.run(step.wait)
		s.checkContinuity()
	}
	s.checkSync()

	if st := s.status(); st.State != StateLive || st.Resyncs != 0 || st.Clamps != 0 {
		t.Errorf("status = %+v", st)
	}
}

func TestManyChangesDoNotAccumulateDrift(t *testing.T) {
	s := defaultSim(t)
	s.run(10 * time.Second)
	for range 100 {
		s.set(4 * time.Second)
		s.run(gop + tick)
		s.set(0)
		s.run(gop + tick)
	}

	last := s.sent[len(s.sent)-1]
	drift := (last.DTS - s.sent[0].DTS) - last.at.Sub(s.sent[0].at)
	if drift.Abs() > time.Second {
		t.Fatalf("output timeline drifted %v after 200 changes", drift)
	}
	s.checkContinuity()
}

// A publisher may send its first packets faster than real time, and its clock
// may drift for hours. Neither may turn into extra delay after later changes.
func TestSourceClockAheadDoesNotAddDelay(t *testing.T) {
	s := defaultSim(t)
	for range 30 { // 3 s of media arriving at once
		offset := frame
		if s.dts%gop == 0 {
			offset = cts
		}
		s.buf.Append(&media.Packet{
			Kind: media.KindVideo, Session: 1, DTS: s.dts, PTSOffset: offset,
			Keyframe: s.dts%gop == 0, Data: []byte{1}, Arrival: s.now,
		})
		s.dts += frame
	}
	s.run(10 * time.Second)

	s.set(5 * time.Second)
	s.run(5 * time.Second)
	if !applied(s.lastAge(), 5*time.Second) {
		t.Errorf("delayed: age = %v, want 5s", s.lastAge())
	}
	s.set(0)
	s.run(5 * time.Second)
	if !applied(s.lastAge(), 0) {
		t.Errorf("live: age = %v, want near zero", s.lastAge())
	}
}

func TestCancelPendingChange(t *testing.T) {
	s := defaultSim(t)
	s.run(10 * time.Second)

	s.set(5 * time.Second)
	s.set(0)

	if st := s.status(); st.State != StateLive {
		t.Errorf("state = %s, want live", st.State)
	}
}

func TestDelayRequestedBeforeAnyMediaHoldsOutput(t *testing.T) {
	s := defaultSim(t)
	s.set(10 * time.Second)
	s.run(9 * time.Second)

	if len(s.sent) != 0 {
		t.Fatalf("sent %d frames before the delay elapsed", len(s.sent))
	}
	s.run(2 * time.Second)
	if len(s.sent) == 0 || !applied(s.lastAge(), 10*time.Second) {
		t.Fatalf("output did not start at the requested delay")
	}
}

func TestDelayedPlaybackDrainsAfterIngestStops(t *testing.T) {
	s := defaultSim(t)
	s.run(20 * time.Second)
	s.set(10 * time.Second)
	s.run(5 * time.Second)

	s.ingest = false
	count := len(s.sent)
	s.run(20 * time.Second)

	// about 10 s of buffered video and audio remain
	if got := len(s.sent) - count; got < 190 || got > 210 {
		t.Errorf("drained %d frames, want about 200", got)
	}
}

func TestIngestRestartRebasesTimestamps(t *testing.T) {
	s := defaultSim(t)
	s.run(10 * time.Second)

	s.ingest = false
	s.run(3 * time.Second)
	s.ingest, s.session, s.dts = true, 2, 0
	s.run(10 * time.Second)

	if last := s.sent[len(s.sent)-1]; last.Packet.Session != 2 {
		t.Fatal("new session not played")
	}
	s.checkContinuity()
}

func TestMemoryLimitIsReported(t *testing.T) {
	// every packet is one byte: room for about 5 s of media
	s := newSim(t, buffer.Limits{MaxAge: time.Hour, MaxBytes: 100})
	s.run(20 * time.Second)
	s.set(60 * time.Second)
	s.run(10 * time.Second)

	st := s.status()
	if st.State != StateError || st.Warning == "" {
		t.Fatalf("status = %+v", st)
	}
	if s.lastAge() != 0 {
		t.Errorf("healthy output should continue, age = %v", s.lastAge())
	}
}

func TestStalledReaderResyncsWithoutLosingTheDelay(t *testing.T) {
	s := newSim(t, buffer.Limits{MaxAge: 15 * time.Second, MaxBytes: 1 << 30})
	s.run(20 * time.Second)
	s.set(10 * time.Second)
	s.run(5 * time.Second)

	s.polling = false // for example, a suspended process
	s.run(30 * time.Second)
	s.polling = true
	s.run(10 * time.Second)

	st := s.status()
	if st.Resyncs == 0 || st.State != StateDelayed || !applied(s.lastAge(), 10*time.Second) {
		t.Errorf("status = %+v, age = %v", st, s.lastAge())
	}
}

func TestBitrateGrowthBeyondMemoryReducesDelayInsteadOfStalling(t *testing.T) {
	s := newSim(t, buffer.Limits{MaxAge: time.Hour, MaxBytes: 1000})
	s.run(20 * time.Second)
	s.set(10 * time.Second)
	s.run(5 * time.Second)

	s.size = 10 // ten times the bitrate: only about 5 s now fit
	start := len(s.sent)
	s.run(30 * time.Second)

	for i := start + 1; i < len(s.sent); i++ {
		if gap := s.sent[i].at.Sub(s.sent[i-1].at); gap > gop+time.Second {
			t.Fatalf("output stalled for %v", gap)
		}
	}
	st := s.status()
	if st.State != StateError || st.Warning == "" || st.Applied >= 10*time.Second {
		t.Errorf("status = %+v", st)
	}
	s.checkContinuity()
}

func TestSetDelayRange(t *testing.T) {
	e := New(buffer.New(buffer.Limits{MaxAge: time.Minute, MaxBytes: 1}), time.Minute, t0)
	for _, d := range []time.Duration{-time.Second, time.Minute + 1} {
		if err := e.SetDelay(d, t0); !errors.Is(err, ErrOutOfRange) {
			t.Errorf("SetDelay(%v) = %v", d, err)
		}
	}
}

// Decoders and transcoders place frames on a grid of the frame rate. A cut that
// lands between two grid positions makes them round neighbouring frames onto the
// same one, dropping frames for the whole segment.
func TestCutsStayOnTheFrameGrid(t *testing.T) {
	s := defaultSim(t)
	s.run(20 * time.Second)
	// changes at instants unrelated to the frame boundaries
	for i := range 12 {
		s.set(time.Duration(3+i%4) * time.Second)
		s.run(5*time.Second + time.Duration(i*13)*time.Millisecond)
		s.set(0)
		s.run(5*time.Second + time.Duration(i*7)*time.Millisecond)
	}

	var last time.Duration
	seen := false
	for i, f := range s.sent {
		if f.Packet.Kind != media.KindVideo {
			continue
		}
		pts := f.DTS + f.Packet.PTSOffset
		if f.Packet.IsVideoKeyframe() && seen {
			off := (pts - last) % frame
			if off > 2*time.Millisecond && off < frame-2*time.Millisecond {
				t.Fatalf("frame %d: keyframe lands %v off the grid", i, off)
			}
		}
		if !seen || pts > last {
			last, seen = pts, true
		}
	}
	s.checkContinuity()
	s.checkSync()
}

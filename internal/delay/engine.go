// Package delay decides which buffered packet is sent next and with which
// timestamp. See docs/architecture.md for the model.
package delay

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/Y4GoD957/live-delay-controller/internal/buffer"
	"github.com/Y4GoD957/live-delay-controller/internal/media"
)

// ErrOutOfRange is returned for a delay that is negative or above the maximum.
var ErrOutOfRange = errors.New("delay out of range")

// State describes what the engine is doing.
type State string

// Engine states.
const (
	StateIdle       State = "idle"       // no media sent yet and nothing requested to wait for
	StateLive       State = "live"       // sending the newest content
	StateDelayed    State = "delayed"    // sending content at the requested delay
	StateBuffering  State = "buffering"  // accumulating enough content for the request
	StateTransition State = "transition" // waiting for the next keyframe boundary
	StateError      State = "error"      // the request cannot be reached
)

// Frame is a packet scheduled for output.
type Frame struct {
	Packet *media.Packet
	DTS    time.Duration // output decoding timestamp
	Cover  bool          // transition screen, not gameplay
}

// Status is a snapshot for user interfaces and the API.
type Status struct {
	State     State
	Requested time.Duration
	Applied   time.Duration // measured age of the last packet when it was sent
	Progress  float64       // 0..1 while a change is pending, 1 otherwise
	Remaining time.Duration // estimated time until a pending change applies
	Resyncs   uint64        // forced jumps because unsent content was evicted
	Clamps    uint64        // timestamps adjusted to stay monotonic
	// Recoveries counts the jumps back to the requested delay after late media
	// had to be held.
	Recoveries uint64
	Warning    string

	Protection Protection
	Covering   bool // the transition screen is on air
	// Exposed is true while the gameplay being sent is younger than requested,
	// which includes plain live output.
	Exposed bool
}

type change struct {
	delay       time.Duration
	requestedAt time.Time
	recovery    bool // back to the requested delay after holding late media
}

// Engine reads the buffer at a configurable delay. All methods are safe for
// concurrent use. Time is always passed in, so behaviour is deterministic.
type Engine struct {
	mu       sync.Mutex
	buf      *buffer.Buffer
	maxDelay time.Duration
	changed  chan struct{}

	requested time.Duration
	target    time.Duration // delay of the change currently applied
	delay     time.Duration // delay used for pacing: target plus any cut wait
	pending   *change

	playing   bool
	cursor    uint64
	needKey   bool // next packet sent must be a video keyframe
	cutDTS    time.Duration
	session   uint64
	sourceDTS time.Duration // source DTS of the last media packet sent
	timeline  timeline

	newCover CoverFactory
	cover    *cover
	coverErr error
	covers   uint64 // cover periods started, for their session numbers
	startup  bool   // cover while the first delay accumulates
	strict   bool   // protection: never send gameplay younger than requested
	reached  bool   // protection has been enforced since it was armed

	applied  time.Duration
	sentAt   time.Time // when gameplay was last sent
	degraded bool      // the delay was reduced because the content did not fit
	resyncs  uint64
	clamps   uint64

	surplus    surplus
	recoveries uint64
}

// New returns an engine that starts in live mode.
func New(buf *buffer.Buffer, maxDelay time.Duration, now time.Time) *Engine {
	return &Engine{
		buf:      buf,
		maxDelay: maxDelay,
		changed:  make(chan struct{}, 1),
		pending:  &change{requestedAt: now},
	}
}

// MaxDelay returns the largest delay that can be requested.
func (e *Engine) MaxDelay() time.Duration {
	return e.maxDelay
}

// SetDelay requests a new delay. Zero returns to live. Output continues
// unchanged until the change can be applied on a keyframe.
//
// While protection is on it only ever raises what protection holds: a shorter
// delay, zero included, is refused for every caller. Leaving or lowering
// protection is asked for by name, with GoLive, Unprotect or ChangeProtection.
func (e *Engine) SetDelay(d time.Duration, now time.Time) error {
	e.mu.Lock()
	err := e.weakens(d)
	if err == nil {
		err = e.setDelay(d, now)
	}
	e.mu.Unlock()
	if err != nil {
		return err
	}
	e.wake()
	return nil
}

// GoLive removes protection and returns to live in one step, for a caller that
// asked for exactly that.
func (e *Engine) GoLive(now time.Time) {
	e.mu.Lock()
	e.strict = false
	_ = e.setDelay(0, now) // zero is always in range
	e.mu.Unlock()
	e.wake()
}

// ErrWouldWeaken is returned when a change would leave protection or lower the
// delay it is holding without having asked for that.
var ErrWouldWeaken = errors.New("would weaken protection")

// weakens refuses d when protection is holding more than that. The lock is held,
// so the check and the change that follows cannot be separated.
func (e *Engine) weakens(d time.Duration) error {
	if e.strict && d < e.requested {
		return fmt.Errorf("%w: %v is below the %v held by protection", ErrWouldWeaken, d, e.requested)
	}
	return nil
}

// setDelay is SetDelay with the lock held.
func (e *Engine) setDelay(d time.Duration, now time.Time) error {
	if d < 0 || d > e.maxDelay {
		return fmt.Errorf("%w: %v (maximum %v)", ErrOutOfRange, d, e.maxDelay)
	}
	e.requested = d
	degraded := e.degraded
	e.degraded = false
	switch {
	case e.playing && d == e.target && !degraded:
		e.pending = nil
	case e.pending == nil || e.pending.delay != d:
		e.pending = &change{delay: d, requestedAt: now}
	}
	return nil
}

func (e *Engine) wake() {
	select {
	case e.changed <- struct{}{}:
	default:
	}
}

type cut struct {
	seq   uint64
	due   time.Time // when the keyframe reaches the requested age
	ready time.Time // when the jump is performed, at or slightly after due
}

// cutPoint returns where and when the pending change applies: the first
// keyframe that has not yet reached the requested age at request time.
func (e *Engine) cutPoint() (cut, bool) {
	if e.pending == nil {
		return cut{}, false
	}
	seq, p, ok := e.buf.KeyframeSince(e.pending.requestedAt.Add(-e.pending.delay))
	if !ok {
		return cut{}, false
	}

	c := cut{seq: seq, due: p.Arrival.Add(e.pending.delay)}
	c.ready = c.due
	if earliest := e.timeline.earliest(p); earliest.After(c.ready) {
		c.ready = earliest
	}
	return c, true
}

// Poll returns every frame due at now, and the next instant at which more work
// is already scheduled (zero if the engine is waiting for new media).
func (e *Engine) Poll(now time.Time) ([]Frame, time.Time) {
	e.mu.Lock()
	defer e.mu.Unlock()

	var frames []Frame
	for {
		// under protection a position younger than requested is abandoned: it
		// will be reached again through a cut once it is old enough
		if e.strict && e.playing && e.delay < e.requested {
			e.playing = false
		}
		c, hasCut := e.cutPoint()

		var next *media.Packet
		if e.playing {
			if first := e.buf.First(); e.cursor < first {
				e.resync(first, now)
				if e.strict && e.delay < e.requested {
					continue // abandon the position before anything is sent
				}
			}
			next = e.buf.Get(e.cursor)
		}

		if next != nil {
			due := e.sendAt(next)
			// the old position is not sent past the instant of the jump
			if !due.After(now) && (!hasCut || due.Before(c.due)) {
				e.cover = nil
				if f, ok := e.emit(next, now); ok {
					frames = append(frames, f)
					e.watchSurplus(next, now)
				}
				e.cursor++
				continue
			}
		}

		// the transition screen fills the time until the jump or the next
		// content, and is never scheduled past either
		var limit time.Time
		if hasCut {
			limit = c.due
		}
		if next != nil && (!hasCut || next.Arrival.Add(e.delay).Before(c.due)) {
			limit = next.Arrival.Add(e.delay)
		}
		var coverWake time.Time
		if e.needsCover(next, now) {
			var covered []Frame
			covered, coverWake = e.coverFrames(now, limit)
			frames = append(frames, covered...)
		}

		if hasCut && !c.ready.After(now) {
			e.cursor = c.seq
			e.target = e.pending.delay
			// waiting past the due instant adds that much delay; keeping the
			// shorter one would send the backlog in a burst
			e.delay = e.target + c.ready.Sub(c.due)
			e.pending = nil
			e.playing = true
			e.needKey = true
			e.cover = nil
			e.reached = e.strict
			e.surplus = surplus{}
			continue
		}

		var wake time.Time
		if next != nil {
			if due := e.sendAt(next); !hasCut || due.Before(c.due) {
				wake = due
			}
		}
		if hasCut && (wake.IsZero() || c.ready.Before(wake)) {
			wake = c.ready
		}
		if !coverWake.IsZero() && (wake.IsZero() || coverWake.Before(wake)) {
			wake = coverWake
		}
		return frames, wake
	}
}

// resync skips forward after unsent content was evicted from the buffer. If the
// oldest content left is younger than the delay, the buffer cannot hold the
// delay: waiting would starve the outputs, so the delay is reduced and the
// engine reports an error instead.
func (e *Engine) resync(first uint64, now time.Time) {
	e.resyncs++
	e.needKey = true
	seq, ok := e.buf.KeyframeFrom(first)
	if !ok {
		e.cursor = first
		return
	}
	e.cursor = seq

	if p := e.buf.Get(seq); p != nil && now.Sub(p.Arrival) < e.delay {
		e.delay = now.Sub(p.Arrival)
		e.degraded = true
	}
}

func (e *Engine) emit(p *media.Packet, now time.Time) (Frame, bool) {
	if e.timeline.started && p.Session != e.session {
		e.needKey = true
	}

	if e.needKey {
		if !p.IsVideoKeyframe() {
			return Frame{}, false
		}
		_, frame := e.buf.Source() // averaged, so exact enough to count frames
		e.timeline.rebase(p, now, frame, e.buf.PreciseFrame())
		e.needKey = false
		e.cutDTS = p.DTS
		e.session = p.Session
	}

	// audio interleaved after the keyframe but older than it
	if p.DTS < e.cutDTS {
		return Frame{}, false
	}

	if e.cover == nil {
		e.sourceDTS = p.DTS
	}
	dts, clamped := e.timeline.stamp(p, now)
	if clamped {
		e.clamps++
	}
	if e.cover == nil {
		e.applied = now.Sub(p.Arrival)
		e.sentAt = now
	}

	return Frame{Packet: p, DTS: dts, Cover: e.cover != nil}, true
}

// Status returns a snapshot at the given instant.
func (e *Engine) Status(now time.Time) (s Status) {
	e.mu.Lock()
	defer e.mu.Unlock()

	s = Status{
		Requested:  e.requested,
		Applied:    e.applied,
		Progress:   1,
		Resyncs:    e.resyncs,
		Clamps:     e.clamps,
		Recoveries: e.recoveries,
	}
	// playing, but the source is gone and everything buffered has been sent
	idle := e.playing && now.Sub(e.sentAt) > sourceStale
	defer func() { e.describeProtection(&s, idle) }()

	if e.strict && !e.playing && e.pending == nil {
		s.State = StateError
		s.Warning = "the buffer memory limit cannot hold the protected delay"
		return
	}

	if e.pending == nil || e.recovering() {
		if e.degraded {
			s.State = StateError
			s.Warning = "delay was reduced: the buffer memory limit cannot hold it"
		} else if idle {
			s.State = StateIdle
		} else if e.target == 0 {
			s.State = StateLive
		} else {
			s.State = StateDelayed
		}
		return
	}

	stats := e.buf.Stats()
	cutAt := e.pending.requestedAt.Add(e.pending.delay)
	if c, ok := e.cutPoint(); ok {
		cutAt = c.ready
	}
	if cutAt.After(now) {
		s.Remaining = cutAt.Sub(now)
	}
	if total := cutAt.Sub(e.pending.requestedAt); total > 0 {
		s.Progress = min(max(float64(now.Sub(e.pending.requestedAt))/float64(total), 0), 1)
	} else {
		s.Progress = 0
	}

	// time passing without video fills nothing
	if newest, _ := e.buf.Source(); e.pending.delay > 0 && !e.playing && (newest == nil || now.Sub(newest.Arrival) > sourceStale) {
		s.Progress, s.Remaining = 0, e.pending.delay
	}

	switch {
	case stats.ByteLimited && stats.Duration < e.pending.delay:
		s.State = StateError
		s.Warning = "buffer memory limit is too low for the requested delay"
	case stats.Packets == 0 && e.pending.delay == 0:
		s.State = StateIdle
	case stats.Duration < e.pending.delay:
		s.State = StateBuffering
	default:
		s.State = StateTransition
	}
	return
}

// Run sends frames to sink at their scheduled times until ctx is cancelled.
// sink must not block.
func (e *Engine) Run(ctx context.Context, sink func(Frame)) {
	timer := time.NewTimer(time.Hour)
	defer timer.Stop()

	for {
		frames, wake := e.Poll(time.Now())
		for _, f := range frames {
			sink(f)
		}

		wait := time.Hour
		if !wake.IsZero() {
			wait = time.Until(wake)
		}
		timer.Reset(wait)

		select {
		case <-ctx.Done():
			return
		case <-e.buf.Updated():
		case <-e.changed:
		case <-timer.C:
		}
	}
}

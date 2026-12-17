package delay

import (
	"errors"
	"time"

	"github.com/Y4GoD957/live-delay-controller/internal/media"
)

const (
	// sourceStale is how long without input before the transition screen stops:
	// it covers waiting for delayed content, not a stream that has ended.
	sourceStale = 3 * time.Second
	// coverGap is the shortest hole in delayed playback worth covering, as left
	// by a publisher that reconnected.
	coverGap = time.Second
	// coverSessions keeps cover periods distinct from ingest sessions.
	coverSessions = uint64(1) << 63
	// maxCoverLag drops cover frames that are already late instead of sending
	// them in a burst.
	maxCoverLag = 500 * time.Millisecond
)

// Cover produces the transition screen.
type Cover interface {
	FrameInterval() time.Duration
	AudioInterval() time.Duration // zero without audio
	Restart()                     // the next video packet must be a keyframe
	Video(remaining time.Duration) *media.Packet
	Audio() *media.Packet
}

// CoverFactory builds a transition screen matching the incoming stream.
type CoverFactory func(source *media.Config, frame time.Duration) (Cover, error)

type cover struct {
	source  *media.Config
	media   Cover
	started time.Time
	video   int // packets produced
	audio   int
}

// Protection is the stream sniping protection state.
type Protection string

// Protection states. Only Protected and Degraded mean that the requested delay
// is being enforced on gameplay; the others mean none is being sent younger than
// requested, but the delayed gameplay is not on air yet.
const (
	ProtectionDisabled      Protection = "disabled"
	ProtectionArming        Protection = "arming"
	ProtectionProtected     Protection = "protected"
	ProtectionTransitioning Protection = "transitioning"
	ProtectionDegraded      Protection = "degraded" // enforced, but a destination is not receiving
	ProtectionError         Protection = "error"
)

// ErrNoDelay is returned when protection is requested without a delay.
var ErrNoDelay = errors.New("protection requires a delay above zero")

// SetCover installs the transition screen. startup also uses it while a delay
// set before the stream began accumulates.
func (e *Engine) SetCover(f CoverFactory, startup bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.newCover, e.startup = f, startup
	e.cover, e.coverErr = nil, nil
}

// Protect arms stream sniping protection: from now on no gameplay younger than d
// is sent. Until delayed gameplay is available the transition screen is shown,
// or nothing at all if there is none. Content already sent cannot be recalled.
// While protection is on it arms or raises it, never lowers it.
func (e *Engine) Protect(d time.Duration, now time.Time) error {
	return e.protect(d, now, false)
}

// ChangeProtection sets the delay protection holds, lower values included, for a
// caller that asked for exactly that. Protection stays on throughout.
func (e *Engine) ChangeProtection(d time.Duration, now time.Time) error {
	return e.protect(d, now, true)
}

func (e *Engine) protect(d time.Duration, now time.Time, lower bool) error {
	if d == 0 {
		return ErrNoDelay
	}
	// one critical section: playout must never see the new delay without the
	// guarantee
	e.mu.Lock()
	wasStrict := e.strict
	if !lower {
		if err := e.weakens(d); err != nil {
			e.mu.Unlock()
			return err
		}
	}
	if err := e.setDelay(d, now); err != nil {
		e.mu.Unlock()
		return err
	}
	e.strict = true
	if !wasStrict {
		e.reached = e.playing && (e.pending == nil || e.recovering()) && e.delay >= d
	}
	if !e.playing && e.pending == nil {
		e.pending = &change{delay: d, requestedAt: now}
	}
	e.mu.Unlock()

	e.wake()
	return nil
}

// Unprotect leaves protection and keeps the requested delay, without the strict
// guarantee.
func (e *Engine) Unprotect(now time.Time) {
	e.mu.Lock()
	e.strict = false
	if !e.playing && e.pending == nil {
		e.pending = &change{delay: e.requested, requestedAt: now}
	}
	e.mu.Unlock()
	e.wake()
}

// needsCover reports whether the transition screen belongs on air now.
func (e *Engine) needsCover(next *media.Packet, now time.Time) bool {
	var wanted bool
	switch {
	case !e.playing:
		// once on air it stays until a jump, even if the request changed
		wanted = e.cover != nil || e.requested > 0 && (e.strict || e.startup && !e.timeline.started)
	case e.requested > 0:
		// a hole in delayed playback
		wanted = e.cover != nil || next != nil && next.Arrival.Add(e.delay).Sub(now) > coverGap && !e.onlyLate(next)
	}

	newest, _ := e.buf.Source()
	if !wanted || newest == nil || now.Sub(newest.Arrival) > sourceStale {
		e.cover = nil
		return false
	}
	return true
}

// onlyLate reports whether next carries on from the last packet sent: nothing
// is missing, it only arrived late, as after the computer stalled. The screen
// would spend timestamps on a time the media still accounts for, leaving the
// output that far ahead of the clock for good (issue #48). Sending nothing until
// the media is due keeps the two together.
func (e *Engine) onlyLate(next *media.Packet) bool {
	return e.timeline.started && next.Session == e.session && next.DTS-e.sourceDTS <= coverGap
}

// coverFrames returns the cover packets due at now and when the next one is.
// Nothing is scheduled at or after limit, when set.
func (e *Engine) coverFrames(now, limit time.Time) ([]Frame, time.Time) {
	if e.newCover == nil {
		return nil, time.Time{}
	}
	newest, frame := e.buf.Source()
	if e.cover == nil || e.cover.source.Video != newest.Config.Video || e.cover.source.Audio != newest.Config.Audio {
		generator, err := e.newCover(newest.Config, frame)
		e.coverErr = err
		if err != nil {
			e.cover = nil
			return nil, time.Time{}
		}
		generator.Restart()
		// the screen begins only when a whole frame of real time has passed
		// since what was sent: splicing it in at once would put the output
		// timestamps ahead of the clock, a little more at every splice
		started := now
		if at := e.timeline.earliest(&media.Packet{}); at.After(started) {
			started = at
		}
		e.cover = &cover{source: newest.Config, media: generator, started: started}
		e.covers++
		e.needKey = true
	}
	c := e.cover

	// after a stall, continue from now rather than replaying the missed frames
	interval := c.media.FrameInterval()
	if lag := now.Sub(c.started.Add(time.Duration(c.video) * interval)); lag > maxCoverLag {
		c.started = c.started.Add(lag)
	}

	var remaining time.Duration
	if e.pending != nil {
		at := e.pending.requestedAt.Add(e.pending.delay)
		if k, ok := e.cutPoint(); ok {
			at = k.due
		}
		remaining = at.Sub(now)
	}

	var frames []Frame
	for {
		video := time.Duration(c.video) * interval
		at, isAudio, offset := c.started.Add(video), false, video
		if a := c.media.AudioInterval(); a > 0 {
			audio := time.Duration(c.audio) * a
			if audio < video {
				at, isAudio, offset = c.started.Add(audio), true, audio
			}
		}
		// the last frame leaves a whole frame free for what follows
		if !limit.IsZero() && !at.Before(limit.Add(-interval)) {
			return frames, time.Time{}
		}
		if at.After(now) {
			return frames, at
		}

		var p *media.Packet
		if isAudio {
			p = c.media.Audio()
			c.audio++
		} else {
			p = c.media.Video(remaining)
			c.video++
		}
		p.Session = coverSessions | e.covers
		p.DTS = offset
		p.Arrival = at
		if f, ok := e.emit(p, now); ok {
			frames = append(frames, f)
		}
	}
}

// describeProtection fills the protection fields of a snapshot.
func (e *Engine) describeProtection(s *Status, idle bool) {
	s.Covering = e.cover != nil
	s.Exposed = !s.Covering && e.playing && (e.requested == 0 || e.delay < e.requested)
	s.Protection = ProtectionDisabled
	if s.Covering {
		s.Applied = 0
	}
	if e.coverErr != nil && !e.playing {
		s.Warning = "no transition screen: " + e.coverErr.Error() + "; nothing is being sent"
	}
	if !e.strict {
		return
	}

	switch {
	case s.State == StateError, !e.playing && e.coverErr != nil:
		s.Protection = ProtectionError
	case idle && !s.Covering:
		// armed, with nothing on air to protect
		s.Protection = ProtectionArming
	case e.playing && (e.pending == nil || e.recovering()) && e.delay >= e.requested && !s.Covering &&
		e.applied >= e.requested: // what was last sent, not only what is intended
		s.Protection = ProtectionProtected
	case e.reached:
		s.Protection = ProtectionTransitioning
	default:
		s.Protection = ProtectionArming
	}
}

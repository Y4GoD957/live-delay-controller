package delay

import (
	"time"

	"github.com/Y4GoD957/live-delay-controller/internal/media"
)

// After the computer stalls, media can arrive much faster than it was made. Sent
// at its arrival plus the delay, it pushes the output timestamps ahead of the
// clock, and a jump made meanwhile leaves them there for good (issue #48). So
// video is also held until the clock reaches its timestamp. What is held adds to
// the delay, and once that surplus is steady the engine jumps to the requested
// delay on a keyframe, as when the delay is lowered.
const (
	// maxLead is how far a video timestamp may run ahead of the clock. It covers
	// the unevenness of a healthy publisher.
	maxLead = 100 * time.Millisecond
	// maxHold bounds the wait. A larger lead is a broken publisher timestamp,
	// and freezing the output for it would be worse.
	maxHold = 30 * time.Second
	// maxBehind is the surplus delay tolerated before jumping back.
	maxBehind = 200 * time.Millisecond
	// behindSettle is how long the surplus must stop growing before the jump, so
	// that a publisher still catching up is not chased with jump after jump.
	behindSettle = 2 * time.Second
	// behindGrowth is the unevenness that does not count as growing.
	behindGrowth = 50 * time.Millisecond
)

// surplus is extra delay being watched: since when, and how much it was.
type surplus struct {
	since time.Time
	level time.Duration
}

// sendAt is when the packet p at the playout position is due.
func (e *Engine) sendAt(p *media.Packet) time.Time {
	due := p.Arrival.Add(e.delay)
	// audio follows the video in buffer order; a jump or a new publisher session
	// sets new timestamps from the clock
	if p.Kind != media.KindVideo || !e.timeline.started || e.needKey || p.Session != e.session {
		return due
	}
	paced := e.timeline.anchor.Add(p.DTS + e.timeline.offset - maxLead)
	if wait := paced.Sub(due); wait > 0 && wait <= maxHold {
		return paced
	}
	return due
}

// watchSurplus schedules the jump back to the requested delay once video has
// been leaving later than that for a while.
func (e *Engine) watchSurplus(p *media.Packet, now time.Time) {
	if p.Kind != media.KindVideo {
		return
	}
	behind := now.Sub(p.Arrival) - e.delay
	switch {
	case behind <= maxBehind || e.pending != nil:
		e.surplus = surplus{}
	case e.surplus.since.IsZero() || behind > e.surplus.level+behindGrowth:
		e.surplus = surplus{since: now, level: behind}
	case now.Sub(e.surplus.since) >= behindSettle:
		e.pending = &change{delay: e.target, requestedAt: now, recovery: true}
		e.surplus = surplus{}
		e.recoveries++
	}
}

// recovering reports whether the only pending jump is the one back to the
// requested delay, which is not a change the user asked for.
func (e *Engine) recovering() bool {
	return e.playing && e.pending != nil && e.pending.recovery
}

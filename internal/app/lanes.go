package app

import (
	"sync/atomic"
	"time"

	"github.com/Y4GoD957/live-delay-controller/internal/buffer"
	"github.com/Y4GoD957/live-delay-controller/internal/delay"
	"github.com/Y4GoD957/live-delay-controller/internal/ingest"
	"github.com/Y4GoD957/live-delay-controller/internal/output"
)

// A lane is one video on its way from a publisher to its destinations. The
// pipeline always has the main one; a second one, for a vertical canvas, is
// optional. Every delay and protection request goes to all lanes, so there is no
// way to change one and forget the other. See docs/adr/0008.

// Lane is the second video, with its own buffer, delay and publisher.
type Lane struct {
	Buffer *buffer.Buffer
	Engine *delay.Engine
	Ingest *ingest.Server

	lastFrame atomic.Int64 // unix nanoseconds
}

// recentOutput is how long a lane without a publisher still counts: it may be
// sending what it holds.
const recentOutput = 2 * time.Second

func (l *Lane) active(now time.Time) bool {
	return l.Ingest.Status().Publishing || now.Sub(time.Unix(0, l.lastFrame.Load())) < recentOutput
}

// Engines applies every request to the delay engine of each lane.
type Engines struct {
	main       *delay.Engine
	mainActive func(time.Time) bool
	second     *Lane // nil without a second lane
}

// MaxDelay is the largest delay that can be asked for.
func (e *Engines) MaxDelay() time.Duration { return e.main.MaxDelay() }

// SetDelay requests a delay in every lane.
func (e *Engines) SetDelay(d time.Duration, now time.Time) error {
	if err := e.main.SetDelay(d, now); err != nil {
		return err
	}
	if e.second != nil {
		return e.second.Engine.SetDelay(d, now)
	}
	return nil
}

// SetDelayKeepingProtection requests a delay in every lane, refusing what would
// weaken protection.
func (e *Engines) SetDelayKeepingProtection(d time.Duration, now time.Time) error {
	if err := e.main.SetDelayKeepingProtection(d, now); err != nil {
		return err
	}
	if e.second != nil {
		return e.second.Engine.SetDelayKeepingProtection(d, now)
	}
	return nil
}

// Protect arms protection in every lane.
func (e *Engines) Protect(d time.Duration, now time.Time) error {
	if err := e.main.Protect(d, now); err != nil {
		return err
	}
	if e.second != nil {
		return e.second.Engine.Protect(d, now)
	}
	return nil
}

// ProtectKeeping arms protection in every lane, refusing what would weaken it.
func (e *Engines) ProtectKeeping(d time.Duration, now time.Time) error {
	if err := e.main.ProtectKeeping(d, now); err != nil {
		return err
	}
	if e.second != nil {
		return e.second.Engine.ProtectKeeping(d, now)
	}
	return nil
}

// Unprotect removes protection from every lane.
func (e *Engines) Unprotect(now time.Time) {
	e.main.Unprotect(now)
	if e.second != nil {
		e.second.Engine.Unprotect(now)
	}
}

// SetCover replaces the transition screen of every lane.
func (e *Engines) SetCover(f delay.CoverFactory, startup bool) {
	e.main.SetCover(f, startup)
	if e.second != nil {
		e.second.Engine.SetCover(f, startup)
	}
}

// Status is that of the lanes in use, taking the less protected and less
// advanced of the two: nothing is reported as safe while one of them is not.
func (e *Engines) Status(now time.Time) delay.Status {
	s := e.main.Status(now)
	if e.second == nil || !e.second.active(now) {
		return s
	}
	other := e.second.Engine.Status(now)
	if !e.mainActive(now) {
		return other
	}
	return merge(s, other)
}

var protectionRisk = map[delay.Protection]int{
	delay.ProtectionProtected: 0, delay.ProtectionTransitioning: 1, delay.ProtectionArming: 2,
	delay.ProtectionDegraded: 3, delay.ProtectionError: 4, delay.ProtectionDisabled: 5,
}

var stateRisk = map[delay.State]int{
	delay.StateTransition: 1, delay.StateBuffering: 2, delay.StateIdle: 3, delay.StateError: 4,
}

func merge(a, b delay.Status) delay.Status {
	s := a
	if protectionRisk[b.Protection] > protectionRisk[a.Protection] {
		s.Protection = b.Protection
	}
	if stateRisk[b.State] > stateRisk[a.State] {
		s.State = b.State
	}
	s.Applied = min(a.Applied, b.Applied)
	s.Progress = min(a.Progress, b.Progress)
	s.Remaining = max(a.Remaining, b.Remaining)
	s.Exposed = a.Exposed || b.Exposed
	s.Covering = a.Covering || b.Covering
	s.Resyncs = a.Resyncs + b.Resyncs
	s.Clamps = a.Clamps + b.Clamps
	if s.Warning == "" && b.Warning != "" {
		s.Warning = "vertical video: " + b.Warning
	}
	return s
}

// Router keeps each destination on the lane whose video it takes.
type Router struct {
	main, second *output.Manager
	lane         bool // whether the second lane exists
}

// Set creates or replaces a destination. One for the vertical video stays off
// while that lane does not exist: it must never receive the other video.
func (r *Router) Set(d output.Destination) error {
	to, from := r.main, r.second
	if d.Vertical {
		to, from = r.second, r.main
		d.Enabled = d.Enabled && r.lane
	}
	if has(from, d.ID) {
		if err := from.Remove(d.ID); err != nil {
			return err
		}
	}
	return to.Set(d)
}

func has(m *output.Manager, id string) bool {
	for _, d := range m.Destinations() {
		if d.ID == id {
			return true
		}
	}
	return false
}

// Remove deletes a destination.
func (r *Router) Remove(id string) error {
	if has(r.second, id) {
		return r.second.Remove(id)
	}
	return r.main.Remove(id)
}

// Start starts the destinations of every lane.
func (r *Router) Start() {
	r.main.Start()
	r.second.Start()
}

// Stop stops the destinations of every lane.
func (r *Router) Stop() {
	r.main.Stop()
	r.second.Stop()
}

// Running reports whether destinations were started.
func (r *Router) Running() bool { return r.main.Running() }

// Flush discards what is queued for every destination.
func (r *Router) Flush() {
	r.main.Flush()
	r.second.Flush()
}

// Destinations lists all of them.
func (r *Router) Destinations() []output.Destination {
	return append(r.main.Destinations(), r.second.Destinations()...)
}

// Statuses lists the state of all of them.
func (r *Router) Statuses() []output.Status {
	return append(r.main.Statuses(), r.second.Statuses()...)
}

// Broadcast sends a frame of the main video.
func (r *Router) Broadcast(f delay.Frame) { r.main.Broadcast(f) }

// FlushUnsentYounger discards what is queued for the destinations of each lane
// that may be sending something younger than d. It is decided lane by lane: the
// merged status says "covering" when either screen is on air, which would leave
// the gameplay queued in the other lane to go out.
func (p *Pipeline) FlushUnsentYounger(d time.Duration, now time.Time) {
	main, second := p.sendingYounger(d, now)
	if main {
		p.Outputs.main.Flush()
	}
	if second {
		p.Outputs.second.Flush()
	}
}

func (p *Pipeline) sendingYounger(d time.Duration, now time.Time) (main, second bool) {
	younger := func(s delay.Status) bool { return s.Applied < d && !s.Covering }
	main = younger(p.Engine.main.Status(now))
	if p.Second != nil {
		second = younger(p.Second.Engine.Status(now))
	}
	return main, second
}

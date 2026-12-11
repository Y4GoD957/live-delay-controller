package control

import (
	"context"
	"time"
)

const (
	superviseInterval = 250 * time.Millisecond
	// frameFresh is how recent output must be to count as flowing.
	frameFresh = 2 * time.Second
	// idleGrace keeps platform sessions open through a short OBS reconnect.
	idleGrace = 30 * time.Second
)

type action int

const (
	actionNone action = iota
	actionStart
	actionStop
	actionRelease // the stream ended: forget that the user stopped the outputs
)

// decide implements automatic output control. Outputs start when there is media
// to send, not when OBS connects, because platforms drop silent sessions. They
// stop only after delayed content has drained and the stream stayed idle.
func decide(now, lastFrame time.Time, publishing, running, held bool) action {
	flowing := !lastFrame.IsZero() && now.Sub(lastFrame) < frameFresh
	ended := !publishing && !lastFrame.IsZero() && now.Sub(lastFrame) >= idleGrace

	switch {
	case flowing && !running && !held:
		return actionStart
	case ended && running:
		return actionStop
	case ended && held:
		return actionRelease
	}
	return actionNone
}

// Supervise starts and stops outputs with the incoming stream, if enabled in the
// settings, until ctx is cancelled.
func (c *Controller) Supervise(ctx context.Context) {
	c.mu.Lock()
	enabled := c.cfg.AutoStartOutputs
	c.mu.Unlock()
	if !enabled {
		return
	}

	ticker := time.NewTicker(superviseInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			// deciding and starting under the lock: a hold requested meanwhile
			// must not be overtaken by a start decided before it
			c.mu.Lock()
			next := decide(now, c.pipeline.LastFrame(), c.pipeline.Ingest.Status().Publishing, c.pipeline.Outputs.Running(), c.held)
			if next == actionStart {
				c.pipeline.Outputs.Start()
			}
			c.mu.Unlock()

			switch next {
			case actionStop:
				c.pipeline.Outputs.Stop()
				c.setHeld(false)
			case actionRelease:
				c.setHeld(false)
			}
		}
	}
}

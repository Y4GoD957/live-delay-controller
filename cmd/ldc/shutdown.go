package main

import (
	"log/slog"
	"os"
	"runtime/pprof"
	"sync"
	"time"
)

// stallLimit is how long closing may take before it is recorded as stalled.
const stallLimit = 10 * time.Second

// closing records how long each step of shutting down takes. If it stalls, it
// writes where every goroutine is to a file next to the log. It never ends the
// process: that would hide the problem it exists to show.
type closing struct {
	log    *slog.Logger
	stacks string // file written on a stall
	limit  time.Duration

	mu      sync.Mutex
	current string
	started time.Time
	since   time.Time
	timer   *time.Timer
}

// step starts the named step, ending the one before.
func (c *closing) step(name string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	now := time.Now()
	if c.timer == nil {
		c.started = now
		c.timer = time.AfterFunc(c.limit, c.stalled)
	} else {
		c.log.Debug("closing", "step", c.current, "took", now.Sub(c.since).Round(time.Millisecond))
	}
	c.current, c.since = name, now
}

// done ends the last step. It does nothing if closing never started.
func (c *closing) done() {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.timer == nil {
		return
	}
	c.timer.Stop()
	c.log.Info("stopped", "took", time.Since(c.started).Round(time.Millisecond))
}

func (c *closing) stalled() {
	c.mu.Lock()
	step := c.current
	c.mu.Unlock()

	// stacks hold function names and addresses, not the contents of memory
	f, err := os.OpenFile(c.stacks, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err == nil {
		err = pprof.Lookup("goroutine").WriteTo(f, 2)
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
	}
	if err != nil {
		c.log.Error("closing has stalled", "step", step, "error", err)
		return
	}
	c.log.Error("closing has stalled", "step", step, "stacks", c.stacks)
}

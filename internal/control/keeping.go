package control

import (
	"fmt"
	"time"
)

// The tray menu and the shortcuts ask for no confirmation, unlike the window
// when it is about to lower a protected delay. These variants are what they
// call: none of them lowers what strict protection holds. Returning to live and
// switching protection off keep their own entries, which say what they do.

// SetDelayKeeping is SetDelay, refused if it would weaken protection.
func (c *Controller) SetDelayKeeping(d time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.keep(d)
}

func (c *Controller) keep(d time.Duration) error {
	if err := c.pipeline.Engine.SetDelayKeepingProtection(d, time.Now()); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	if d > 0 {
		c.last = d
	}
	return nil
}

// EnableKeeping is Enable, refused if it would weaken protection.
func (c *Controller) EnableKeeping(d time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if d == 0 {
		d = time.Duration(c.cfg.DefaultDelaySeconds) * time.Second
	}
	return c.keep(d)
}

// ToggleKeeping is Toggle, refused while protection holds a delay.
func (c *Controller) ToggleKeeping() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.pipeline.Engine.Status(time.Now()).Requested > 0 {
		return c.keep(0)
	}
	return c.keep(c.last)
}

// StepKeeping is Step, refused if it would weaken protection.
func (c *Controller) StepKeeping(direction int) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.step(direction, c.keep)
}

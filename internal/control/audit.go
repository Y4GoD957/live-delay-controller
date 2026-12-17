package control

import (
	"time"

	"github.com/Y4GoD957/live-delay-controller/internal/delay"
)

// delayMark is what of the delay is worth a line in the log when it changes.
type delayMark struct {
	requested time.Duration
	strict    bool
}

// recordDelay writes changes of the delay and of protection to the log, however
// they were asked for: window, shortcut, tray, integration or scene rule. It is
// called once a second.
func (c *Controller) recordDelay(now time.Time) {
	log := c.pipeline.Logger
	s := c.pipeline.Engine.Status(now)
	mark := delayMark{s.Requested, s.Protection != delay.ProtectionDisabled}
	last := c.audited
	c.audited = mark
	if log == nil || mark == last {
		return
	}
	switch {
	case mark.strict && !last.strict:
		c.protectedSince = now
		log.Info("protection on", "delay", mark.requested)
	case !mark.strict && last.strict:
		log.Info("protection removed", "delay", mark.requested, "after", now.Sub(c.protectedSince).Round(time.Second))
	default:
		log.Info("delay changed", "from", last.requested, "to", mark.requested, "protection", mark.strict)
	}
}

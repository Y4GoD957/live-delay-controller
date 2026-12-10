package control

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Y4GoD957/live-delay-controller/internal/config"
	"github.com/Y4GoD957/live-delay-controller/internal/delay"
)

// Settings are the preferences the interface can edit. Platforms, the transition
// screen and listen addresses are managed separately.
type Settings struct {
	DefaultDelaySeconds    int              `json:"defaultDelaySeconds"`
	ProtectionDelaySeconds int              `json:"protectionDelaySeconds"`
	Presets                []int            `json:"presets"`
	Interface              config.Interface `json:"interface"`
	Hotkeys                []config.Hotkey  `json:"hotkeys"`

	// Applied on the next start.
	MaxDelaySeconds     int    `json:"maxDelaySeconds"`
	MaxBufferMB         int    `json:"maxBufferMB"`
	RetryInitialSeconds int    `json:"retryInitialSeconds"`
	RetryMaxSeconds     int    `json:"retryMaxSeconds"`
	RetryMaxAttempts    int    `json:"retryMaxAttempts"`
	AutoStartOutputs    bool   `json:"autoStartOutputs"`
	LogLevel            string `json:"logLevel"`
}

// Settings returns the editable preferences.
func (c *Controller) Settings() Settings {
	c.mu.Lock()
	defer c.mu.Unlock()
	return Settings{
		DefaultDelaySeconds:    c.cfg.DefaultDelaySeconds,
		ProtectionDelaySeconds: c.cfg.ProtectionDelaySeconds,
		Presets:                slices.Clone(c.cfg.Presets),
		Interface:              c.cfg.Interface,
		Hotkeys:                slices.Clone(c.cfg.Hotkeys),
		MaxDelaySeconds:        c.cfg.MaxDelaySeconds,
		MaxBufferMB:            c.cfg.MaxBufferMB,
		RetryInitialSeconds:    c.cfg.RetryInitialSeconds,
		RetryMaxSeconds:        c.cfg.RetryMaxSeconds,
		RetryMaxAttempts:       c.cfg.RetryMaxAttempts,
		AutoStartOutputs:       c.cfg.AutoStartOutputs,
		LogLevel:               c.cfg.LogLevel,
	}
}

// SetSettings validates and saves preferences. Shortcuts take effect at once.
func (c *Controller) SetSettings(s Settings) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	next := c.cfg
	next.DefaultDelaySeconds = s.DefaultDelaySeconds
	next.ProtectionDelaySeconds = s.ProtectionDelaySeconds
	next.Presets = s.Presets
	next.Interface = s.Interface
	next.Hotkeys = s.Hotkeys
	next.MaxDelaySeconds = s.MaxDelaySeconds
	next.MaxBufferMB = s.MaxBufferMB
	next.RetryInitialSeconds = s.RetryInitialSeconds
	next.RetryMaxSeconds = s.RetryMaxSeconds
	next.RetryMaxAttempts = s.RetryMaxAttempts
	next.AutoStartOutputs = s.AutoStartOutputs
	next.LogLevel = strings.ToLower(s.LogLevel)

	if err := next.Validate(); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	if !slices.Contains([]string{"debug", "info", "warn", "error"}, next.LogLevel) {
		return fmt.Errorf("%w: logLevel must be debug, info, warn or error", ErrInvalid)
	}
	if err := config.Save(c.path, next); err != nil {
		return fmt.Errorf("save settings: %w", err)
	}
	changed := !slices.Equal(c.cfg.Hotkeys, next.Hotkeys)
	c.cfg = next
	if changed && c.applyHotkeys != nil {
		c.hotkeyProblems = c.applyHotkeys(slices.Clone(next.Hotkeys))
	}
	return nil
}

// UseHotkeys registers the configured shortcuts with apply, now and whenever
// they change. apply returns a description of each one that failed.
func (c *Controller) UseHotkeys(apply func([]config.Hotkey) []string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.applyHotkeys = apply
	c.hotkeyProblems = apply(slices.Clone(c.cfg.Hotkeys))
}

// HotkeyProblems lists shortcuts that could not be registered.
func (c *Controller) HotkeyProblems() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string{}, c.hotkeyProblems...)
}

// Broadcasting reports whether media is being published, so that ending the
// application would cut a live stream.
func (c *Controller) Broadcasting() bool {
	last := c.pipeline.LastFrame()
	return c.pipeline.Outputs.Running() && len(c.pipeline.Outputs.Destinations()) > 0 &&
		!last.IsZero() && time.Since(last) < 5*time.Second
}

// Protected reports whether protection is armed.
func (c *Controller) Protected() bool {
	return c.pipeline.Engine.Status(time.Now()).Protection != delay.ProtectionDisabled
}

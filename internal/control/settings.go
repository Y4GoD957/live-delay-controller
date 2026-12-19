package control

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Y4GoD957/live-delay-controller/internal/config"
	"github.com/Y4GoD957/live-delay-controller/internal/delay"
	"github.com/Y4GoD957/live-delay-controller/internal/hotkeys"
)

// Settings are the preferences the interface can edit. Platforms, the transition
// screen and listen addresses are managed separately.
type Settings struct {
	DefaultDelaySeconds    int              `json:"defaultDelaySeconds"`
	ProtectionDelaySeconds int              `json:"protectionDelaySeconds"`
	Presets                []int            `json:"presets"`
	Interface              config.Interface `json:"interface"`
	Updates                config.Updates   `json:"updates"`
	Hotkeys                []config.Hotkey  `json:"hotkeys"` // the active profile's

	PresetList        []config.Preset `json:"presetList"`
	AdjustStepSeconds int             `json:"adjustStepSeconds"`
	// read here, changed through the profile requests
	HotkeyProfiles      []config.HotkeyProfile `json:"hotkeyProfiles"`
	ActiveHotkeyProfile string                 `json:"activeHotkeyProfile"`
	Themes              []config.Theme         `json:"themes"`
	ActiveTheme         string                 `json:"activeTheme"`
	Chat                config.Chat            `json:"chat"`

	// Applied on the next start.
	MaxDelaySeconds     int    `json:"maxDelaySeconds"`
	MaxBufferMB         int    `json:"maxBufferMB"`
	RetryInitialSeconds int    `json:"retryInitialSeconds"`
	RetryMaxSeconds     int    `json:"retryMaxSeconds"`
	RetryMaxAttempts    int    `json:"retryMaxAttempts"`
	AutoStartOutputs    bool   `json:"autoStartOutputs"`
	LogLevel            string `json:"logLevel"`
	// the second video input; applied on the next start
	Vertical config.Vertical `json:"vertical"`
}

// Defaults are the initial preferences, for restoring them in the interface.
type Defaults struct {
	Settings   Settings          `json:"settings"`
	Transition config.Transition `json:"transition"`
}

// DefaultPreferences returns what a new installation starts with.
func DefaultPreferences() Defaults {
	d := config.Default()
	d.Normalize()
	return Defaults{Settings: settingsOf(d), Transition: d.Transition}
}

func settingsOf(c config.Config) Settings {
	return Settings{
		DefaultDelaySeconds:    c.DefaultDelaySeconds,
		ProtectionDelaySeconds: c.ProtectionDelaySeconds,
		Presets:                slices.Clone(c.Presets),
		Interface:              c.Interface,
		Updates:                c.Updates,
		Hotkeys:                slices.Clone(c.Hotkeys),
		MaxDelaySeconds:        c.MaxDelaySeconds,
		MaxBufferMB:            c.MaxBufferMB,
		RetryInitialSeconds:    c.RetryInitialSeconds,
		RetryMaxSeconds:        c.RetryMaxSeconds,
		RetryMaxAttempts:       c.RetryMaxAttempts,
		AutoStartOutputs:       c.AutoStartOutputs,
		LogLevel:               c.LogLevel,
		PresetList:             append([]config.Preset{}, c.PresetList...),
		AdjustStepSeconds:      c.AdjustStepSeconds,
		HotkeyProfiles:         append([]config.HotkeyProfile{}, c.HotkeyProfiles...),
		ActiveHotkeyProfile:    c.ActiveHotkeyProfile,
		Themes:                 append([]config.Theme{}, c.Themes...),
		ActiveTheme:            c.ActiveTheme,
		Chat:                   c.Chat,
		Vertical:               c.Vertical,
	}
}

// Settings returns the editable preferences.
func (c *Controller) Settings() Settings {
	c.mu.Lock()
	defer c.mu.Unlock()
	return settingsOf(c.cfg)
}

// SetSettings validates and saves preferences. Shortcuts take effect at once.
// base is the Revision of the Settings the new ones were made from; every write
// that comes from a client gives it.
func (c *Controller) SetSettings(s Settings, base ...string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if stale(base, settingsOf(c.cfg)) {
		return ErrStale
	}

	if s.PresetList != nil && len(s.PresetList) == 0 {
		return fmt.Errorf("%w: keep at least one preset", ErrInvalid)
	}
	next := c.cfg
	apply(&next, s)
	// one saved before the maximum was lowered stays, marked unavailable
	for _, p := range next.PresetList {
		if p.Seconds > next.MaxDelaySeconds && !slices.Contains(c.cfg.PresetList, p) {
			return fmt.Errorf("%w: preset of %d s is above the maximum delay of %d s", ErrInvalid, p.Seconds, next.MaxDelaySeconds)
		}
	}
	if !slices.Equal(c.cfg.Hotkeys, next.Hotkeys) {
		keys, err := checkShortcuts(next.Hotkeys)
		if err != nil {
			return err
		}
		next.Hotkeys = keys
		next.Normalize() // the active profile holds them too
	}
	if err := check(next); err != nil {
		return err
	}
	if err := config.Save(c.path, next); err != nil {
		return fmt.Errorf("save settings: %w", err)
	}
	changed := !slices.Equal(c.cfg.Hotkeys, next.Hotkeys)
	c.cfg = next
	c.chat.Configure(next.Chat.Enabled, next.Chat.History)
	if changed && c.applyHotkeys != nil {
		c.hotkeyProblems = c.applyHotkeys(slices.Clone(next.Hotkeys))
	}
	return nil
}

// Config returns the configuration as it is now, for reading.
func (c *Controller) Config() config.Config {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cfg
}

// apply puts the preferences into next.
func apply(next *config.Config, s Settings) {
	// a client that only knows the plain list of delays still edits the presets
	// The same delays in another order or repeated are no change: rebuilding the
	// list then would merge and reorder the user's presets.
	if s.PresetList == nil || slices.Equal(s.PresetList, next.PresetList) {
		s.PresetList = next.PresetList
		if s.Presets != nil && !slices.Equal(slices.Compact(slices.Sorted(slices.Values(s.Presets))), next.Presets) {
			s.PresetList = config.PresetsFrom(s.Presets, next.PresetList)
		}
	}
	next.PresetList = s.PresetList
	next.AdjustStepSeconds = s.AdjustStepSeconds
	if s.Themes != nil {
		next.Themes, next.ActiveTheme = s.Themes, s.ActiveTheme
	}
	if s.Chat.History != 0 {
		next.Chat = s.Chat
	}
	if s.Vertical.Address != "" {
		next.Vertical = s.Vertical
	}
	next.DefaultDelaySeconds = s.DefaultDelaySeconds
	next.ProtectionDelaySeconds = s.ProtectionDelaySeconds
	next.Presets = s.Presets
	next.Interface = s.Interface
	next.Updates = s.Updates
	next.Hotkeys = s.Hotkeys
	next.MaxDelaySeconds = s.MaxDelaySeconds
	next.MaxBufferMB = s.MaxBufferMB
	next.RetryInitialSeconds = s.RetryInitialSeconds
	next.RetryMaxSeconds = s.RetryMaxSeconds
	next.RetryMaxAttempts = s.RetryMaxAttempts
	next.AutoStartOutputs = s.AutoStartOutputs
	next.LogLevel = strings.ToLower(s.LogLevel)
	next.Normalize()
}

// checkShortcuts rejects combinations that cannot work and two active ones on
// the same keys, however each was written, and returns them written alike. It
// applies to shortcuts being changed: a file saved earlier still loads.
func checkShortcuts(keys []config.Hotkey) ([]config.Hotkey, error) {
	keys = slices.Clone(keys)
	used := map[hotkeys.Combo]bool{}
	for i, h := range keys {
		if h.Keys == "" {
			continue
		}
		combo, err := hotkeys.Parse(h.Keys)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
		}
		keys[i].Keys = combo.String()
		if h.Disabled {
			continue
		}
		if used[combo] {
			return nil, fmt.Errorf("%w: two active shortcuts use %s", ErrInvalid, combo)
		}
		used[combo] = true
	}
	return keys, nil
}

// check rejects a configuration that must not be saved.
func check(next config.Config) error {
	if err := next.Validate(); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	if !slices.Contains([]string{"debug", "info", "warn", "error"}, next.LogLevel) {
		return fmt.Errorf("%w: logLevel must be debug, info, warn or error", ErrInvalid)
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

// GlobalHotkeys reports whether this run registers system-wide shortcuts.
func (c *Controller) GlobalHotkeys() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.applyHotkeys != nil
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

// CuttingNow reports whether closing the application now would cut something:
// video arriving from OBS, a broadcast, or a protected delay.
func (c *Controller) CuttingNow() bool {
	return c.pipeline.Ingest.Status().Publishing || c.Broadcasting() || c.Protected()
}

// Protected reports whether protection is armed.
func (c *Controller) Protected() bool {
	return c.pipeline.Engine.Status(time.Now()).Protection != delay.ProtectionDisabled
}

package control

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Y4GoD957/live-delay-controller/internal/chat"
	"github.com/Y4GoD957/live-delay-controller/internal/config"
)

// PresetView is a preset as integrations discover it.
type PresetView struct {
	config.Preset
	// Available is false when the preset is longer than the engine allows.
	Available bool `json:"available"`
}

// Presets lists the delay presets in the user's order.
func (c *Controller) Presets() []PresetView {
	c.mu.Lock()
	defer c.mu.Unlock()
	max := c.pipeline.Engine.MaxDelay()
	out := make([]PresetView, 0, len(c.cfg.PresetList))
	for _, p := range c.cfg.PresetList {
		out = append(out, PresetView{p, time.Duration(p.Seconds)*time.Second <= max})
	}
	return out
}

// preset finds a preset by id, or else by name.
func (c *Controller) preset(ref string) (config.Preset, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	i := slices.IndexFunc(c.cfg.PresetList, func(p config.Preset) bool { return p.ID == ref })
	if i < 0 {
		i = slices.IndexFunc(c.cfg.PresetList, func(p config.Preset) bool { return p.Name != "" && strings.EqualFold(p.Name, ref) })
	}
	if i < 0 {
		return config.Preset{}, fmt.Errorf("%w: there is no preset %q", ErrInvalid, ref)
	}
	return c.cfg.PresetList[i], nil
}

// stepTarget is the delay one adjustment above or below the requested one: by
// amount when given, by the configured step, or else to the next preset. The
// second result is false when there is nowhere to go.
func (c *Controller) stepTarget(direction int, amount time.Duration) (time.Duration, bool) {
	c.mu.Lock()
	presets := slices.Clone(c.cfg.Presets)
	step := time.Duration(c.cfg.AdjustStepSeconds) * time.Second
	c.mu.Unlock()

	now := c.pipeline.Engine.Status(time.Now()).Requested
	longest := c.pipeline.Engine.MaxDelay()
	if amount == 0 {
		amount = step
	}
	if amount > 0 {
		next := min(max(now+time.Duration(direction)*amount, 0), longest)
		return next, next != now
	}
	next := time.Duration(-1)
	for _, p := range presets {
		d := time.Duration(p) * time.Second
		if direction > 0 && d > now && d <= longest {
			return d, true
		}
		if direction < 0 && d < now {
			next = d
		}
	}
	if direction < 0 && now > 0 {
		return max(next, 0), true
	}
	return 0, false
}

func newID() (string, error) {
	var raw [6]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw[:]), nil
}

// ProfileRequest changes the shortcut profiles.
type ProfileRequest struct {
	Action string `json:"action"` // "create", "rename", "duplicate", "delete" or "activate"
	ID     string `json:"id"`
	Name   string `json:"name"`
}

// Profiles creates, renames, duplicates, deletes and switches shortcut profiles.
// A copy never carries the permission to remove protection: that is confirmed
// again, shortcut by shortcut.
func (c *Controller) Profiles(r ProfileRequest) (Settings, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	next := c.cfg
	next.HotkeyProfiles = slices.Clone(c.cfg.HotkeyProfiles)
	i := next.Profile(r.ID)
	name := strings.TrimSpace(r.Name)
	if r.Action != "create" && i < 0 {
		return Settings{}, fmt.Errorf("%w: there is no such profile", ErrInvalid)
	}
	activate := func(p config.HotkeyProfile) {
		next.ActiveHotkeyProfile = p.ID
		next.Hotkeys = slices.Clone(p.Hotkeys)
	}

	switch r.Action {
	case "create", "duplicate":
		id, err := newID()
		if err != nil {
			return Settings{}, err
		}
		keys := config.Default().Hotkeys
		if r.Action == "duplicate" {
			keys = slices.Clone(next.HotkeyProfiles[i].Hotkeys)
		}
		for k := range keys {
			keys[k].Confirmed = false
		}
		p := config.HotkeyProfile{ID: id, Name: name, Hotkeys: keys}
		next.HotkeyProfiles = append(next.HotkeyProfiles, p)
		activate(p)
	case "rename":
		next.HotkeyProfiles[i].Name, next.HotkeyProfiles[i].Named = name, true
	case "activate":
		activate(next.HotkeyProfiles[i])
	case "delete":
		if len(next.HotkeyProfiles) == 1 {
			return Settings{}, fmt.Errorf("%w: the last profile cannot be deleted", ErrInvalid)
		}
		next.HotkeyProfiles = slices.Delete(next.HotkeyProfiles, i, i+1)
		if r.ID == next.ActiveHotkeyProfile {
			activate(next.HotkeyProfiles[0])
		}
	default:
		return Settings{}, fmt.Errorf("%w: unknown profile action %q", ErrInvalid, r.Action)
	}
	next.Normalize()
	if err := check(next); err != nil {
		return Settings{}, err
	}
	if err := config.Save(c.path, next); err != nil {
		return Settings{}, fmt.Errorf("save settings: %w", err)
	}
	changed := !slices.Equal(c.cfg.Hotkeys, next.Hotkeys)
	c.cfg = next
	if changed && c.applyHotkeys != nil {
		c.hotkeyProblems = c.applyHotkeys(slices.Clone(next.Hotkeys))
	}
	return settingsOf(next), nil
}

// Chat is the unified chat feed. It is off until the user turns it on.
func (c *Controller) Chat() *chat.Hub { return c.chat }

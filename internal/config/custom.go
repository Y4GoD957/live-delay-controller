package config

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
)

// Preset is a named delay. ID stays the same when the preset is renamed, moved
// or given another duration, so shortcuts and integrations keep pointing at it.
type Preset struct {
	ID      string `json:"id"`
	Name    string `json:"name"` // empty shows the duration
	Seconds int    `json:"seconds"`
}

// HotkeyProfile is a named set of shortcuts. One is active at a time.
type HotkeyProfile struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Hotkeys []Hotkey `json:"hotkeys"`
	// Named says the user chose the name. Until then the built-in profile is
	// shown in the interface's language.
	Named bool `json:"named,omitempty"`
}

// Theme is a user's set of colors over one of the built-in appearances. Only
// known tokens with plain hexadecimal colors are accepted, so a theme file can
// never carry style rules, scripts or addresses.
type Theme struct {
	ID     string            `json:"id"`
	Name   string            `json:"name"`
	Base   string            `json:"base"` // "dark" or "light"
	Colors map[string]string `json:"colors"`
}

// ThemeTokens are the colors a theme may set.
var ThemeTokens = []string{
	"bg", "sidebar", "surface", "elevated", "border", "text", "muted", "accent",
	"accent-text", "on-accent", "nav-selected", "graph", "chat-bg", "chat-text",
	"success", "warning", "error", "shield",
}

// ChatPlatforms are the sources the unified chat tells apart.
var ChatPlatforms = []string{"youtube", "twitch", "kick", "facebook", "other"}

// Chat configures the optional unified chat. Off, nothing of it runs.
type Chat struct {
	Enabled  bool              `json:"enabled"`
	FontSize int               `json:"fontSize"` // pixels
	History  int               `json:"history"`  // messages kept in memory
	Compact  bool              `json:"compact"`
	Colors   map[string]string `json:"colors"` // per platform
}

// Limits of the user's collections.
const (
	MaxPresets  = 12
	MaxProfiles = 10
	MaxThemes   = 20
)

var (
	hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	itemID   = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,32}$`)
)

// DefaultChat is the chat module as installed: off.
func DefaultChat() Chat {
	return Chat{FontSize: 14, History: 200, Colors: map[string]string{
		"youtube": "#ff4e45", "twitch": "#a970ff", "kick": "#53fc18", "facebook": "#4599ff", "other": "#9ca3af",
	}}
}

// Normalize completes settings written by earlier versions and keeps the older
// fields, which other parts and versions read, in step with the newer ones.
func (c *Config) Normalize() {
	if len(c.PresetList) == 0 {
		c.PresetList = PresetsFrom(c.Presets, nil)
	}
	c.Presets = delaysOf(c.PresetList)
	if len(c.HotkeyProfiles) == 0 {
		c.HotkeyProfiles = []HotkeyProfile{{ID: "default", Name: "Default", Hotkeys: slices.Clone(c.Hotkeys)}}
		c.ActiveHotkeyProfile = "default"
	}
	i := c.Profile(c.ActiveHotkeyProfile)
	if i < 0 {
		i = 0
		c.ActiveHotkeyProfile = c.HotkeyProfiles[0].ID
	}
	c.HotkeyProfiles = slices.Clone(c.HotkeyProfiles)
	c.HotkeyProfiles[i].Hotkeys = slices.Clone(c.Hotkeys)
}

// Profile is the index of the shortcut profile with the id, or -1.
func (c Config) Profile(id string) int {
	return slices.IndexFunc(c.HotkeyProfiles, func(p HotkeyProfile) bool { return p.ID == id })
}

// PresetsFrom turns plain delays into presets, keeping the identity of those in
// previous that have the same duration.
func PresetsFrom(seconds []int, previous []Preset) []Preset {
	out := make([]Preset, 0, len(seconds))
	used := map[string]bool{}
	for _, s := range seconds {
		p := Preset{ID: "p" + strconv.Itoa(s), Seconds: s}
		if i := slices.IndexFunc(previous, func(x Preset) bool { return x.Seconds == s && !used[x.ID] }); i >= 0 {
			p = previous[i]
		}
		used[p.ID] = true
		out = append(out, p)
	}
	return out
}

// delaysOf lists the distinct durations in increasing order, which is what
// stepping up and down uses.
func delaysOf(list []Preset) []int {
	out := make([]int, 0, len(list))
	for _, p := range list {
		out = append(out, p.Seconds)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func (c Config) validateCustom() []error {
	var errs []error
	bad := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }

	seen := map[string]bool{}
	unique := func(kind, id, name string) {
		if !itemID.MatchString(id) || seen[kind+id] {
			bad("%s %q: invalid or repeated id", kind, id)
		}
		if len([]rune(name)) > 40 {
			bad("%s %q: name is longer than 40 characters", kind, id)
		}
		seen[kind+id] = true
	}

	if len(c.PresetList) > MaxPresets {
		bad("at most %d presets", MaxPresets)
	}
	for _, p := range c.PresetList {
		unique("preset", p.ID, p.Name)
		if p.Seconds < 1 || p.Seconds > 3600 {
			bad("preset %q: seconds must be between 1 and 3600", p.ID)
		}
	}
	if c.AdjustStepSeconds < 0 || c.AdjustStepSeconds > 3600 {
		bad("adjustStepSeconds must be between 0 and 3600")
	}
	if len(c.HotkeyProfiles) > MaxProfiles {
		bad("at most %d shortcut profiles", MaxProfiles)
	}
	for _, p := range c.HotkeyProfiles {
		unique("profile", p.ID, p.Name)
		if p.Name == "" {
			bad("profile %q: a name is required", p.ID)
		}
		errs = append(errs, validateHotkeys(p.Hotkeys, c.MaxDelaySeconds)...)
	}
	if len(c.Themes) > MaxThemes {
		bad("at most %d themes", MaxThemes)
	}
	for _, t := range c.Themes {
		unique("theme", t.ID, t.Name)
		if t.Name == "" || (t.Base != "dark" && t.Base != "light") {
			bad("theme %q: a name and a dark or light base are required", t.ID)
		}
		for token, color := range t.Colors {
			if !slices.Contains(ThemeTokens, token) || !hexColor.MatchString(color) {
				bad("theme %q: unknown color %q or not in #rrggbb form", t.ID, token)
			}
		}
	}
	if c.ActiveTheme != "" && !seen["theme"+c.ActiveTheme] {
		bad("activeTheme %q does not exist", c.ActiveTheme)
	}
	if c.Chat.FontSize < 10 || c.Chat.FontSize > 32 || c.Chat.History < 20 || c.Chat.History > 2000 {
		bad("chat: font size must be 10 to 32 and history 20 to 2000 messages")
	}
	for platform, color := range c.Chat.Colors {
		if !slices.Contains(ChatPlatforms, platform) || !hexColor.MatchString(color) {
			bad("chat: unknown platform %q or color not in #rrggbb form", platform)
		}
	}
	return errs
}

func validateHotkeys(keys []Hotkey, maxDelay int) []error {
	var errs []error
	for _, h := range keys {
		switch {
		case !slices.Contains(HotkeyActions, h.Action):
			errs = append(errs, fmt.Errorf("hotkey %s: unknown action %q", h.Keys, h.Action))
		case h.Seconds < 0 || h.Seconds > maxDelay:
			errs = append(errs, fmt.Errorf("hotkey %s: delay exceeds maxDelaySeconds", h.Keys))
		case h.Scope != "" && h.Scope != ScopeGlobal && h.Scope != ScopeApp:
			errs = append(errs, errors.New(`hotkey scope must be "global" or "app"`))
		case h.Preset != "" && !itemID.MatchString(h.Preset):
			errs = append(errs, fmt.Errorf("hotkey %s: invalid preset", h.Keys))
		}
	}
	return errs
}

// Package config loads and saves user settings. It never holds stream keys.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"slices"

	"github.com/Y4GoD957/live-delay-controller/internal/slate"
)

// Platform is a destination as persisted; its stream key lives in the
// credential store under the same id.
type Platform struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	URL     string `json:"url"`
	Enabled bool   `json:"enabled"`
	// Vertical sends this destination the second video instead of the main one.
	Vertical bool `json:"vertical,omitempty"`
}

// Vertical is the optional second video input, for a vertical canvas.
type Vertical struct {
	Enabled bool   `json:"enabled"`
	Address string `json:"address"` // loopback only, with the same app name
}

// DefaultVertical is off, on the port after the main ingest.
func DefaultVertical() Vertical { return Vertical{Address: "127.0.0.1:1936"} }

// Hotkey binds a global key combination to an action.
type Hotkey struct {
	Keys    string `json:"keys"`   // for example "F6" or "Ctrl+Alt+D"
	Action  string `json:"action"` // one of HotkeyActions
	Seconds int    `json:"seconds,omitempty"`
	// Disabled keeps the binding in the file without registering it.
	Disabled bool `json:"disabled,omitempty"`
	// Confirmed is the user's choice, made in the settings screen, to let this
	// shortcut remove protection. It is never taken from an imported backup.
	Confirmed bool `json:"confirmed,omitempty"`
	// Scope is "global" (the default) or "app": only while the window has focus.
	Scope string `json:"scope,omitempty"`
	// Preset is the preset the "preset" action applies.
	Preset string `json:"preset,omitempty"`
}

// Shortcut scopes.
const (
	ScopeGlobal = "global"
	ScopeApp    = "app"
)

// HotkeyActions are the actions a shortcut can run.
//
// "protect" toggles protection. "protectOn" only arms it. "protectOff" only leaves
// it: it removes the guarantee, so it is never in the default set and the
// interface warns about it.
var HotkeyActions = []string{"enable", "disable", "toggle", "protect", "protectOn", "protectOff", "increase", "decrease",
	"openWindow", "openSettings", "openDiagnostics", "toggleCompact", "toggleOnTop", "hideWindow", "toggleWindow",
	"preset", "openOverview", "openAlerts", "openIntegrations", "openChat", "openTransition", "openPlatforms"}

// Interface holds desktop application preferences.
type Interface struct {
	Language string `json:"language"` // "pt-BR" or "en"
	Theme    string `json:"theme"`    // "dark", "light" or "system"
	// SetupDone stops the first run assistant from opening by itself.
	SetupDone      bool `json:"setupDone"`
	MinimizeToTray bool `json:"minimizeToTray"`
	// CloseToTray keeps the engine running when the window closes. Off, closing
	// the window quits, after confirming if a broadcast would be cut.
	CloseToTray    bool `json:"closeToTray"`
	StartMinimized bool `json:"startMinimized"`
	Notifications  bool `json:"notifications"` // master switch
	// problems are always reported while notifications are on
	NotifyDelay       bool `json:"notifyDelay"`
	NotifyConnections bool `json:"notifyConnections"`
	HotkeySounds      bool `json:"hotkeySounds"`
}

// Updates says which releases to hear about.
type Updates struct {
	// Channel is "stable", "beta" or "alpha"; experimental ones are opt-in.
	Channel string `json:"channel"`
	// Automatic checks once a day. Off, nothing is contacted unless asked.
	Automatic bool `json:"automatic"`
}

// Transition is the screen shown instead of gameplay while a delay accumulates.
type Transition struct {
	BackgroundColor string `json:"backgroundColor"` // "#rrggbb"
	Text            string `json:"text"`
	Countdown       bool   `json:"countdown"`
	LogoPath        string `json:"logoPath"` // optional PNG file
	TextColor       string `json:"textColor"`
	TextSize        int    `json:"textSize"`  // percent of the normal size
	TextAlign       string `json:"textAlign"` // "left", "center" or "right"
	ImagePath       string `json:"imagePath"` // optional PNG, JPEG or WebP background
	AudioPath       string `json:"audioPath"` // optional AAC loop; empty is silent
	// Startup also shows the screen when a delay is set before the stream begins.
	Startup bool `json:"startup"`
}

// Style loads the screen appearance, reading the files it names.
func (t Transition) Style() (slate.Style, error) {
	background, err := slate.ParseColor(t.BackgroundColor)
	if err != nil {
		return slate.Style{}, err
	}
	ink, err := slate.ParseColor(t.TextColor)
	if err != nil {
		return slate.Style{}, err
	}
	style := slate.Style{
		Background: background, Text: t.Text, Countdown: t.Countdown,
		TextColor: ink, TextScale: float64(t.TextSize) / 100, Align: t.TextAlign,
	}
	if t.ImagePath != "" {
		if style.Image, err = slate.LoadImage(t.ImagePath); err != nil {
			return slate.Style{}, err
		}
		if err := slate.CheckImage(style); err != nil {
			return slate.Style{}, err
		}
	}
	if t.AudioPath != "" {
		if style.Audio, err = slate.LoadAudio(t.AudioPath); err != nil {
			return slate.Style{}, err
		}
	}
	if t.LogoPath != "" {
		if style.Logo, err = slate.LoadLogo(t.LogoPath); err != nil {
			return slate.Style{}, err
		}
	}
	return style, nil
}

// SceneRule changes the delay when OBS switches to a scene.
type SceneRule struct {
	Scene   string `json:"scene"`
	Action  string `json:"action"`            // "live", "delay" or "protect"
	Seconds int    `json:"seconds,omitempty"` // 0 uses the configured default
}

// OBS configures the obs-websocket connection. The password is kept in the
// credential store, never here.
type OBS struct {
	Enabled bool   `json:"enabled"`
	Address string `json:"address"` // loopback only
	// SceneAutomation must be turned on for the rules to act.
	SceneAutomation bool        `json:"sceneAutomation"`
	SceneRules      []SceneRule `json:"sceneRules"`
}

// Streamerbot configures the connection to Streamer.bot. The password is kept in
// the credential store, never here. Scopes are what its actions may do.
type Streamerbot struct {
	Enabled bool     `json:"enabled"`
	Address string   `json:"address"` // loopback only
	Scopes  []string `json:"scopes"`
}

// DefaultStreamerbot is off, at the address Streamer.bot uses by default, and
// allowed to follow the state only.
func DefaultStreamerbot() Streamerbot {
	return Streamerbot{Address: "127.0.0.1:8080", Scopes: []string{"read"}}
}

// Config is the persisted settings file.
type Config struct {
	SchemaVersion          int         `json:"schemaVersion"`
	IngestAddress          string      `json:"ingestAddress"`
	IngestApp              string      `json:"ingestApp"`
	APIAddress             string      `json:"apiAddress"`
	DefaultDelaySeconds    int         `json:"defaultDelaySeconds"`
	ProtectionDelaySeconds int         `json:"protectionDelaySeconds"`
	MaxDelaySeconds        int         `json:"maxDelaySeconds"`
	MaxBufferMB            int         `json:"maxBufferMB"`
	RetryInitialSeconds    int         `json:"retryInitialSeconds"`
	RetryMaxSeconds        int         `json:"retryMaxSeconds"`
	RetryMaxAttempts       int         `json:"retryMaxAttempts"` // 0 retries forever
	AutoStartOutputs       bool        `json:"autoStartOutputs"`
	LogLevel               string      `json:"logLevel"`
	Transition             Transition  `json:"transition"`
	Interface              Interface   `json:"interface"`
	Updates                Updates     `json:"updates"`
	OBS                    OBS         `json:"obs"`
	Streamerbot            Streamerbot `json:"streamerbot"`
	Vertical               Vertical    `json:"vertical"`
	Presets                []int       `json:"presets"` // delays in seconds offered as buttons
	Hotkeys                []Hotkey    `json:"hotkeys"`
	Platforms              []Platform  `json:"platforms"`

	PresetList []Preset `json:"presetList,omitempty"`
	// AdjustStepSeconds is what increase and decrease add; 0 steps through presets.
	AdjustStepSeconds   int             `json:"adjustStepSeconds"`
	HotkeyProfiles      []HotkeyProfile `json:"hotkeyProfiles,omitempty"`
	ActiveHotkeyProfile string          `json:"activeHotkeyProfile,omitempty"`
	Themes              []Theme         `json:"themes,omitempty"`
	ActiveTheme         string          `json:"activeTheme"` // empty uses interface.theme
	Chat                Chat            `json:"chat"`
}

// Default returns the initial settings.
func Default() Config {
	style := slate.DefaultStyle()
	return Config{
		IngestAddress:          "127.0.0.1:1935",
		IngestApp:              "live",
		APIAddress:             "127.0.0.1:8750",
		DefaultDelaySeconds:    30,
		ProtectionDelaySeconds: 120,
		MaxDelaySeconds:        300,
		MaxBufferMB:            1024,
		RetryInitialSeconds:    1,
		RetryMaxSeconds:        30,
		AutoStartOutputs:       true,
		LogLevel:               "info",
		Updates:                Updates{Channel: "stable"},
		Interface:              Interface{Language: "pt-BR", Theme: "dark", CloseToTray: true, Notifications: true, NotifyDelay: true, NotifyConnections: true},
		Presets:                []int{5, 10, 15, 30, 60, 120, 180, 300},
		Streamerbot:            DefaultStreamerbot(),
		Vertical:               DefaultVertical(),
		OBS:                    OBS{Address: "127.0.0.1:4455", SceneRules: []SceneRule{}},
		Transition: Transition{
			BackgroundColor: fmt.Sprintf("#%02x%02x%02x", style.Background.R, style.Background.G, style.Background.B),
			Text:            style.Text,
			Countdown:       style.Countdown,
			TextColor:       "#ffffff",
			TextSize:        100,
			TextAlign:       "center",
			Startup:         true,
		},
		Hotkeys: []Hotkey{
			// with modifiers so games still receive the plain function keys
			{Keys: "Ctrl+Alt+F6", Action: "enable", Seconds: 30},
			{Keys: "Ctrl+Alt+F7", Action: "enable", Seconds: 60},
			{Keys: "Ctrl+Alt+F8", Action: "enable", Seconds: 120},
			{Keys: "Ctrl+Alt+F9", Action: "disable"},
			{Keys: "Ctrl+Alt+F10", Action: "toggle"},
			{Keys: "Ctrl+Alt+F11", Action: "protect"},
		},
		Platforms: []Platform{},
		Chat:      DefaultChat(),
	}
}

// Validate rejects settings that are unusable or would expose the application
// to the network.
func (c Config) Validate() error {
	var errs []error
	for name, addr := range map[string]string{
		"ingestAddress": c.IngestAddress, "apiAddress": c.APIAddress, "obs.address": c.OBS.Address,
	} {
		if err := requireLoopback(addr); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", name, err))
		}
	}
	if b := c.Streamerbot; b.Enabled || b.Address != "" {
		if err := requireLoopback(b.Address); err != nil {
			errs = append(errs, fmt.Errorf("streamerbot.address: %w", err))
		}
		for _, scope := range b.Scopes {
			if !slices.Contains([]string{"read", "delay", "protect", "window", "sensitive"}, scope) {
				errs = append(errs, fmt.Errorf("streamerbot: unknown permission %q", scope))
			}
		}
	}
	if v := c.Vertical; v.Enabled {
		if err := requireLoopback(v.Address); err != nil {
			errs = append(errs, fmt.Errorf("vertical.address: %w", err))
		}
		_, port, _ := net.SplitHostPort(v.Address)
		for _, taken := range []string{c.IngestAddress, c.APIAddress} {
			if _, other, _ := net.SplitHostPort(taken); port == other {
				errs = append(errs, errors.New("vertical.address needs a port of its own"))
			}
		}
	}
	if c.IngestApp == "" {
		errs = append(errs, errors.New("ingestApp is required"))
	}
	if c.MaxDelaySeconds < 1 || c.MaxDelaySeconds > 3600 {
		errs = append(errs, errors.New("maxDelaySeconds must be between 1 and 3600"))
	}
	if c.DefaultDelaySeconds < 1 || c.DefaultDelaySeconds > c.MaxDelaySeconds {
		errs = append(errs, errors.New("defaultDelaySeconds must be between 1 and maxDelaySeconds"))
	}
	if c.ProtectionDelaySeconds < 1 || c.ProtectionDelaySeconds > c.MaxDelaySeconds {
		errs = append(errs, errors.New("protectionDelaySeconds must be between 1 and maxDelaySeconds"))
	}
	if err := c.Transition.validate(); err != nil {
		errs = append(errs, fmt.Errorf("transition: %w", err))
	}
	if c.MaxBufferMB < 32 || c.MaxBufferMB > 8192 {
		errs = append(errs, errors.New("maxBufferMB must be between 32 and 8192"))
	}
	if c.RetryInitialSeconds < 1 || c.RetryMaxSeconds < c.RetryInitialSeconds || c.RetryMaxAttempts < 0 {
		errs = append(errs, errors.New("invalid retry policy"))
	}
	errs = append(errs, validateHotkeys(c.Hotkeys, c.MaxDelaySeconds)...)
	errs = append(errs, c.validateCustom()...)
	scenes := map[string]bool{}
	for _, r := range c.OBS.SceneRules {
		switch {
		case r.Scene == "" || scenes[r.Scene]:
			errs = append(errs, errors.New("each scene rule needs a different scene name"))
		case r.Action != "live" && r.Action != "delay" && r.Action != "protect":
			errs = append(errs, fmt.Errorf("scene %q: unknown action %q", r.Scene, r.Action))
		case r.Seconds < 0 || r.Seconds > c.MaxDelaySeconds:
			errs = append(errs, fmt.Errorf("scene %q: delay exceeds maxDelaySeconds", r.Scene))
		}
		scenes[r.Scene] = true
	}
	if !slices.Contains([]string{"stable", "beta", "alpha"}, c.Updates.Channel) {
		errs = append(errs, errors.New(`updates.channel must be "stable", "beta" or "alpha"`))
	}
	if !slices.Contains([]string{"dark", "light", "system"}, c.Interface.Theme) {
		errs = append(errs, errors.New(`interface.theme must be "dark", "light" or "system"`))
	}
	if c.Interface.Language != "pt-BR" && c.Interface.Language != "en" {
		errs = append(errs, errors.New(`interface.language must be "pt-BR" or "en"`))
	}
	if len(c.Presets) == 0 || len(c.Presets) > MaxPresets || slices.Min(c.Presets) < 1 || !slices.IsSorted(c.Presets) {
		errs = append(errs, errors.New("presets must be 1 to 12 positive delays in increasing order"))
	}
	return errors.Join(errs...)
}

func (t Transition) validate() error {
	if _, err := slate.ParseColor(t.BackgroundColor); err != nil {
		return err
	}
	if len([]rune(t.Text)) > 300 {
		return errors.New("text is longer than 300 characters")
	}
	if _, err := slate.ParseColor(t.TextColor); err != nil {
		return fmt.Errorf("text color: %w", err)
	}
	if t.TextSize < 50 || t.TextSize > 200 {
		return errors.New("text size must be between 50 and 200 percent")
	}
	if t.TextAlign != "left" && t.TextAlign != "center" && t.TextAlign != "right" {
		return errors.New(`text alignment must be "left", "center" or "right"`)
	}
	return nil
}

func requireLoopback(addr string) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	if ip := net.ParseIP(host); host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return fmt.Errorf("%q is not a loopback address", host)
	}
	return nil
}

// DefaultDir is the per-user settings directory.
func DefaultDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "LiveDelayController"), nil
}

// withoutBOM drops the byte order mark some Windows editors and PowerShell put
// at the start of UTF-8 files.
func withoutBOM(data []byte) []byte { return bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")) }

// Load reads the file at path, creating it with defaults if missing.
func Load(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		c := Default()
		c.Normalize()
		return c, Save(path, c)
	}
	if err != nil {
		return Config{}, err
	}

	c := Default()
	// decoding into the default shortcuts would leave their fields behind in the
	// file's ones
	defaults := c.Hotkeys
	c.Hotkeys = nil
	if err := json.Unmarshal(withoutBOM(data), &c); err != nil {
		return Config{}, &DamagedError{fmt.Errorf("parse %s: %w", path, err)}
	}
	if c.Hotkeys == nil {
		c.Hotkeys = defaults
	}
	// files written before these settings existed keep working
	c.ProtectionDelaySeconds = min(c.ProtectionDelaySeconds, max(c.MaxDelaySeconds, 1))
	c.Normalize()
	if err := c.Validate(); err != nil {
		return Config{}, &DamagedError{fmt.Errorf("invalid settings in %s: %w", path, err)}
	}
	return c, nil
}

// Save writes the file atomically.
func Save(path string, c Config) error {
	c.SchemaVersion = max(c.SchemaVersion, SchemaVersion)
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if err := keepBackup(path); err != nil {
		return fmt.Errorf("back up settings: %w", err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

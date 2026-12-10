// Package config loads and saves user settings. It never holds stream keys.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"

	"github.com/Y4GoD957/live-delay-controller/internal/slate"
)

// Platform is a destination as persisted; its stream key lives in the
// credential store under the same id.
type Platform struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	URL     string `json:"url"`
	Enabled bool   `json:"enabled"`
}

// Hotkey binds a global key combination to an action.
type Hotkey struct {
	Keys    string `json:"keys"`   // for example "F6" or "Ctrl+Alt+D"
	Action  string `json:"action"` // "enable", "disable" or "toggle"
	Seconds int    `json:"seconds,omitempty"`
}

// Transition is the screen shown instead of gameplay while a delay accumulates.
type Transition struct {
	BackgroundColor string `json:"backgroundColor"` // "#rrggbb"
	Text            string `json:"text"`
	Countdown       bool   `json:"countdown"`
	LogoPath        string `json:"logoPath"` // optional PNG file
	// Startup also shows the screen when a delay is set before the stream begins.
	Startup bool `json:"startup"`
}

// Style loads the screen appearance, reading the logo if one is set.
func (t Transition) Style() (slate.Style, error) {
	background, err := slate.ParseColor(t.BackgroundColor)
	if err != nil {
		return slate.Style{}, err
	}
	style := slate.Style{Background: background, Text: t.Text, Countdown: t.Countdown}
	if t.LogoPath != "" {
		if style.Logo, err = slate.LoadLogo(t.LogoPath); err != nil {
			return slate.Style{}, err
		}
	}
	return style, nil
}

// Config is the persisted settings file.
type Config struct {
	IngestAddress          string     `json:"ingestAddress"`
	IngestApp              string     `json:"ingestApp"`
	APIAddress             string     `json:"apiAddress"`
	DefaultDelaySeconds    int        `json:"defaultDelaySeconds"`
	ProtectionDelaySeconds int        `json:"protectionDelaySeconds"`
	MaxDelaySeconds        int        `json:"maxDelaySeconds"`
	MaxBufferMB            int        `json:"maxBufferMB"`
	RetryInitialSeconds    int        `json:"retryInitialSeconds"`
	RetryMaxSeconds        int        `json:"retryMaxSeconds"`
	RetryMaxAttempts       int        `json:"retryMaxAttempts"` // 0 retries forever
	AutoStartOutputs       bool       `json:"autoStartOutputs"`
	LogLevel               string     `json:"logLevel"`
	Transition             Transition `json:"transition"`
	Hotkeys                []Hotkey   `json:"hotkeys"`
	Platforms              []Platform `json:"platforms"`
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
		Transition: Transition{
			BackgroundColor: fmt.Sprintf("#%02x%02x%02x", style.Background.R, style.Background.G, style.Background.B),
			Text:            style.Text,
			Countdown:       style.Countdown,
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
	}
}

// Validate rejects settings that are unusable or would expose the application
// to the network.
func (c Config) Validate() error {
	var errs []error
	for name, addr := range map[string]string{"ingestAddress": c.IngestAddress, "apiAddress": c.APIAddress} {
		if err := requireLoopback(addr); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", name, err))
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
	for _, h := range c.Hotkeys {
		switch {
		case h.Action != "enable" && h.Action != "disable" && h.Action != "toggle" && h.Action != "protect":
			errs = append(errs, fmt.Errorf("hotkey %s: unknown action %q", h.Keys, h.Action))
		case h.Seconds < 0 || h.Seconds > c.MaxDelaySeconds:
			errs = append(errs, fmt.Errorf("hotkey %s: delay exceeds maxDelaySeconds", h.Keys))
		}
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

// Load reads the file at path, creating it with defaults if missing.
func Load(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		c := Default()
		return c, Save(path, c)
	}
	if err != nil {
		return Config{}, err
	}

	c := Default()
	if err := json.Unmarshal(data, &c); err != nil {
		return Config{}, fmt.Errorf("parse %s: %w", path, err)
	}
	// files written before these settings existed keep working
	c.ProtectionDelaySeconds = min(c.ProtectionDelaySeconds, max(c.MaxDelaySeconds, 1))
	if err := c.Validate(); err != nil {
		return Config{}, fmt.Errorf("invalid settings in %s: %w", path, err)
	}
	return c, nil
}

// Save writes the file atomically.
func Save(path string, c Config) error {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

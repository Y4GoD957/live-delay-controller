package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadCreatesDefaultsAndRoundTrips(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "config.json")

	c, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	c.Platforms = append(c.Platforms, Platform{ID: "1", Name: "Twitch", URL: "rtmp://example.com/app", Enabled: true})
	if err := Save(path, c); err != nil {
		t.Fatal(err)
	}

	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Platforms) != 1 || got.Platforms[0] != c.Platforms[0] || got.MaxDelaySeconds != 300 {
		t.Errorf("loaded %+v", got)
	}
}

func TestExampleFileIsValid(t *testing.T) {
	data, err := os.ReadFile("../../config/config.example.json")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err != nil {
		t.Fatal(err)
	}
}

func TestValidate(t *testing.T) {
	if err := Default().Validate(); err != nil {
		t.Fatalf("defaults invalid: %v", err)
	}

	for name, mutate := range map[string]func(*Config){
		"ingest on all interfaces": func(c *Config) { c.IngestAddress = "0.0.0.0:1935" },
		"api on empty host":        func(c *Config) { c.APIAddress = ":8750" },
		"api on lan":               func(c *Config) { c.APIAddress = "192.168.0.10:8750" },
		"default above max":        func(c *Config) { c.DefaultDelaySeconds = 301 },
		"buffer too small":         func(c *Config) { c.MaxBufferMB = 1 },
		"bad hotkey action":        func(c *Config) { c.Hotkeys[0].Action = "stop" },
		"hotkey above max":         func(c *Config) { c.Hotkeys[0].Seconds = 999 },
	} {
		c := Default()
		mutate(&c)
		if c.Validate() == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestOlderTransitionSettingsKeepWorking(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	old := `{"transition":{"backgroundColor":"#000000","text":"BRB","countdown":false,"logoPath":"","startup":true}}`
	if err := os.WriteFile(path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if tr := c.Transition; tr.Text != "BRB" || tr.TextSize != 100 || tr.TextAlign != "center" || tr.TextColor != "#ffffff" {
		t.Errorf("%+v", tr)
	}
	for _, bad := range []func(*Transition){
		func(t *Transition) { t.TextSize = 10 },
		func(t *Transition) { t.TextAlign = "justify" },
		func(t *Transition) { t.TextColor = "red" },
	} {
		next := c
		bad(&next.Transition)
		if next.Validate() == nil {
			t.Errorf("accepted %+v", next.Transition)
		}
	}
}

// A file written by 0.1.0-alpha.1 has none of the newer interface settings.
func TestAlpha1InterfaceSettingsKeepWorking(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	old := `{"interface":{"language":"en","startMinimized":true,"notifications":false}}`
	if err := os.WriteFile(path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	i := c.Interface
	if i.Language != "en" || !i.StartMinimized || i.Notifications {
		t.Errorf("preferences lost: %+v", i)
	}
	if i.Theme != "dark" || !i.CloseToTray || i.MinimizeToTray || i.SetupDone {
		t.Errorf("new settings did not take their defaults: %+v", i)
	}
}

func TestProtectionHotkeyActions(t *testing.T) {
	c := Default()
	for _, action := range []string{"protectOn", "protectOff", "openWindow", "openSettings", "openDiagnostics"} {
		c.Hotkeys = []Hotkey{{Keys: "Ctrl+Alt+F9", Action: action, Seconds: 30}}
		if err := c.Validate(); err != nil {
			t.Errorf("%s: %v", action, err)
		}
	}
	// leaving protection removes the guarantee, so it must be a deliberate choice
	for _, h := range Default().Hotkeys {
		if h.Action == "protectOff" {
			t.Errorf("protectOff is bound by default to %s", h.Keys)
		}
	}
}

func TestDefaultPresetsFitTheDefaultMaximum(t *testing.T) {
	c := Default()
	c.Normalize()
	for _, p := range c.PresetList {
		if p.Seconds > c.MaxDelaySeconds {
			t.Errorf("preset %s is %d s, above the maximum of %d s", p.ID, p.Seconds, c.MaxDelaySeconds)
		}
	}
}

// Windows editors and PowerShell 5 start UTF-8 files with a byte order mark.
func TestByteOrderMarkIsAccepted(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte("\xef\xbb\xbf{\"defaultDelaySeconds\": 45}"), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := Load(path)
	if err != nil || c.DefaultDelaySeconds != 45 {
		t.Fatalf("%d, %v", c.DefaultDelaySeconds, err)
	}
}

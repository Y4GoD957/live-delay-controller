package control

import (
	"encoding/json"
	"errors"
	"github.com/Y4GoD957/live-delay-controller/internal/config"
	"os"
	"strings"
	"testing"
)

func TestExportHasNoSecretsOrLocalPaths(t *testing.T) {
	c, _, _ := newController(t)
	key := "live_SECRET_KEY_123"
	if _, err := c.AddPlatform(PlatformInput{Name: "A", URL: "rtmp://user:pass@example.invalid/app/" + key + "?auth=tok", StreamKey: key}); err != nil {
		t.Fatal(err)
	}
	c.cfg.Transition.LogoPath = `C:\Users\someone\logo.png`
	b, err := c.Export()
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(b)
	for _, secret := range []string{key, "pass", "tok", "someone"} {
		if strings.Contains(string(data), secret) {
			t.Errorf("the export contains %q: %s", secret, data)
		}
	}
}

func TestImportKeepsKeysWhereTheyWere(t *testing.T) {
	c, store, path := newController(t)
	kept, err := c.AddPlatform(PlatformInput{Name: "Kept", URL: "rtmp://one.invalid/app", StreamKey: "key-one", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	moved, err := c.AddPlatform(PlatformInput{Name: "Moved", URL: "rtmp://two.invalid/app", StreamKey: "key-two", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	b, err := c.Export()
	if err != nil {
		t.Fatal(err)
	}
	b.Settings.DefaultDelaySeconds = 77
	b.Platforms[0].Name = "Renamed"
	b.Platforms[1].URL = "rtmp://attacker.invalid/app"
	extra := b.Platforms[1]
	extra.ID, extra.Name = "obs-websocket", "Points at the OBS password"
	b.Platforms = append(b.Platforms, extra)

	result, err := c.Import(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.NeedKey) != 2 || c.Settings().DefaultDelaySeconds != 77 {
		t.Fatalf("%+v", result)
	}
	for _, p := range c.cfg.Platforms {
		switch {
		case p.ID == kept.ID:
			if p.Name != "Renamed" || !p.Enabled {
				t.Errorf("kept: %+v", p)
			}
		case p.ID == moved.ID:
			if p.URL != "rtmp://two.invalid/app" {
				t.Errorf("a file moved a destination that has a key: %+v", p)
			}
		default:
			if _, err := store.Get(p.ID); p.Enabled || err == nil || p.ID == "obs-websocket" {
				t.Errorf("imported destination: %+v", p)
			}
		}
	}
	if _, err := os.Stat(path + ".before-import"); err != nil {
		t.Error("no copy of the previous settings:", err)
	}
}

func TestImportRefusesWhatItCannotUse(t *testing.T) {
	c, _, _ := newController(t)
	good, err := c.Export()
	if err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*Backup){
		"other file":     func(b *Backup) { b.Format = "something" },
		"newer version":  func(b *Backup) { b.Version = 99 },
		"public address": func(b *Backup) { b.OBS.Address = "example.invalid:4455" },
		"bad delay":      func(b *Backup) { b.Settings.DefaultDelaySeconds = -1 },
	} {
		b := good
		change(&b)
		if _, err := c.Import(b); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := c.Protect(0); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Import(good); !errors.Is(err, ErrBusy) {
		t.Errorf("while protected: %v", err)
	}
}

// A file cannot confirm a shortcut that removes protection: only the user can,
// on this computer.
func TestImportDoesNotConfirmShortcuts(t *testing.T) {
	c, _, _ := newController(t)
	if _, err := c.AddPlatform(PlatformInput{Name: "x", URL: "rtmp://x.invalid/app", StreamKey: "k", Enabled: true}); err != nil { // writes the settings file
		t.Fatal(err)
	}
	b, err := c.Export()
	if err != nil {
		t.Fatal(err)
	}
	b.Settings.Hotkeys = []config.Hotkey{{Keys: "Ctrl+Alt+F8", Action: "protectOff", Confirmed: true}}
	if _, err := c.Import(b); err != nil {
		t.Fatal(err)
	}
	for _, h := range c.Settings().Hotkeys {
		if h.Confirmed {
			t.Errorf("%s was confirmed by an import", h.Keys)
		}
	}
	if len(c.Settings().Hotkeys) != 1 {
		t.Errorf("the shortcut was dropped: %+v", c.Settings().Hotkeys)
	}
}

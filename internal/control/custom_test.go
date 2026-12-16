package control

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/Y4GoD957/live-delay-controller/internal/config"
)

func TestPresetsKeepTheirIdentity(t *testing.T) {
	c, _, _ := newController(t)
	s := c.Settings()
	s.PresetList = []config.Preset{{ID: "ranked", Name: "Ranked", Seconds: 90}, {ID: "short", Name: "Short", Seconds: 15}}
	if err := c.SetSettings(s); err != nil {
		t.Fatal(err)
	}
	if got := c.Settings().Presets; len(got) != 2 || got[0] != 15 || got[1] != 90 {
		t.Fatalf("stepping order: %v", got)
	}
	if err := c.Execute("delay.preset", Args{"preset": "ranked"}); err != nil {
		t.Fatal(err)
	}
	if got := c.Delay().RequestedSeconds; got != 90 {
		t.Fatalf("delay %v", got)
	}
	if err := c.Execute("delay.preset", Args{"preset": "short"}); err != nil {
		t.Fatal(err)
	}
	if err := c.Execute("delay.preset", Args{"preset": "gone"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("unknown preset: %v", err)
	}
	// a client that edits only the plain delays keeps the names that still match
	s = c.Settings()
	s.Presets = []int{15, 45}
	if err := c.SetSettings(s); err != nil {
		t.Fatal(err)
	}
	if got := c.Settings().PresetList; len(got) != 2 || got[0].ID != "short" || got[1].Seconds != 45 {
		t.Fatalf("legacy edit: %+v", got)
	}
}

func TestProtectionCannotBeSteppedOrPresetDown(t *testing.T) {
	c, _, _ := newController(t)
	if err := c.Protect(60 * time.Second); err != nil {
		t.Fatal(err)
	}
	for _, try := range []struct {
		id   string
		args Args
	}{{"delay.decrease", nil}, {"delay.decrease", Args{"seconds": float64(10)}}, {"delay.preset", Args{"preset": "p15"}}} {
		if err := c.ExecuteExternal(try.id, try.args); !errors.Is(err, ErrForbidden) {
			t.Errorf("%s %v under protection: %v", try.id, try.args, err)
		}
	}
	if err := c.ExecuteExternal("delay.increase", Args{"seconds": float64(5)}); err != nil {
		t.Fatal(err)
	}
	if d := c.Delay(); d.RequestedSeconds != 65 || d.Protection == "disabled" {
		t.Fatalf("after increase: %+v", d)
	}
}

func TestProfilesNeverCopyTheRightToRemoveProtection(t *testing.T) {
	c, _, _ := newController(t)
	s := c.Settings()
	s.Hotkeys = []config.Hotkey{{Keys: "Ctrl+Alt+F1", Action: "protectOff", Confirmed: true}}
	if err := c.SetSettings(s); err != nil {
		t.Fatal(err)
	}
	first := c.Settings().ActiveHotkeyProfile
	got, err := c.Profiles(ProfileRequest{Action: "duplicate", ID: first, Name: "Copy"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.HotkeyProfiles) != 2 || got.ActiveHotkeyProfile == first || got.Hotkeys[0].Confirmed {
		t.Fatalf("copy: %+v", got)
	}
	got, err = c.Profiles(ProfileRequest{Action: "activate", ID: first})
	if err != nil || !got.Hotkeys[0].Confirmed {
		t.Fatalf("original changed: %+v %v", got.Hotkeys, err)
	}
	if got, err = c.Profiles(ProfileRequest{Action: "delete", ID: first}); err != nil || len(got.HotkeyProfiles) != 1 {
		t.Fatalf("delete: %+v %v", got, err)
	}
	if _, err := c.Profiles(ProfileRequest{Action: "delete", ID: got.ActiveHotkeyProfile}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("last profile deleted: %v", err)
	}
}

func TestThemesAcceptOnlyColors(t *testing.T) {
	c, _, _ := newController(t)
	for _, colors := range []map[string]string{
		{"accent": "red"}, {"accent": "#12345"}, {"accent": "url(https://example.com/x)"}, {"font": "#123456"},
		{"accent": "#123456;} body{display:none"},
	} {
		s := c.Settings()
		s.Themes = []config.Theme{{ID: "mine", Name: "Mine", Base: "dark", Colors: colors}}
		s.ActiveTheme = "mine"
		if err := c.SetSettings(s); !errors.Is(err, ErrInvalid) {
			t.Errorf("accepted %v: %v", colors, err)
		}
	}
}

func TestDestinationCannotBeTheLocalIngest(t *testing.T) {
	for url, loops := range map[string]bool{
		"rtmp://127.0.0.1:1935/live": true,
		"rtmp://localhost/live":      true,
		"rtmp://[::1]:1935/live":     true,
		"rtmp://127.0.0.1:1936/live": false,
		"rtmp://example.com/live":    false,
		"rtmps://127.0.0.1/live":     false,
	} {
		if pointsAt(url, "127.0.0.1:1935") != loops {
			t.Errorf("%s: loop = %v, want %v", url, !loops, loops)
		}
	}
}

func TestShortcutsDoNothingWhileOneIsBeingRecorded(t *testing.T) {
	c, _, _ := newController(t)
	c.SetHotkeyCapture(true)
	for _, action := range []string{"toggle", "protectOff", "protectOn"} {
		if !c.CapturingHotkey(action) {
			t.Errorf("%s would run during a capture", action)
		}
	}
	c.SetHotkeyCapture(false)
	if c.CapturingHotkey("toggle") {
		t.Error("still ignored after the capture ended")
	}
}

// Every way of running a command, other than the user at the window, must be
// unable to weaken protection without the explicit permission.
func TestNoUnattendedPathWeakensProtection(t *testing.T) {
	c, _, _ := newController(t)
	if err := c.Protect(60 * time.Second); err != nil {
		t.Fatal(err)
	}
	all := []string{ScopeRead, ScopeDelay, ScopeProtect, ScopeWindow}
	for _, info := range c.Commands() {
		for _, args := range []Args{nil, {"seconds": float64(1)}, {"seconds": float64(0)}, {"preset": "p5"}} {
			_ = c.ExecuteExternal(info.ID, args)
			_ = c.ExecuteScoped(all, info.ID, args)
			_ = c.ExecuteAllowing(info.ID, args, false)
			if d := c.Delay(); d.Protection == "disabled" || d.RequestedSeconds < 60 {
				t.Fatalf("%s %v weakened protection: %+v", info.ID, args, d)
			}
		}
	}
	for _, action := range config.HotkeyActions {
		_ = c.RunShortcut(config.Hotkey{Action: action, Seconds: 1, Preset: "p5"})
		if d := c.Delay(); d.Protection == "disabled" || d.RequestedSeconds < 60 {
			t.Fatalf("unconfirmed shortcut %s weakened protection: %+v", action, d)
		}
	}
}

// Saving a setting that has nothing to do with the delay buttons must not merge,
// reorder or rename them, whichever way the client sends the settings.
func TestSavingSettingsLeavesThePresetsAlone(t *testing.T) {
	c, _, _ := newController(t)
	s := c.Settings()
	want := []config.Preset{{ID: "a", Seconds: 10}, {ID: "b", Name: "Short", Seconds: 5},
		{ID: "c", Name: "Short 2", Seconds: 5}, {ID: "d", Name: "Ranked", Seconds: 30}, {ID: "e", Seconds: 15}}
	s.PresetList, s.Presets = want, []int{5, 10, 15, 30}
	if err := c.SetSettings(s); err != nil {
		t.Fatal(err)
	}
	for name, edit := range map[string]func(*Settings){
		"the whole settings back": func(*Settings) {},
		"only the plain delays":   func(s *Settings) { s.PresetList = nil },
		"delays repeated":         func(s *Settings) { s.PresetList, s.Presets = nil, []int{30, 5, 5, 10, 15} },
		"neither list":            func(s *Settings) { s.PresetList, s.Presets = nil, nil },
		"an unrelated preference": func(s *Settings) { s.Interface.Language = "en" },
	} {
		next := c.Settings()
		edit(&next)
		if next.PresetList == nil && next.Presets == nil {
			next.PresetList = c.Settings().PresetList // as the request handler does
		}
		if err := c.SetSettings(next); err != nil {
			t.Fatal(name, err)
		}
		if got := c.Settings().PresetList; !slices.Equal(got, want) {
			t.Fatalf("%s: %+v", name, got)
		}
	}
	// and the file keeps them for the next start
	saved, err := config.Load(c.path)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(saved.PresetList, want) {
		t.Fatalf("after a restart: %+v", saved.PresetList)
	}
}

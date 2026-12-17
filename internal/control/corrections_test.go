package control

import (
	"errors"
	"testing"

	"github.com/Y4GoD957/live-delay-controller/internal/config"
)

func TestShortcutsAreCheckedHoweverWritten(t *testing.T) {
	got, err := checkShortcuts([]config.Hotkey{{Keys: "alt+CTRL+f7", Action: "toggle"}, {Keys: "shift+ctrl+pagedown", Action: "toggle"}, {Keys: ""}})
	if err != nil || got[0].Keys != "Ctrl+Alt+F7" || got[1].Keys != "Ctrl+Shift+PageDown" {
		t.Fatalf("%+v, %v", got, err)
	}
	for name, keys := range map[string][]config.Hotkey{
		"the same keys in another order": {{Keys: "Alt+Ctrl+F7"}, {Keys: "Ctrl+Alt+F7", Scope: config.ScopeApp}},
		"an unknown key":                 {{Keys: "Ctrl+Banana"}},
		"modifiers alone":                {{Keys: "Ctrl+Alt"}},
		"a letter alone":                 {{Keys: "D"}},
	} {
		if _, err := checkShortcuts(keys); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := checkShortcuts([]config.Hotkey{{Keys: "F6"}, {Keys: "f6", Disabled: true}}); err != nil {
		t.Errorf("a disabled duplicate: %v", err)
	}
}

func TestLoopbackSpellingsAreOneServer(t *testing.T) {
	want := streamAddress("rtmp://127.0.0.1:1935/live")
	for _, same := range []string{"rtmp://localhost/live/", "rtmp://LocalHost.:1935/live", "rtmp://[::1]/live"} {
		if got := streamAddress(same); got != want {
			t.Errorf("%s is %s, want %s", same, got, want)
		}
	}
	for _, other := range []string{"rtmp://127.0.0.2/live", "rtmp://localhost:1936/live", "rtmps://localhost/live", "rtmp://example.org/live"} {
		if streamAddress(other) == want {
			t.Errorf("%s was taken for the same server", other)
		}
	}
}

func TestNothingOnAirIsNotProtected(t *testing.T) {
	for _, c := range []struct {
		name       string
		status     DelayStatus
		publishing bool
		want       string
	}{
		{"drained after the source ended", DelayStatus{State: "idle", Protection: "arming", RequestedSeconds: 120}, false, ModeOffline},
		{"waiting for the first video", DelayStatus{State: "idle", Protection: "arming", RequestedSeconds: 120}, true, ModeArming},
		{"delayed rest still going out", DelayStatus{State: "delayed", Protection: "protected", RequestedSeconds: 120}, false, ModeProtected},
	} {
		if got := modeOf(c.status, c.publishing); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

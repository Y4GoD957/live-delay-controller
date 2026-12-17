package diagnostics

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func find(t *testing.T, checks []Check, id string) Check {
	t.Helper()
	for _, c := range checks {
		if c.ID == id {
			return c
		}
	}
	t.Fatalf("no check %q", id)
	return Check{}
}

func TestChecksPointAtWhatIsWrong(t *testing.T) {
	checks := Run(Facts{
		OBSWebSocketEnabled: true, OBSError: "authentication failed",
		OBSConnected: false, OBSStreamDelay: true,
		Publishing: true, KeyframeSeconds: 8.3,
		BufferByteLimited: true, BufferMaxBytes: 1 << 30, FreeMemory: 200 << 20, FreeDisk: 100 << 20,
		CredentialsErr: errors.New("access denied"),
		Destinations:   []Destination{{Enabled: true, HasKey: true, State: "retrying", LastError: "refused"}},
		HotkeyProblems: []string{"Ctrl+Alt+F6"},
	})
	for id, want := range map[string]string{
		"obs": "warning notFound", "websocket": "warning failing", "keyframes": "warning long",
		"buffer": "warning full", "memory": "warning low", "disk": "warning low", "webview": "warning missing",
		"credentials": "problem unavailable", "destinations": "problem failing", "hotkeys": "warning taken",
	} {
		c := find(t, checks, id)
		if got := string(c.State) + " " + c.Code; got != want {
			t.Errorf("%s: %s, want %s", id, got, want)
		}
	}
}

// OBS's own delay only matters, and is only known, while connected.
func TestVerticalVideoProblemsArePointedOut(t *testing.T) {
	tall := []Destination{{Enabled: true, HasKey: true, Vertical: true}}
	for code, f := range map[string]Facts{
		"off":       {Destinations: tall},
		"rejected":  {VerticalServer: "s", VerticalError: "codec", Destinations: tall},
		"unused":    {VerticalServer: "s"},
		"waiting":   {VerticalServer: "s", Destinations: tall},
		"receiving": {VerticalServer: "s", VerticalPublishing: true, Destinations: tall},
	} {
		got := ""
		for _, c := range Run(f) {
			if c.ID == "vertical" {
				got = c.Code
			}
		}
		if got != code {
			t.Errorf("%+v reported %q, want %q", f, got, code)
		}
	}
	for _, c := range Run(Facts{}) {
		if c.ID == "vertical" {
			t.Errorf("not in use, yet reported: %+v", c)
		}
	}
}

func TestOBSStreamDelayIsPointedOut(t *testing.T) {
	c := find(t, Run(Facts{OBSWebSocketEnabled: true, OBSConnected: true, OBSStreamDelay: true}), "obsDelay")
	if c.State != Warning {
		t.Errorf("%+v", c)
	}
}

func TestReportHoldsNothingPrivate(t *testing.T) {
	private := Private{
		Secrets: []string{"live_abc123SECRET", "obs-pass", "0123456789abcdef0123"},
		Names:   []string{"My Channel", "jdoe"},
		Folders: []string{`D:\Streams\jdoe`},
	}
	log := []Line{{Time: time.Now(), Level: "WARN", Message: "output failed",
		Details: `platform="My Channel" url=rtmp://ingest.my-server.example/app/live_abc123SECRET?token=zzz ` +
			`path=C:\Users\Jane Doe\AppData file=D:\Streams\jdoe\a.png mail=jane@example.com from 203.0.113.9 ` +
			`password obs-pass token 0123456789abcdef0123 local rtmp://127.0.0.1:1935/live`}}
	report := Report(time.Now(), "Windows", Run(Facts{IngestAddress: "127.0.0.1:1935", OBSError: "obs-pass", OBSWebSocketEnabled: true}), log, private)
	for _, leak := range []string{"live_abc123SECRET", "obs-pass", "0123456789abcdef0123", "My Channel", "jdoe",
		"my-server", "zzz", "Jane", "Doe", "jane@", "203.0.113.9"} {
		if strings.Contains(report, leak) {
			t.Errorf("the report contains %q:\n%s", leak, report)
		}
	}
	if !strings.Contains(report, "127.0.0.1:1935") {
		t.Error("local addresses are needed to diagnose:\n" + report)
	}
}

func TestHotkeysSayWhatThisRunRegisters(t *testing.T) {
	for code, f := range map[string]Facts{
		"off":        {HotkeysOff: true, GlobalShortcuts: 3},
		"noGlobal":   {},
		"registered": {GlobalShortcuts: 3},
	} {
		if c := find(t, Run(f), "hotkeys"); c.Code != code {
			t.Errorf("%s, want %s", c.Code, code)
		}
	}
}

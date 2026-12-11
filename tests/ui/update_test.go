package ui

import (
	"fmt"
	"os"
	"testing"
	"time"
)

// The Updates card: the channel is saved and every state shows the right
// actions. Nothing here contacts GitHub: the states are handed to the page.
func TestUpdatesCard(t *testing.T) {
	app := startApp(t, map[string]any{"interface": map[string]any{"setupDone": true}})
	b := startBrowser(t)
	b.viewport(1180, 900, 1)
	b.open(app.url())
	b.until("the interface", "document.querySelector('#nav [data-page]')")
	b.click("#nav [data-page=about]")
	b.until("the installed version", "document.querySelector('#version').textContent !== '–'")
	b.until("the default channel", "document.querySelector('#update-channel').value === 'stable' && document.querySelector('#update-experimental').hidden")

	b.fill("#update-channel", "alpha")
	waitUntil(t, 10*time.Second, "the saved channel", func() bool {
		var s struct{ Updates struct{ Channel string } }
		return app.call("GET", "settings", nil, &s) == nil && s.Updates.Channel == "alpha"
	})
	b.until("the experimental warning", "!document.querySelector('#update-experimental').hidden")

	// the test executable is a development build with no version to compare
	if os.Getenv("LDC_UI_BIN") == "" {
		b.until("no check without a version", "document.querySelector('#update-check').disabled")
	}

	const state = `showUpdate({current: "0.1.0-alpha.3", installable: %s, status: %s, progress: 0.4, error: %s,
		latest: {version: "0.1.0-alpha.4", notes: "<img src=x onerror=alert(1)> notes", page: "https://example.invalid/release"}})`
	shown := func(installable, status, failure string, want string) {
		t.Helper()
		// the page's own polling must not replace the state being checked
		b.eval("updateAskedAt = Date.now() + 3600000, "+fmt.Sprintf(state, installable, status, failure), nil)
		got := `["download", "install", "portable", "release", "progress"].filter((n) => !document.querySelector("#update-" + n).hidden).join()`
		var visible string
		b.eval(got, &visible)
		if visible != want {
			t.Errorf("%s %s: shows %q, want %q", status, failure, visible, want)
		}
	}
	shown("true", `"available"`, `""`, "download,release")
	b.screenshot("update-available")
	shown("true", `"downloading"`, `""`, "release,progress")
	shown("true", `"ready"`, `""`, "install,release")
	shown("false", `"available"`, `""`, "portable,release")
	shown("true", `"ready"`, `"busy"`, "install,release")
	b.until("the refusal in words", "document.querySelector('#update-message').textContent.includes('OBS')")
	b.until("notes as text", "!document.querySelector('#update-notes img') && document.querySelector('#update-notes').textContent.includes('<img')")
	var problems []string
	b.eval(auditScript, &problems)
	if len(problems) > 0 {
		t.Errorf("accessibility: %v", problems)
	}
}

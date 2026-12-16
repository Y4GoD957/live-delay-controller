package ui

import "testing"

// The engine can move an open window to a page and in and out of compact mode,
// and learns whether that happened: a command nobody carries out is refused.
func TestEngineCommandsTheOpenWindow(t *testing.T) {
	app := startApp(t, map[string]any{"interface": map[string]any{"setupDone": true}})

	// no window open yet: nobody acknowledges
	if err := app.call("POST", "window/command", map[string]string{"action": "navigate", "page": "settings"}, nil); err == nil {
		t.Fatal("a command with no window open was reported as done")
	}

	b := startBrowser(t)
	b.viewport(1180, 900, 1)
	b.open(app.url())
	b.until("the interface", "document.querySelector('#nav [data-page]')")

	send := func(body map[string]string) {
		t.Helper()
		if err := app.call("POST", "window/command", body, nil); err != nil {
			t.Fatalf("%v: %v", body, err)
		}
	}
	send(map[string]string{"action": "navigate", "page": "diagnostics"})
	if !b.is("currentPage === 'diagnostics'") {
		t.Error("the window did not move to the diagnostics page")
	}
	send(map[string]string{"action": "compact", "mode": "on"})
	if !b.is("currentPage === 'compact'") {
		t.Error("compact mode was not entered")
	}
	send(map[string]string{"action": "compact", "mode": "toggle"})
	if !b.is("currentPage === 'diagnostics'") {
		t.Error("toggling did not return to the page before compact mode")
	}
	// an unknown page is refused by the engine, before it reaches the window
	if err := app.call("POST", "window/command", map[string]string{"action": "navigate", "page": "nowhere"}, nil); err == nil {
		t.Error("an unknown page was accepted")
	}
}

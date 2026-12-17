package ui

import (
	"strings"
	"testing"
)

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

// The chat's own window loads the same page with ?popout=1: it must show the
// chat alone and never act on a window command.
func TestChatWindowPageTakesNoWindowCommand(t *testing.T) {
	app := startApp(t, map[string]any{"interface": map[string]any{"setupDone": true}})
	if err := app.call("PUT", "settings", map[string]any{"chat": map[string]any{"enabled": true, "fontSize": 14, "history": 100}}, nil); err != nil {
		t.Fatal(err)
	}
	b := startBrowser(t)
	b.viewport(420, 640, 1)
	b.open("http://" + app.api + "/?popout=1#token=" + app.token)
	b.until("the chat window", "document.body.classList.contains('popout') && document.querySelector('[data-name=chat]') && !document.querySelector('[data-name=chat]').hidden")
	// the only reader of window commands is a window that can carry them out
	if err := app.call("POST", "window/command", map[string]string{"action": "navigate", "page": "settings"}, nil); err == nil {
		t.Fatal("the chat window answered a window command")
	}
	if b.is("document.querySelector('#chat-popout').getClientRects().length > 0 || document.querySelector('#chat-simulate').getClientRects().length > 0") {
		t.Error("the chat window offers the main window's controls")
	}
	if len(b.errors) > 0 {
		t.Errorf("page errors: %s", strings.Join(b.errors, "\n"))
	}
}

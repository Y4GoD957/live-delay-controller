package ui

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/Y4GoD957/live-delay-controller/internal/desktop"
)

// The chat in its own window of the packaged application: WebView2 opens it, and
// it shows the same messages without asking for the token again.
func TestNativeChatWindow(t *testing.T) {
	bin := nativeBinary(t)
	app := startApp(t, map[string]any{"interface": map[string]any{"setupDone": true}})
	if err := app.call("PUT", "settings", map[string]any{"chat": map[string]any{"enabled": true, "fontSize": 14, "history": 100}}, nil); err != nil {
		t.Fatal(err)
	}
	_, b, port := app.openWindowWithPort(bin)
	b.click("#nav [data-page=chat]")
	b.until("the chat page", "settings && settings.chat.enabled && !document.querySelector('#chat-simulate').disabled")
	b.click("#chat-popout")

	// the engine of this test has no tray, so nothing else closes it
	t.Cleanup(func() { desktop.CloseWindow("Live Delay Controller - Chat", filepath.Join(app.dir, "config.json")) })
	popped := attachTo(t, port, "popout=1")
	popped.until("the popped out chat", "document.body.classList.contains('popout') && document.querySelector('#chat-feed')")
	b.click("#chat-simulate")
	popped.until("a message in the other window", "document.querySelector('#chat-feed li')")
	if popped.is("getComputedStyle(document.querySelector('.sidebar')).display !== 'none'") {
		t.Error("the popped out window shows the whole application")
	}
	if !popped.is("typeof window.ldcWindow === 'undefined' && typeof window.ldcHide === 'undefined'") {
		t.Error("the chat window can control a window")
	}
	// window commands belong to the main window alone, every one of them
	for i := range 20 {
		compact := i%2 == 0
		mode, want := "off", "!document.body.classList.contains('compact')"
		if compact {
			mode, want = "on", "document.body.classList.contains('compact')"
		}
		if err := app.call("POST", "commands/window.compact", map[string]any{"mode": mode}, nil); err != nil {
			t.Fatal(err)
		}
		if !b.is(want) {
			t.Fatalf("command %d was confirmed without taking effect", i)
		}
		if !popped.is("document.body.classList.contains('popout') && !document.body.classList.contains('compact')") {
			t.Fatal("the chat window obeyed a window command")
		}
	}
	// hiding the main window leaves the application and the chat running, and
	// the chat does not answer for the window that is gone
	if err := app.call("POST", "window/command", map[string]any{"action": "hide"}, nil); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, 10*time.Second, "no window to answer", func() bool {
		return app.call("POST", "window/command", map[string]any{"action": "navigate", "page": "overview"}, nil) != nil
	})
	if !popped.is("document.body.classList.contains('popout') && document.querySelector('#chat-feed li') !== null") {
		t.Error("the chat window did not survive on its own")
	}
}

// BUG-01, 10 and 17: each instance keeps its own window. A second instance
// opens its own, a closed window comes back with window.show, and -page is
// honoured.
func TestEachInstanceKeepsItsOwnWindow(t *testing.T) {
	bin := nativeBinary(t)
	type engine struct {
		app *instance
		cmd *process
	}
	start := func(extra ...string) engine {
		dir := scratchDir(t)
		a := &instance{t: t, ingest: freeAddress(t), api: freeAddress(t), dir: dir}
		path := writeConfig(t, dir, map[string]any{"ingestAddress": a.ingest, "apiAddress": a.api,
			"interface": map[string]any{"setupDone": true, "notifications": false}})
		attachLog(t, dir)
		t.Cleanup(func() { desktop.CloseWindow("Live Delay Controller", path) })
		p := startProcess(t, nil, bin, append([]string{"-config", path, "-no-hotkeys"}, extra...)...)
		a.waitReady()
		return engine{a, p}
	}
	answered := func(e engine) bool {
		return e.app.call("POST", "window/command", map[string]string{"action": "navigate", "page": "logs"}, nil) == nil
	}

	first, second := start(), start("-page", "chat")
	waitUntil(t, 40*time.Second, "a window for each instance", func() bool { return answered(first) && answered(second) })

	// hiding one window leaves the other, and showing it opens it again
	if err := second.app.call("POST", "commands/window.hide", nil, nil); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, 20*time.Second, "the second window to close", func() bool { return !answered(second) })
	if !answered(first) {
		t.Error("hiding one window closed the other instance's")
	}
	if err := second.app.call("POST", "commands/window.show", nil, nil); err != nil {
		t.Fatalf("window.show: %v", err)
	}
	waitUntil(t, 30*time.Second, "the second window again", func() bool { return answered(second) })
}

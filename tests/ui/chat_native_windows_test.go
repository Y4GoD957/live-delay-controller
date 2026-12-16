package ui

import (
	"testing"
	"time"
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

	popped := attachTo(t, port, "popout=1")
	popped.until("the popped out chat", "document.body.classList.contains('popout') && document.querySelector('#chat-feed')")
	b.click("#chat-simulate")
	popped.until("a message in the other window", "document.querySelector('#chat-feed li')")
	if popped.is("getComputedStyle(document.querySelector('.sidebar')).display !== 'none'") {
		t.Error("the popped out window shows the whole application")
	}
	time.Sleep(500 * time.Millisecond)
	if !b.is("document.querySelector('#chat-feed li') !== null") {
		t.Error("the main window lost the chat")
	}
}

package chat

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestHubBoundsCleansAndRefuses(t *testing.T) {
	now := time.Unix(1000, 0)
	h := New([]string{"twitch"})
	msg := Message{Platform: "twitch", Author: "a\u202eb", Text: "  one\r\ntwo\x00 " + strings.Repeat("x", 900)}
	if err := h.Publish(msg, now); !errors.Is(err, ErrDisabled) {
		t.Fatalf("disabled hub took a message: %v", err)
	}
	h.Configure(true, 3)
	for i := range 5 {
		if err := h.Publish(msg, now.Add(time.Duration(i)*time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	f := h.Since(0)
	if len(f.Messages) != 3 || f.Latest != 5 || f.Cleared != 2 {
		t.Fatalf("history: %d messages, latest %d, cleared %d", len(f.Messages), f.Latest, f.Cleared)
	}
	got := f.Messages[0]
	if got.Author != "ab" || !strings.HasPrefix(got.Text, "one two") || len([]rune(got.Text)) > maxText {
		t.Fatalf("not cleaned: %q %d", got.Author, len(got.Text))
	}
	for _, bad := range []Message{{Platform: "irc", Author: "a", Text: "b"}, {Platform: "twitch", Text: "b"}, {Platform: "twitch", Author: "a", Text: "\x01"}} {
		if err := h.Publish(bad, now); !errors.Is(err, ErrMessage) {
			t.Fatalf("accepted %+v: %v", bad, err)
		}
	}
	later := now.Add(time.Hour)
	var err error
	for range maxPerSecond + 1 {
		err = h.Publish(msg, later)
	}
	if !errors.Is(err, ErrTooFast) {
		t.Fatalf("no rate limit: %v", err)
	}
	h.Clear()
	if f := h.Since(0); len(f.Messages) != 0 || f.Cleared != f.Latest {
		t.Fatalf("clear: %+v", f)
	}
	h.Configure(false, 3)
	if h.Since(0).Enabled {
		t.Fatal("still enabled")
	}
}

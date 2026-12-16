package control

import (
	"errors"
	"testing"
	"time"
)

func TestStreamerbotActionsStayWithinTheirPermissions(t *testing.T) {
	c, store, _ := newController(t)
	s := c.Streamerbot()
	s.Scopes = []string{ScopeRead, ScopeDelay, ScopeSensitive}
	if err := c.SetStreamerbot(s); !errors.Is(err, ErrInvalid) {
		t.Fatalf("the sensitive permission without confirmation: %v", err)
	}
	s.Scopes, s.Password = []string{ScopeRead, ScopeDelay}, "socket-password"
	if err := c.SetStreamerbot(s); err != nil {
		t.Fatal(err)
	}
	if got := c.Streamerbot(); got.Password != "" || !got.HasPassword {
		t.Fatal("the password came back")
	}
	if kept, _ := store.Get(streamerbotSecret); kept != "socket-password" {
		t.Fatal("the password is not in the credential store")
	}

	c.botCommand("delay.set", "30")
	if got := c.Delay().RequestedSeconds; got != 30 {
		t.Fatalf("delay %v", got)
	}
	c.botCommand("protection.enable", "60") // not granted
	if c.Delay().Protection != "disabled" {
		t.Fatal("armed without the permission")
	}
	if err := c.Protect(60 * time.Second); err != nil {
		t.Fatal(err)
	}
	for _, try := range [][2]string{{"delay.set", "5"}, {"delay.disable", ""}, {"delay.live", ""}, {"protection.disable", ""}} {
		c.botCommand(try[0], try[1])
		if d := c.Delay(); d.RequestedSeconds != 60 || d.Protection == "disabled" {
			t.Fatalf("%v weakened protection: %+v", try, d)
		}
	}
	// a flood is cut off
	c.botRecent = nil
	for range commandsPerWindow + 5 {
		c.botCommand("delay.increase", "1")
	}
	if got := c.Delay().RequestedSeconds; got != 60+commandsPerWindow {
		t.Fatalf("after the flood: %v", got)
	}
}

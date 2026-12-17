package control

import (
	"fmt"
	"slices"
	"strings"
)

// Permissions an integration may be granted. They mean the same however it
// connects: with its own credential, or through a connection the application
// opened.
const (
	ScopeRead      = "read"      // state, destinations, the command catalog
	ScopeDelay     = "delay"     // change the delay without weakening protection
	ScopeProtect   = "protect"   // arm protection
	ScopeWindow    = "window"    // move and show the window
	ScopeSensitive = "sensitive" // remove protection or go live while it holds
	ScopeChat      = "chat"      // add messages to the unified chat, never read it
)

// ScopeOf is the permission a catalog command needs, or "" for a command no
// integration may run.
func ScopeOf(id string) string {
	switch id {
	case "delay.live", "protection.change", "protection.disable", "protection.toggle":
		return ScopeSensitive
	case "protection.enable":
		return ScopeProtect
	}
	switch {
	case strings.HasPrefix(id, "delay."):
		return ScopeDelay
	case strings.HasPrefix(id, "window."):
		return ScopeWindow
	}
	return ""
}

// ExecuteScoped runs a command for an integration holding these permissions.
// Without the sensitive one, nothing it runs can weaken protection; with it, only
// the commands that name protection or going live can.
func (c *Controller) ExecuteScoped(scopes []string, id string, args Args) error {
	need := ScopeOf(id)
	if need == "" || !slices.Contains(scopes, need) {
		return fmt.Errorf("%w: this integration may not run %s", ErrForbidden, id)
	}
	return c.ExecuteAllowing(id, args, slices.Contains(scopes, ScopeSensitive))
}

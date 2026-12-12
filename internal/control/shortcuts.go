package control

import (
	"fmt"

	"github.com/Y4GoD957/live-delay-controller/internal/config"
)

// CommandFor maps a stored shortcut to a command of the shared catalog. The
// stored names are older than the catalog and stay valid.
func CommandFor(h config.Hotkey) (id string, args Args, ok bool) {
	seconds := Args{}
	if h.Seconds > 0 {
		seconds["seconds"] = float64(h.Seconds)
	}
	page := func(name string) (string, Args, bool) { return "window.navigate", Args{"page": name}, true }
	switch h.Action {
	case "enable":
		return "delay.enable", seconds, true
	case "disable":
		return "delay.live", nil, true
	case "toggle":
		return "delay.toggle", nil, true
	case "increase":
		return "delay.increase", seconds, true
	case "decrease":
		return "delay.decrease", seconds, true
	case "preset":
		return "delay.preset", Args{"preset": h.Preset}, true
	case "protect":
		// the old toggle could also remove protection: it only arms it until the
		// user confirms it in the settings
		if h.Confirmed {
			return "protection.toggle", nil, true
		}
		return "protection.enable", seconds, true
	case "protectOn":
		return "protection.enable", seconds, true
	case "protectOff":
		return "protection.disable", nil, true
	case "openWindow":
		return "window.show", nil, true
	case "openSettings":
		return page("settings")
	case "openDiagnostics":
		return page("diagnostics")
	case "openOverview":
		return page("overview")
	case "openAlerts":
		return page("alerts")
	case "openIntegrations":
		return page("integrations")
	case "openChat":
		return page("chat")
	case "openTransition":
		return page("transition")
	case "openPlatforms":
		return page("platforms")
	case "toggleCompact":
		return "window.compact", Args{"mode": "toggle"}, true
	case "toggleOnTop":
		return "window.onTop", Args{"mode": "toggle"}, true
	case "hideWindow":
		return "window.hide", nil, true
	case "toggleWindow":
		return "window.toggle", nil, true
	}
	return "", nil, false
}

// RunShortcut carries out one shortcut with the authorization the user stored
// for it, whether it was pressed globally or inside the window.
func (c *Controller) RunShortcut(h config.Hotkey) error {
	id, args, ok := CommandFor(h)
	if !ok {
		return fmt.Errorf("%w: unknown shortcut action %q", ErrInvalid, h.Action)
	}
	if id == "protection.disable" && !h.Confirmed {
		return fmt.Errorf("%w: confirm this shortcut in the settings to let it remove protection", ErrForbidden)
	}
	return c.ExecuteAllowing(id, args, h.Confirmed)
}

// RunAppShortcut runs the enabled application-only shortcut bound to keys in the
// active profile.
func (c *Controller) RunAppShortcut(keys string) error {
	c.mu.Lock()
	var found *config.Hotkey
	for _, h := range c.cfg.Hotkeys {
		if h.Scope == config.ScopeApp && !h.Disabled && h.Keys == keys {
			found = &h
			break
		}
	}
	c.mu.Unlock()
	if found == nil {
		return fmt.Errorf("%w: no application shortcut uses %q", ErrInvalid, keys)
	}
	return c.RunShortcut(*found)
}

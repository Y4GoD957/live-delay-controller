package main

import (
	"testing"

	"github.com/Y4GoD957/live-delay-controller/internal/config"
	"github.com/Y4GoD957/live-delay-controller/internal/control"
)

// Every stored shortcut action must lead to a command of the shared catalog, so
// no shortcut keeps a handler of its own.
func TestEveryHotkeyActionIsACatalogCommand(t *testing.T) {
	var c control.Controller
	s := &shortcuts{controller: &c}
	s.registerDesktopCommands()
	known := map[string]control.CommandInfo{}
	for _, info := range c.Commands() {
		known[info.ID] = info
	}
	// the catalog is what the editor offers: it must list each stored action once,
	// under the command that action runs
	listed := map[string]string{}
	for _, info := range known {
		for _, sc := range info.Shortcuts {
			if prev, dup := listed[sc.Action]; dup {
				t.Errorf("%s is listed by %s and %s", sc.Action, prev, info.ID)
			}
			listed[sc.Action] = info.ID
		}
	}
	for _, action := range config.HotkeyActions {
		id, args, ok := control.CommandFor(config.Hotkey{Action: action, Seconds: 30})
		if !ok {
			t.Errorf("%s has no command", action)
			continue
		}
		if action != "protect" && listed[action] != id {
			t.Errorf("%s runs %s but the catalog lists it under %q", action, id, listed[action])
		}
		if listed[action] == "" {
			t.Errorf("%s is not offered by the catalog", action)
		}
		info, found := known[id]
		if !found {
			t.Errorf("%s -> %s is not in the catalog", action, id)
			continue
		}
		params := map[string]bool{}
		for _, p := range info.Params {
			params[p.Name] = true
		}
		for name := range args {
			if !params[name] {
				t.Errorf("%s -> %s: parameter %q is not declared", action, id, name)
			}
		}
	}
}

func TestRiskyActionsKeepTheirRisk(t *testing.T) {
	var c control.Controller
	for _, info := range c.Commands() {
		switch info.ID {
		case "delay.live", "protection.disable", "protection.toggle":
			if info.Risk != control.RiskProtection {
				t.Errorf("%s has risk %q", info.ID, info.Risk)
			}
		}
	}
}

// The legacy toggle can only arm protection until the user confirms it, and a
// shortcut that removes protection is refused without that confirmation.
func TestLegacyProtectionShortcutNeedsConfirmation(t *testing.T) {
	id, _, _ := control.CommandFor(config.Hotkey{Action: "protect"})
	if id != "protection.enable" {
		t.Errorf("unconfirmed toggle runs %s, want protection.enable", id)
	}
	id, _, _ = control.CommandFor(config.Hotkey{Action: "protect", Confirmed: true})
	if id != "protection.toggle" {
		t.Errorf("confirmed toggle runs %s, want protection.toggle", id)
	}
	var c control.Controller
	s := &shortcuts{controller: &c}
	bindings, problems := s.bind([]config.Hotkey{{Keys: "Ctrl+Alt+F8", Action: "protectOff"}})
	if len(problems) != 0 || len(bindings) != 1 {
		t.Fatalf("bindings %d, problems %v", len(bindings), problems)
	}
}

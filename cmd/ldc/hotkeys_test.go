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
	for _, action := range config.HotkeyActions {
		id, args, ok := commandFor(config.Hotkey{Action: action, Seconds: 30})
		if !ok {
			t.Errorf("%s has no command", action)
			continue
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

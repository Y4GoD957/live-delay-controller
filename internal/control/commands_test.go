package control

import (
	"errors"
	"testing"
)

func TestCatalogLists(t *testing.T) {
	var c Controller
	ids := map[string]Risk{}
	for _, cmd := range c.Commands() {
		ids[cmd.ID] = cmd.Risk
	}
	for id, want := range map[string]Risk{
		"delay.set": RiskDelay, "delay.live": RiskProtection,
		"protection.disable": RiskProtection, "protection.enable": RiskNone, "window.navigate": RiskNone,
	} {
		if got, ok := ids[id]; !ok || got != want {
			t.Errorf("%s: risk %q (present %v), want %q", id, got, ok, want)
		}
	}
}

func TestExecuteRefusesWhatItDoesNotKnow(t *testing.T) {
	var c Controller
	for name, run := range map[string]func() error{
		"unknown command": func() error { return c.Execute("format.disk", nil) },
		"unknown param":   func() error { return c.Execute("delay.toggle", Args{"seconds": 3.0}) },
		"missing seconds": func() error { return c.Execute("delay.set", nil) },
		"negative":        func() error { return c.Execute("delay.set", Args{"seconds": -1.0}) },
		"text as number":  func() error { return c.Execute("delay.set", Args{"seconds": "30"}) },
		"bad page":        func() error { return c.Execute("window.navigate", Args{"page": "../x"}) },
	} {
		if err := run(); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: got %v, want ErrInvalid", name, err)
		}
	}
}

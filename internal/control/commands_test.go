package control

import (
	"errors"
	"testing"
	"time"

	"github.com/Y4GoD957/live-delay-controller/internal/delay"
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

// Going live, a shorter delay or a toggle must not drop protection for a caller
// the user has not confirmed, but must keep working when protection is off.
func TestUnattendedCommandsCannotWeakenProtection(t *testing.T) {
	c, _, _ := newController(t)
	if err := c.Execute("delay.set", Args{"seconds": 10.0}); err != nil {
		t.Fatalf("an ordinary delay change was refused: %v", err)
	}
	if err := c.Protect(20 * time.Second); err != nil {
		t.Fatal(err)
	}
	for name, run := range map[string]func() error{
		"live":     func() error { return c.Execute("delay.live", nil) },
		"shorter":  func() error { return c.Execute("delay.set", Args{"seconds": 5.0}) },
		"toggle":   func() error { return c.Execute("delay.toggle", nil) },
		"external": func() error { return c.ExecuteExternal("delay.set", Args{"seconds": 0.0}) },
	} {
		if err := run(); !errors.Is(err, ErrForbidden) {
			t.Errorf("%s: got %v, want ErrForbidden", name, err)
		}
	}
	if st := c.pipeline.Engine.Status(time.Now()); st.Protection == delay.ProtectionDisabled || st.Requested != 20*time.Second {
		t.Fatalf("protection was weakened: %+v", st)
	}
	if err := c.Execute("delay.set", Args{"seconds": 30.0}); err != nil {
		t.Errorf("a longer delay was refused under protection: %v", err)
	}
	// the user's confirmation allows it
	if err := c.ExecuteAllowing("delay.live", nil, true); err != nil {
		t.Fatalf("a confirmed shortcut was refused: %v", err)
	}
	if st := c.pipeline.Engine.Status(time.Now()); st.Requested != 0 {
		t.Errorf("did not go live: %+v", st)
	}
}

// The sensitive permission allows the commands that name protection or going
// live. It does not turn an ordinary change of delay into a way around them.
func TestSensitivePermissionDoesNotWeakenByAnOrdinaryCommand(t *testing.T) {
	c, _, _ := newController(t)
	if err := c.Protect(60 * time.Second); err != nil {
		t.Fatal(err)
	}
	all := []string{ScopeDelay, ScopeProtect, ScopeSensitive}
	for id, args := range map[string]Args{
		"delay.set": {"seconds": 30.0}, "delay.enable": {"seconds": 30.0}, "delay.decrease": nil,
		"delay.toggle": nil, "protection.enable": {"seconds": 30.0},
	} {
		if err := c.ExecuteScoped(all, id, args); !errors.Is(err, ErrForbidden) {
			t.Errorf("%s = %v, want ErrForbidden", id, err)
		}
		c.expect(t, 60, delay.ProtectionArming)
	}
	if err := c.ExecuteScoped([]string{ScopeDelay, ScopeProtect}, "protection.change", Args{"seconds": 30.0}); !errors.Is(err, ErrForbidden) {
		t.Errorf("protection.change without sensitive = %v", err)
	}
	if err := c.ExecuteScoped(all, "protection.change", Args{"seconds": 30.0}); err != nil {
		t.Fatal(err)
	}
	c.expect(t, 30, delay.ProtectionArming)
	if err := c.ExecuteScoped(all, "delay.live", nil); err != nil {
		t.Fatal(err)
	}
	c.expect(t, 0, delay.ProtectionDisabled)
}

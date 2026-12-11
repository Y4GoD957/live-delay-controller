package control

import "testing"

func TestHotkeyTestModeSwallowsActionsOnlyWhenOn(t *testing.T) {
	c, _, _ := newController(t)
	press := HotkeyPress{Keys: "Ctrl+Alt+F9", Action: "disable"}

	if c.TestingHotkey(press) {
		t.Fatal("skipped with test mode off")
	}
	c.SetHotkeyTest(true)
	if !c.TestingHotkey(press) {
		t.Fatal("not skipped in test mode")
	}
	if s := c.HotkeyTest(); !s.Active || s.RemainingSeconds <= 0 || len(s.Presses) != 1 {
		t.Errorf("%+v", s)
	}
	for range maxPresses + 5 {
		c.TestingHotkey(press)
	}
	c.SetHotkeyTest(false)
	if s := c.HotkeyTest(); s.Active || len(s.Presses) != maxPresses {
		t.Errorf("after ending: active %v, %d presses", s.Active, len(s.Presses))
	}
	if c.TestingHotkey(press) {
		t.Error("still skipping after test mode ended")
	}
}

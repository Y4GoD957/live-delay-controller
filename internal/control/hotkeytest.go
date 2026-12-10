package control

import "time"

// hotkeyTestLength is how long test mode lasts, so it cannot be left on.
const (
	hotkeyTestLength = 5 * time.Minute
	maxPresses       = 50
)

// HotkeyPress is a shortcut received in test mode.
type HotkeyPress struct {
	Keys   string    `json:"keys"`
	Action string    `json:"action"`
	At     time.Time `json:"at"`
	Window string    `json:"window"` // title of the focused window
	Screen string    `json:"screen"` // what Windows says is on screen
}

// HotkeyTest is the state of test mode.
type HotkeyTest struct {
	Active           bool          `json:"active"`
	RemainingSeconds float64       `json:"remainingSeconds"`
	Presses          []HotkeyPress `json:"presses"`
}

type hotkeyTest struct {
	until   time.Time
	presses []HotkeyPress
}

// SetHotkeyTest starts or ends test mode. Starting forgets earlier presses.
func (c *Controller) SetHotkeyTest(on bool) {
	c.testMu.Lock()
	defer c.testMu.Unlock()
	if on {
		c.test = hotkeyTest{until: time.Now().Add(hotkeyTestLength)}
	} else {
		c.test.until = time.Time{}
	}
}

// HotkeyTest returns the state of test mode and what it received.
func (c *Controller) HotkeyTest() HotkeyTest {
	c.testMu.Lock()
	defer c.testMu.Unlock()
	s := HotkeyTest{Presses: append([]HotkeyPress{}, c.test.presses...)}
	if left := time.Until(c.test.until); left > 0 {
		s.Active, s.RemainingSeconds = true, left.Seconds()
	}
	return s
}

// TestingHotkey records the press and reports whether the action must be
// skipped. While a broadcast is going out it is never skipped: a protection
// shortcut must work even if test mode was left on.
func (c *Controller) TestingHotkey(p HotkeyPress) bool {
	if c.Broadcasting() {
		return false
	}
	c.testMu.Lock()
	defer c.testMu.Unlock()
	if !time.Now().Before(c.test.until) {
		return false
	}
	c.test.presses = append(c.test.presses, p)
	if len(c.test.presses) > maxPresses {
		c.test.presses = c.test.presses[1:]
	}
	return true
}

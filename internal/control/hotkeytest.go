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

// captureLease is how long one report that the user is recording a shortcut
// holds; the window renews it, so a closed window cannot leave it on.
const captureLease = 3 * time.Second

// SetHotkeyCapture says whether the user is recording a key combination.
func (c *Controller) SetHotkeyCapture(on bool) {
	c.testMu.Lock()
	defer c.testMu.Unlock()
	if on {
		c.capture = time.Now().Add(captureLease)
	} else {
		c.capture, c.captured = time.Time{}, ""
	}
}

// RecordPress notes a registered shortcut pressed while the user is recording
// one. Windows gives such a press to the application and not to the window, so
// this is the only way the field being recorded can learn of it.
func (c *Controller) RecordPress(keys string) {
	c.testMu.Lock()
	defer c.testMu.Unlock()
	if time.Now().Before(c.capture) {
		c.captured = keys
	}
}

// TakeRecordedPress returns the noted shortcut once, or "".
func (c *Controller) TakeRecordedPress() string {
	c.testMu.Lock()
	defer c.testMu.Unlock()
	keys := c.captured
	c.captured = ""
	return keys
}

// CapturingHotkey reports whether a press must be ignored because a combination
// is being recorded. Arming protection during a broadcast is never ignored.
func (c *Controller) CapturingHotkey(action string) bool {
	if action == "protectOn" && c.Broadcasting() {
		return false
	}
	c.testMu.Lock()
	defer c.testMu.Unlock()
	return time.Now().Before(c.capture)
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

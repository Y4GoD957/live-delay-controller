// Package hotkeys registers system-wide keyboard shortcuts.
package hotkeys

import (
	"fmt"
	"strconv"
	"strings"
)

// Modifier bits, with the values used by the Windows API.
const (
	modAlt     = 0x1
	modControl = 0x2
	modShift   = 0x4
	modWin     = 0x8
)

// Combo is a parsed key combination.
type Combo struct {
	Modifiers uint32
	Key       uint32 // Windows virtual-key code
}

// Parse reads combinations such as "F6", "Ctrl+Alt+D" or "Shift+Num5". Letters
// and digits require Ctrl, Alt or Win so that ordinary typing is not captured.
func Parse(s string) (Combo, error) {
	var c Combo
	parts := strings.Split(s, "+")
	for i, part := range parts {
		name := strings.ToUpper(strings.TrimSpace(part))
		if i < len(parts)-1 {
			switch name {
			case "CTRL", "CONTROL":
				c.Modifiers |= modControl
			case "ALT":
				c.Modifiers |= modAlt
			case "SHIFT":
				c.Modifiers |= modShift
			case "WIN":
				c.Modifiers |= modWin
			default:
				return Combo{}, fmt.Errorf("hotkey %q: unknown modifier %q", s, part)
			}
			continue
		}

		key, typing, ok := keyCode(name)
		if !ok {
			return Combo{}, fmt.Errorf("hotkey %q: unknown key %q", s, part)
		}
		if typing && c.Modifiers&(modControl|modAlt|modWin) == 0 {
			return Combo{}, fmt.Errorf("hotkey %q: add Ctrl, Alt or Win so typing is not captured", s)
		}
		c.Key = key
	}
	return c, nil
}

// keyCode maps a key name to its virtual-key code. typing marks keys used for
// writing text.
func keyCode(name string) (code uint32, typing, ok bool) {
	if len(name) == 1 {
		r := name[0]
		if r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return uint32(r), true, true
		}
		return 0, false, false
	}
	if n, found := strings.CutPrefix(name, "F"); found {
		if i, err := strconv.Atoi(n); err == nil && i >= 1 && i <= 24 {
			return uint32(0x70 + i - 1), false, true
		}
	}
	if n, found := strings.CutPrefix(name, "NUM"); found {
		if i, err := strconv.Atoi(n); err == nil && i >= 0 && i <= 9 {
			return uint32(0x60 + i), false, true
		}
	}
	named := map[string]uint32{
		"PAUSE": 0x13, "PAGEUP": 0x21, "PAGEDOWN": 0x22, "END": 0x23, "HOME": 0x24,
		"INSERT": 0x2D, "DELETE": 0x2E,
	}
	code, ok = named[name]
	return code, false, ok
}

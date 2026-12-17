package hotkeys

import "testing"

func TestParse(t *testing.T) {
	for in, want := range map[string]Combo{
		"F6":            {Key: 0x75},
		"f10":           {Key: 0x79},
		"F24":           {Key: 0x87},
		"Ctrl+Alt+D":    {Modifiers: modControl | modAlt, Key: 'D'},
		"shift + num5":  {Modifiers: modShift, Key: 0x65},
		"Win+1":         {Modifiers: modWin, Key: '1'},
		"Ctrl+PageDown": {Modifiers: modControl, Key: 0x22},
	} {
		got, err := Parse(in)
		if err != nil || got != want {
			t.Errorf("Parse(%q) = %+v, %v; want %+v", in, got, err, want)
		}
	}

	for _, in := range []string{"", "D", "Shift+D", "F25", "Ctrl+", "Hyper+F1", "F1+F2", "Num10"} {
		if c, err := Parse(in); err == nil {
			t.Errorf("Parse(%q) = %+v, want error", in, c)
		}
	}
}

func TestStringReadsBack(t *testing.T) {
	for _, keys := range []string{"F6", "F24", "Ctrl+Alt+Shift+Win+A", "Ctrl+1", "Shift+Num5", "Ctrl+Insert", "Alt+Home", "Pause"} {
		c, err := Parse(keys)
		if err != nil || c.String() != keys {
			t.Errorf("%q read as %q, %v", keys, c, err)
		}
	}
}

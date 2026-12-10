package control

import (
	"testing"
	"time"
)

func TestDecide(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	var never time.Time
	fresh := now.Add(-100 * time.Millisecond)
	quiet := now.Add(-10 * time.Second)
	long := now.Add(-time.Minute)

	for name, tc := range map[string]struct {
		lastFrame                 time.Time
		publishing, running, held bool
		want                      action
	}{
		"nothing yet":                {never, false, false, false, actionNone},
		"obs connected, no output":   {never, true, false, false, actionNone},
		"first media":                {fresh, true, false, false, actionStart},
		"draining after obs stopped": {fresh, false, true, false, actionNone},
		"short interruption":         {quiet, false, true, false, actionNone},
		"stream ended":               {long, false, true, false, actionStop},
		"obs on but delay filling":   {long, true, true, false, actionNone},
		"user stopped outputs":       {fresh, true, false, true, actionNone},
		"held released after end":    {long, false, false, true, actionRelease},
	} {
		if got := decide(now, tc.lastFrame, tc.publishing, tc.running, tc.held); got != tc.want {
			t.Errorf("%s: got %d, want %d", name, got, tc.want)
		}
	}
}

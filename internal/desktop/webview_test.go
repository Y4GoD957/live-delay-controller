package desktop

import "testing"

func TestRuntimeVersion(t *testing.T) {
	for _, c := range []struct {
		values []string
		want   string
	}{
		{nil, ""},
		{[]string{"", "0.0.0.0", ""}, ""},
		{[]string{"", "130.0.2849.56"}, "130.0.2849.56"},
		{[]string{"0.0.0.0", "", "120.0.1.2"}, "120.0.1.2"},
	} {
		if got := runtimeVersion(c.values...); got != c.want {
			t.Errorf("runtimeVersion(%q) = %q, want %q", c.values, got, c.want)
		}
	}
}

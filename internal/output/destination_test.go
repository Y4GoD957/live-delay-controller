package output

import (
	"strings"
	"testing"
)

func TestTargetPutsStreamKeyInFragment(t *testing.T) {
	d := Destination{ID: "a", Name: "A", URL: "rtmps://example.com:443/app", StreamKey: "k_123?test=true"}
	u, err := d.target()
	if err != nil {
		t.Fatal(err)
	}
	if u.Fragment != d.StreamKey || u.Path != "/app" || u.Host != "example.com:443" {
		t.Errorf("target = %#v", u)
	}
}

func TestValidate(t *testing.T) {
	valid := Destination{ID: "a", Name: "A", URL: "rtmp://example.com/live"}
	if err := valid.Validate(); err != nil {
		t.Errorf("valid destination rejected: %v", err)
	}

	for name, mutate := range map[string]func(*Destination){
		"no id":       func(d *Destination) { d.ID = "" },
		"blank name":  func(d *Destination) { d.Name = "  " },
		"http scheme": func(d *Destination) { d.URL = "http://example.com/live" },
		"no host":     func(d *Destination) { d.URL = "rtmp:///live" },
		"no app":      func(d *Destination) { d.URL = "rtmp://example.com" },
		"fragment":    func(d *Destination) { d.URL = "rtmp://example.com/live#secret-key" },
		"unparseable": func(d *Destination) { d.URL = "rtmp://exa mple/secret-key" },
	} {
		d := valid
		mutate(&d)
		err := d.Validate()
		if err == nil {
			t.Errorf("%s: accepted", name)
		} else if strings.Contains(err.Error(), "secret-key") {
			t.Errorf("%s: error leaks input: %v", name, err)
		}
	}
}

func TestRedact(t *testing.T) {
	d := Destination{StreamKey: "live_abc?bandwidthtest=true"}
	got := d.redact("publish live_abc?bandwidthtest=true failed, unknown stream live_abc")
	if strings.Contains(got, "live_abc") {
		t.Errorf("key leaked: %s", got)
	}
}

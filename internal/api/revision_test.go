package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/Y4GoD957/live-delay-controller/internal/control"
)

// Each editable resource refuses a write made from values that are no longer the
// current ones, and keeps the newer values.
func TestStaleWritesAreRefused(t *testing.T) {
	f := newFixture(t)
	var created struct{ ID string }
	response := f.expect(201, "POST", "/api/platforms",
		`{"name":"One","url":"rtmp://example.invalid/live","streamKey":"`+key+`","enabled":true}`)
	if err := json.Unmarshal([]byte(response), &created); err != nil {
		t.Fatal(err)
	}
	platform := "/api/platforms/" + created.ID

	for _, tc := range []struct{ path, newer, stale, kept string }{
		{"/api/settings", `{"autoStartOutputs":false}`, `{"autoStartOutputs":true}`, `"autoStartOutputs":false`},
		{"/api/transition", `{"text":"newer"}`, `{"text":"older"}`, `"text":"newer"`},
		{"/api/obs", `{"address":"127.0.0.1:4466"}`, `{"address":"127.0.0.1:4455"}`, `"address":"127.0.0.1:4466"`},
		{"/api/streamerbot", `{"address":"127.0.0.1:8181"}`, `{"address":"127.0.0.1:8080"}`, `"address":"127.0.0.1:8181"`},
		{platform, `{"name":"One","url":"rtmp://example.invalid/live","enabled":false}`,
			`{"name":"One","url":"rtmp://example.invalid/live","enabled":true}`, `"enabled":false`},
	} {
		read := f.revision(tc.path)
		f.expect(200, "PUT", tc.path, tc.newer)

		code, body, _ := f.send("PUT", tc.path, tc.stale, token, read)
		if code != http.StatusPreconditionFailed {
			t.Errorf("stale PUT %s = %d %s, want 412", tc.path, code, body)
		}
		code, body, _ = f.send("PUT", tc.path, tc.stale, token, "")
		if code != http.StatusPreconditionRequired {
			t.Errorf("PUT %s without a revision = %d %s, want 428", tc.path, code, body)
		}
		get := tc.path
		if tc.path == platform {
			get = "/api/platforms"
		}
		if got := f.expect(200, "GET", get, ""); !strings.Contains(got, tc.kept) {
			t.Errorf("%s: the newer value was not kept: %s", tc.path, got)
		}
	}
}

// The answer to a write carries the revision the next one is made from.
func TestSuccessiveWritesFollowTheAnsweredRevision(t *testing.T) {
	f := newFixture(t)
	base := f.revision("/api/settings")
	for _, body := range []string{`{"defaultDelaySeconds":10}`, `{"defaultDelaySeconds":20}`, `{"logLevel":"debug"}`} {
		code, response, header := f.send("PUT", "/api/settings", body, token, base)
		if code != 200 {
			t.Fatalf("%s = %d %s", body, code, response)
		}
		base = header.Get("ETag")
		if base != f.revision("/api/settings") {
			t.Fatal("the answered revision is not the current one")
		}
	}
}

// Of writers that start from the same values, exactly one is accepted: the check
// and the save cannot be separated.
func TestSimultaneousWritesFromOneRevision(t *testing.T) {
	f := newFixture(t)
	for round := range 20 {
		base := f.revision("/api/settings")
		var wg sync.WaitGroup
		codes := make([]int, 8)
		for i := range codes {
			wg.Go(func() {
				body, _ := json.Marshal(map[string]any{"defaultDelaySeconds": 40 + round*8 + i})
				codes[i], _, _ = f.send("PUT", "/api/settings", string(body), token, base)
			})
		}
		wg.Wait()
		accepted := 0
		for _, code := range codes {
			switch code {
			case 200:
				accepted++
			case http.StatusPreconditionFailed:
			default:
				t.Fatalf("unexpected answer %d", code)
			}
		}
		if accepted != 1 {
			t.Fatalf("round %d: %d writes accepted from one revision", round, accepted)
		}
	}
}

// A change made by a command, such as activating a shortcut profile, also makes
// what was read before it stale; a change to something else does not.
func TestWhatMakesSettingsStale(t *testing.T) {
	f := newFixture(t)
	base := f.revision("/api/settings")
	f.expect(200, "PUT", "/api/transition", `{"text":"unrelated"}`)
	f.expect(201, "POST", "/api/platforms", `{"name":"Two","url":"rtmp://example.invalid/two","streamKey":"`+key+`"}`)
	code, response, header := f.send("PUT", "/api/settings", `{"defaultDelaySeconds":15}`, token, base)
	if code != 200 {
		t.Fatalf("unrelated changes made the settings stale: %d %s", code, response)
	}
	base = header.Get("ETag")
	if _, err := f.control.Profiles(control.ProfileRequest{Action: "create", Name: "Other"}); err != nil {
		t.Fatal(err)
	}
	if code, response, _ = f.send("PUT", "/api/settings", `{"defaultDelaySeconds":25}`, token, base); code != 412 {
		t.Fatalf("a profile change left the older settings writable: %d %s", code, response)
	}
}

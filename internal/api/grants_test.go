package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

func (f *fixture) credential(scopes ...string) (id, tok string) {
	f.t.Helper()
	id, tok, err := f.grants.Issue("test plugin", "other", scopes)
	if err != nil {
		f.t.Fatal(err)
	}
	return id, tok
}

// A credential reaches only what it was granted: the legacy routes of the
// interface no longer let it drop protection.
func TestScopedCredentialCannotWeakenProtection(t *testing.T) {
	f := newFixture(t)
	_, tok := f.credential(ScopeRead, ScopeDelay, ScopeProtect)

	if code, _ := f.do("POST", "/api/delay/set", `{"seconds":10}`, tok); code != http.StatusOK {
		t.Fatalf("an ordinary delay change: %d", code)
	}
	if code, _ := f.do("POST", "/api/protection/enable", `{"seconds":20}`, tok); code != http.StatusOK {
		t.Fatalf("arming protection: %d", code)
	}
	for _, route := range []string{"/api/delay/disable", "/api/protection/disable", "/api/protection/toggle"} {
		if code, _ := f.do("POST", route, "", tok); code != http.StatusForbidden {
			t.Errorf("%s: got %d, want 403", route, code)
		}
	}
	// the body of a request cannot grant what the credential lacks
	if code, _ := f.do("POST", "/api/delay/set", `{"seconds":0}`, tok); code != http.StatusForbidden {
		t.Errorf("going live through set: got %d, want 403", code)
	}
	if code, _ := f.do("POST", "/api/commands/delay.set", `{"seconds":5}`, tok); code != http.StatusForbidden {
		t.Errorf("a shorter delay under protection: got %d, want 403", code)
	}
	if code, _ := f.do("POST", "/api/delay/set", `{"seconds":40}`, tok); code != http.StatusOK {
		t.Errorf("a longer delay under protection: got %d, want 200", code)
	}
	if st := f.control.Delay(); st.Protection == "disabled" || st.RequestedSeconds != 40 {
		t.Fatalf("protection was weakened: %+v", st)
	}
}

func TestSensitiveScopeMayRemoveProtection(t *testing.T) {
	f := newFixture(t)
	_, tok := f.credential(ScopeDelay, ScopeProtect, ScopeSensitive)
	f.do("POST", "/api/protection/enable", `{"seconds":20}`, tok)
	if code, _ := f.do("POST", "/api/delay/disable", "", tok); code != http.StatusOK {
		t.Errorf("a credential granted the scope was refused: %d", code)
	}
}

func TestScopedCredentialsAreIsolatedAndRevocable(t *testing.T) {
	f := newFixture(t)
	id, tok := f.credential(ScopeRead)
	if code, _ := f.do("GET", "/api/status", "", tok); code != http.StatusOK {
		t.Fatalf("read: %d", code)
	}
	// every other route is closed to it, including the interface's settings and keys
	for _, c := range [][2]string{
		{"GET", "/api/settings"}, {"GET", "/api/backup"}, {"PUT", "/api/settings"}, {"POST", "/api/app/quit"},
		{"POST", "/api/platforms"}, {"POST", "/api/delay/toggle"}, {"POST", "/api/window/command"}, {"GET", "/api/logs"},
	} {
		if code, _ := f.do(c[0], c[1], "{}", tok); code != http.StatusForbidden {
			t.Errorf("%s %s: got %d, want 403", c[0], c[1], code)
		}
	}
	if code, _ := f.do("POST", "/api/delay/set", `{"seconds":10}`, tok); code != http.StatusForbidden {
		t.Errorf("a read-only credential changed the delay: %d", code)
	}
	if ok, err := f.grants.Revoke(id); !ok || err != nil {
		t.Fatalf("not revoked: %v", err)
	}
	if code, _ := f.do("GET", "/api/status", "", tok); code != http.StatusUnauthorized {
		t.Errorf("after revocation: got %d, want 401", code)
	}
}

func TestGrantsValidationAndStorage(t *testing.T) {
	var g Grants
	for _, c := range []struct {
		name   string
		scopes []string
	}{{"", []string{ScopeRead}}, {"x", nil}, {"x", []string{"admin"}}, {strings.Repeat("n", 65), []string{ScopeRead}}} {
		if _, _, err := g.Issue(c.name, "other", c.scopes); err == nil {
			t.Errorf("%+v was accepted", c)
		}
	}
	_, tok, err := g.Issue("ok", "other", []string{ScopeRead})
	if err != nil {
		t.Fatal(err)
	}
	if g.find(tok) == nil || g.find(tok+"x") != nil {
		t.Error("lookup by token is wrong")
	}
	for _, listed := range g.List() {
		if strings.Contains(listed.Name+listed.ID, tok) {
			t.Error("the token is in the listing")
		}
	}
	_ = time.Second
}

// The window's channel belongs to the window: a credential can send a command
// only through the catalog (with the window scope, once wired), and can neither
// take a waiting command nor acknowledge one.
func TestWindowChannelIsNotOpenToCredentials(t *testing.T) {
	f := newFixture(t)
	_, tok := f.credential(ScopeRead, ScopeWindow, ScopeDelay)
	for _, c := range [][3]string{
		{"GET", "/api/window/status", ""}, {"POST", "/api/window/ack", `{"id":1}`}, {"POST", "/api/window/command", `{"action":"navigate","page":"logs"}`},
	} {
		if code, _ := f.do(c[0], c[1], c[2], tok); code != http.StatusForbidden {
			t.Errorf("%s %s: got %d, want 403", c[0], c[1], code)
		}
	}
}

// Only the window's own poll is handed a command, and only once; a command it
// took but did not confirm is reported as uncertain, not as "nothing happened".
func TestWindowCommandOverTheAPI(t *testing.T) {
	f := newFixture(t)
	type result struct {
		code int
		body string
	}
	send := func() <-chan result {
		ch := make(chan result, 1)
		go func() {
			code, body := f.do("POST", "/api/window/command", `{"action":"navigate","page":"logs"}`, token)
			ch <- result{code, body}
		}()
		return ch
	}
	take := func() string {
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			if _, body := f.do("GET", "/api/window/status", "", token); strings.Contains(body, `"windowCommand"`) {
				return body
			}
			time.Sleep(time.Millisecond)
		}
		t.Fatal("the window was never offered the command")
		return ""
	}

	// acknowledged: 200; the ordinary status never carries the command
	done := send()
	body := take()
	if _, plain := f.do("GET", "/api/status", "", token); strings.Contains(plain, "windowCommand") {
		t.Error("the ordinary status exposes the window command")
	}
	if _, again := f.do("GET", "/api/window/status", "", token); strings.Contains(again, "windowCommand") {
		t.Error("the command was handed out twice")
	}
	var st struct {
		WindowCommand struct{ ID uint64 } `json:"windowCommand"`
	}
	if err := json.Unmarshal([]byte(body), &st); err != nil {
		t.Fatal(err)
	}
	f.expect(http.StatusOK, "POST", "/api/window/ack", fmt.Sprintf(`{"id":%d}`, st.WindowCommand.ID))
	if r := <-done; r.code != http.StatusOK {
		t.Fatalf("acknowledged command: %d %s", r.code, r.body)
	}
}

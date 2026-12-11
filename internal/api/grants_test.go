package api

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

func (f *fixture) credential(scopes ...string) (id, tok string) {
	f.t.Helper()
	id, tok, err := f.grants.Issue("test plugin", scopes)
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
	if !f.grants.Revoke(id) {
		t.Fatal("not revoked")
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
		if _, _, err := g.Issue(c.name, c.scopes); err == nil {
			t.Errorf("%+v was accepted", c)
		}
	}
	_, tok, err := g.Issue("ok", []string{ScopeRead})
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

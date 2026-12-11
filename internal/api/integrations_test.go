package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func storedGrants(t *testing.T) (*Grants, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "integrations.json")
	return LoadGrants(path), path
}

func TestCredentialsSurviveARestartWithTheirScopes(t *testing.T) {
	g, path := storedGrants(t)
	id, tok, err := g.Issue("Deck", "streamdeck", []string{ScopeRead, ScopeDelay})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), tok) {
		t.Fatal("the token is in the file")
	}
	again := LoadGrants(path)
	if again.LoadErr != nil {
		t.Fatal(again.LoadErr)
	}
	found := again.find(tok)
	if found == nil || found.ID != id || found.Type != "streamdeck" || len(found.Scopes) != 2 || found.has(ScopeSensitive) {
		t.Fatalf("after a restart: %+v", found)
	}
	if again.find(tok+"x") != nil {
		t.Error("an invalid token was accepted")
	}
}

func TestRevocationAndRotationSurviveARestart(t *testing.T) {
	g, path := storedGrants(t)
	revokedID, revoked, _ := g.Issue("A", "other", []string{ScopeRead})
	rotatedID, old, _ := g.Issue("B", "other", []string{ScopeRead})
	if ok, err := g.Revoke(revokedID); !ok || err != nil {
		t.Fatal(ok, err)
	}
	fresh, err := g.Rotate(rotatedID)
	if err != nil {
		t.Fatal(err)
	}
	again := LoadGrants(path)
	if again.find(revoked) != nil {
		t.Error("a revoked credential came back")
	}
	if again.find(old) != nil {
		t.Error("the token before the rotation still works")
	}
	if got := again.find(fresh); got == nil || got.ID != rotatedID {
		t.Errorf("the rotated token does not work: %+v", got)
	}
	if _, err := g.Rotate("nobody"); !errors.Is(err, errNoGrant) {
		t.Errorf("got %v", err)
	}
}

func TestDamagedStorageFailsClosed(t *testing.T) {
	for name, content := range map[string]string{
		"not json":      "{{{",
		"future format": `{"version":99,"grants":[]}`,
		"short hash":    `{"version":1,"grants":[{"id":"x","name":"n","type":"other","scopes":["read"],"hash":"abc"}]}`,
		"unknown scope": fmt.Sprintf(`{"version":1,"grants":[{"id":"x","name":"n","type":"other","scopes":["root"],"hash":"%s"}]}`, hashOf("t")),
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "integrations.json")
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			g := LoadGrants(path)
			if g.LoadErr == nil {
				t.Fatal("damage was not reported")
			}
			if g.find("t") != nil || len(g.List()) != 0 {
				t.Error("a credential was accepted from a damaged file")
			}
			if _, err := os.Stat(path + ".damaged"); err != nil {
				t.Errorf("the damaged file was not kept aside: %v", err)
			}
			// new credentials can be issued afterwards
			if _, _, err := g.Issue("new", "other", []string{ScopeRead}); err != nil {
				t.Errorf("could not recover: %v", err)
			}
		})
	}
}

// An interrupted write leaves the previous file whole: the new content is only
// ever renamed into place.
func TestInterruptedWriteKeepsThePreviousCredentials(t *testing.T) {
	g, path := storedGrants(t)
	_, tok, _ := g.Issue("A", "other", []string{ScopeRead})
	if err := os.WriteFile(path+".tmp", []byte(`{"version":1,"grants":[{"trunc`), 0o600); err != nil {
		t.Fatal(err)
	}
	again := LoadGrants(path)
	if again.LoadErr != nil || again.find(tok) == nil {
		t.Fatalf("a stale temporary file damaged the store: %v", again.LoadErr)
	}
	// and a store that cannot be written changes nothing in memory
	g.path = filepath.Join(t.TempDir(), "missing", "integrations.json")
	if _, _, err := g.Issue("B", "other", []string{ScopeRead}); err == nil {
		t.Error("a credential was issued without being stored")
	}
	if len(g.List()) != 1 {
		t.Errorf("a failed write changed the credentials: %v", g.List())
	}
	if ok, err := g.Revoke(g.List()[0].ID); ok || err == nil {
		t.Error("a revocation that could not be stored was reported as done")
	}
	if len(g.List()) != 1 {
		t.Error("a credential that could not be revoked durably disappeared from view")
	}
}

func TestConcurrentAuthenticationAndRevocation(t *testing.T) {
	g, _ := storedGrants(t)
	var ids, tokens []string
	for i := range 20 {
		id, tok, err := g.Issue(fmt.Sprintf("i%d", i), "other", []string{ScopeRead})
		if err != nil {
			t.Fatal(err)
		}
		ids, tokens = append(ids, id), append(tokens, tok)
	}
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Add(2)
		go func() { defer wg.Done(); g.find(tokens[i]) }()
		go func() { defer wg.Done(); _, _ = g.Revoke(ids[i]) }()
	}
	wg.Wait()
	for i := range 20 {
		if g.find(tokens[i]) != nil {
			t.Errorf("credential %d survived its revocation", i)
		}
	}
}

func TestConnectedMeansRecentlyUsed(t *testing.T) {
	g, _ := storedGrants(t)
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	g.clock = func() time.Time { return now }
	_, tok, _ := g.Issue("A", "other", []string{ScopeRead})
	if g.List()[0].Connected {
		t.Error("an unused credential is shown as connected")
	}
	g.find(tok)
	if !g.List()[0].Connected {
		t.Error("a credential used just now is not connected")
	}
	now = now.Add(2 * time.Minute)
	if g.List()[0].Connected {
		t.Error("a credential unused for minutes is still connected")
	}
	if g.List()[0].LastUsed.IsZero() {
		t.Error("the last use was forgotten")
	}
}

// The management routes belong to the interface's token alone.
func TestIntegrationManagementIsNotReachableWithACredential(t *testing.T) {
	f := newFixture(t)
	_, tok := f.credential(ScopeRead, ScopeDelay, ScopeProtect, ScopeWindow, ScopeSensitive)
	for _, c := range [][3]string{
		{"GET", "/api/integrations", ""},
		{"POST", "/api/integrations", `{"name":"mine","scopes":["sensitive"],"confirmSensitive":true}`},
		{"POST", "/api/integrations/x/rotate", ""},
		{"DELETE", "/api/integrations/x", ""},
	} {
		if code, _ := f.do(c[0], c[1], c[2], tok); code != http.StatusForbidden {
			t.Errorf("%s %s: got %d, want 403", c[0], c[1], code)
		}
	}
}

func TestIntegrationManagementOverTheAPI(t *testing.T) {
	f := newFixture(t)
	// sensitive access needs the explicit confirmation
	f.expect(http.StatusBadRequest, "POST", "/api/integrations", `{"name":"Deck","type":"streamdeck","scopes":["read","sensitive"]}`)
	f.expect(http.StatusBadRequest, "POST", "/api/integrations", `{"name":"Deck","type":"toaster","scopes":["read"]}`)
	body := f.expect(http.StatusCreated, "POST", "/api/integrations", `{"name":"Deck","type":"streamdeck","scopes":["read","delay"]}`)
	var made struct{ ID, Token string }
	if err := json.Unmarshal([]byte(body), &made); err != nil || made.Token == "" {
		t.Fatalf("%v %s", err, body)
	}
	if code, _ := f.do("GET", "/api/status", "", made.Token); code != http.StatusOK {
		t.Fatalf("the new credential does not work: %d", code)
	}
	list := f.expect(http.StatusOK, "GET", "/api/integrations", "")
	if strings.Contains(list, made.Token) || strings.Contains(list, "hash") || !strings.Contains(list, `"Deck"`) {
		t.Errorf("the listing is wrong or leaks: %s", list)
	}
	rotated := f.expect(http.StatusOK, "POST", "/api/integrations/"+made.ID+"/rotate", "")
	var again struct{ Token string }
	_ = json.Unmarshal([]byte(rotated), &again)
	if code, _ := f.do("GET", "/api/status", "", made.Token); code != http.StatusUnauthorized {
		t.Errorf("the old token after rotation: %d", code)
	}
	if code, _ := f.do("GET", "/api/status", "", again.Token); code != http.StatusOK {
		t.Errorf("the rotated token: %d", code)
	}
	f.expect(http.StatusNoContent, "DELETE", "/api/integrations/"+made.ID, "")
	if code, _ := f.do("GET", "/api/status", "", again.Token); code != http.StatusUnauthorized {
		t.Errorf("after revocation: %d", code)
	}
	f.expect(http.StatusNotFound, "DELETE", "/api/integrations/"+made.ID, "")
}

// The window scope reaches the window commands through the catalog and nothing
// of the desktop channel itself.
func TestWindowScopeRunsWindowCommandsThroughTheCatalog(t *testing.T) {
	f := newFixture(t)
	_, window := f.credential(ScopeWindow)
	_, delay := f.credential(ScopeDelay)
	// the catalog command reaches the (absent) window: 409 means it was allowed and tried
	if code, _ := f.do("POST", "/api/commands/window.navigate", `{"page":"logs"}`, window); code != http.StatusConflict {
		t.Errorf("window scope: got %d, want 409 (allowed, no window open)", code)
	}
	if code, _ := f.do("POST", "/api/commands/window.navigate", `{"page":"logs"}`, delay); code != http.StatusForbidden {
		t.Errorf("a credential without the window scope: got %d, want 403", code)
	}
	if code, _ := f.do("POST", "/api/commands/window.navigate", `{"page":"../x"}`, window); code != http.StatusBadRequest {
		t.Errorf("an invalid page: got %d, want 400", code)
	}
	if code, _ := f.do("POST", "/api/commands/delay.toggle", "", window); code != http.StatusForbidden {
		t.Errorf("the window scope ran a delay command: %d", code)
	}
}

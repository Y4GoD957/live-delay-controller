package api

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"

	"github.com/Y4GoD957/live-delay-controller/internal/control"
)

// Scopes an integration credential can hold. The interface's own token is not
// one of these: it belongs to the application window and is not given to
// plugins, scripts or control surfaces.
const (
	ScopeRead      = "read"      // state, destinations, the command catalog
	ScopeDelay     = "delay"     // change the delay without weakening protection
	ScopeProtect   = "protect"   // arm protection
	ScopeWindow    = "window"    // move and show the window
	ScopeSensitive = "sensitive" // remove protection or go live while it holds
)

var allScopes = []string{ScopeRead, ScopeDelay, ScopeProtect, ScopeWindow, ScopeSensitive}

// Grant is one revocable credential and what it may do.
type Grant struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Scopes []string `json:"scopes"`
	hash   [32]byte
}

// Grants holds integration credentials. Only a hash of each token is kept, and
// the token is shown once, when it is issued. They live in memory for now: no
// plugin pairs yet, so nothing is persisted and a restart revokes them all.
type Grants struct {
	mu     sync.Mutex
	grants []*Grant
}

// Issue creates a credential and returns its id and token.
func (g *Grants) Issue(name string, scopes []string) (id, token string, err error) {
	if name == "" || len(name) > 64 {
		return "", "", fmt.Errorf("name must have 1 to 64 characters")
	}
	if len(scopes) == 0 {
		return "", "", fmt.Errorf("a credential needs at least one scope")
	}
	for _, s := range scopes {
		if !slices.Contains(allScopes, s) {
			return "", "", fmt.Errorf("unknown scope %q", s)
		}
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", "", err
	}
	idRaw := make([]byte, 6)
	if _, err := rand.Read(idRaw); err != nil {
		return "", "", err
	}
	token = base64.RawURLEncoding.EncodeToString(raw)
	grant := &Grant{ID: base64.RawURLEncoding.EncodeToString(idRaw), Name: name, Scopes: slices.Clone(scopes), hash: sha256.Sum256([]byte(token))}
	g.mu.Lock()
	g.grants = append(g.grants, grant)
	g.mu.Unlock()
	return grant.ID, token, nil
}

// Revoke removes a credential; its token stops working at once.
func (g *Grants) Revoke(id string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	before := len(g.grants)
	g.grants = slices.DeleteFunc(g.grants, func(x *Grant) bool { return x.ID == id })
	return len(g.grants) != before
}

// List returns the credentials without their tokens.
func (g *Grants) List() []Grant {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := make([]Grant, 0, len(g.grants))
	for _, x := range g.grants {
		out = append(out, Grant{ID: x.ID, Name: x.Name, Scopes: slices.Clone(x.Scopes)})
	}
	return out
}

func (g *Grants) find(token string) *Grant {
	sum := sha256.Sum256([]byte(token))
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, x := range g.grants {
		if x.hash == sum { // hashes of random tokens: no secret is compared
			c := *x
			return &c
		}
	}
	return nil
}

func (x *Grant) has(scope string) bool { return slices.Contains(x.Scopes, scope) }

// legacyCommands are the interface's older routes, answered for an integration
// by the shared catalog, which is where the protection rules are enforced.
var legacyCommands = map[string]string{
	"POST /api/delay/enable":       "delay.enable",
	"POST /api/delay/set":          "delay.set",
	"POST /api/delay/disable":      "delay.live",
	"POST /api/delay/toggle":       "delay.toggle",
	"POST /api/delay/increase":     "delay.increase",
	"POST /api/delay/decrease":     "delay.decrease",
	"POST /api/protection/enable":  "protection.enable",
	"POST /api/protection/disable": "protection.disable",
	"POST /api/protection/toggle":  "protection.toggle",
}

// scopeOf is the scope a catalog command needs.
func scopeOf(id string) string {
	switch id {
	case "delay.live", "protection.disable", "protection.toggle":
		return ScopeSensitive
	case "protection.enable":
		return ScopeProtect
	}
	switch {
	case strings.HasPrefix(id, "delay."):
		return ScopeDelay
	case strings.HasPrefix(id, "window."):
		return ScopeWindow
	}
	return ""
}

// scoped answers a request made with an integration credential. Everything not
// listed here is refused: a credential only ever reaches what it was granted.
func (s *server) scoped(w http.ResponseWriter, r *http.Request, g *Grant, interfaceRoutes http.Handler) {
	route := r.Method + " " + r.URL.Path
	switch {
	case r.Method == http.MethodGet && slices.Contains(readRoutes, r.URL.Path):
		if !g.has(ScopeRead) {
			writeError(w, http.StatusForbidden, "this credential may not read the state")
			return
		}
		interfaceRoutes.ServeHTTP(w, r)
		return
	case strings.HasPrefix(r.URL.Path, "/api/commands/") && r.Method == http.MethodPost:
		s.scopedCommand(w, r, g, strings.TrimPrefix(r.URL.Path, "/api/commands/"))
		return
	case legacyCommands[route] != "":
		s.scopedCommand(w, r, g, legacyCommands[route])
		return
	}
	writeError(w, http.StatusForbidden, "this credential may not use this route")
}

var readRoutes = []string{"/api/status", "/api/delay", "/api/buffer/status", "/api/platforms", "/api/metrics", "/api/commands"}

func (s *server) scopedCommand(w http.ResponseWriter, r *http.Request, g *Grant, id string) {
	need := scopeOf(id)
	if need == "" || !g.has(need) {
		writeError(w, http.StatusForbidden, "this credential may not run "+id)
		return
	}
	var args control.Args
	if !decode(w, r, &args) {
		return
	}
	// the request names no authorization: it is the credential's scope alone
	if err := s.control.ExecuteAllowing(id, args, g.has(ScopeSensitive)); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.control.Delay())
}

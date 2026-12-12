package api

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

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
	ScopeChat      = "chat"      // add messages to the unified chat, never read it
)

var allScopes = []string{ScopeRead, ScopeDelay, ScopeProtect, ScopeWindow, ScopeSensitive, ScopeChat}

// Types of integration, for display; they grant nothing by themselves.
var integrationTypes = []string{"streamdeck", "streamerbot", "aitum", "chat", "other"}

// connectedWithin is how recently a credential must have been used for the
// integration to count as connected rather than merely authorized.
const connectedWithin = 30 * time.Second

// Grant is one revocable credential and what it may do.
type Grant struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Type     string    `json:"type"`
	Scopes   []string  `json:"scopes"`
	Created  time.Time `json:"created"`
	LastUsed time.Time `json:"lastUsed,omitzero"`
	Hash     string    `json:"hash,omitempty"` // hex SHA-256 of the token; never the token
}

// View is a grant as an interface shows it: no hash, and a state.
type View struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Type      string    `json:"type"`
	Scopes    []string  `json:"scopes"`
	Created   time.Time `json:"created"`
	LastUsed  time.Time `json:"lastUsed,omitzero"`
	Connected bool      `json:"connected"` // used within the last seconds
}

const grantsFormat = 1

type grantsFile struct {
	Version int      `json:"version"`
	Grants  []*Grant `json:"grants"`
}

// Grants holds integration credentials. Only a hash of each token is kept, and
// the token is shown once, when it is issued or rotated. With a path they are
// kept in their own file, apart from the settings, so backups and exports never
// carry them; without one they live in memory only.
type Grants struct {
	mu        sync.Mutex
	grants    []*Grant
	path      string
	persisted time.Time // last write, to keep "last used" from writing at every request
	clock     func() time.Time
	// LoadErr is why the stored credentials could not be read, if they could not.
	// They are then all refused (fail closed) and the damaged file is kept aside.
	LoadErr error
}

func (g *Grants) now() time.Time {
	if g.clock != nil {
		return g.clock()
	}
	return time.Now()
}

// LoadGrants reads the credentials stored at path. A missing file is no
// credentials; an unreadable or damaged one is moved aside and reported in
// LoadErr, and no credential is accepted until new ones are issued.
func LoadGrants(path string) *Grants {
	g := &Grants{path: path}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return g
	}
	var f grantsFile
	if err == nil {
		err = json.Unmarshal(data, &f)
	}
	if err == nil && f.Version != grantsFormat {
		err = fmt.Errorf("unsupported credential file version %d", f.Version)
	}
	for _, x := range f.Grants {
		if err == nil && (x.ID == "" || len(x.Hash) != 64 || len(x.Scopes) == 0) {
			err = errors.New("incomplete credential entry")
		}
		for _, sc := range x.Scopes {
			if !slices.Contains(allScopes, sc) {
				err = fmt.Errorf("unknown scope %q", sc)
			}
		}
	}
	if err != nil {
		g.LoadErr = fmt.Errorf("integration credentials: %w", err)
		_ = os.Rename(path, path+".damaged")
		return g
	}
	g.grants = f.Grants
	return g
}

// save writes the credentials atomically, with the file readable by this user
// only. The caller holds the lock.
func (g *Grants) save() error {
	if g.path == "" {
		return nil
	}
	data, err := json.MarshalIndent(grantsFile{Version: grantsFormat, Grants: g.grants}, "", "  ")
	if err != nil {
		return err
	}
	tmp := g.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, g.path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	g.persisted = g.now()
	return nil
}

func newToken() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

func hashOf(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// Issue creates a credential and returns its id and token. Nothing is created if
// it cannot be stored.
func (g *Grants) Issue(name, kind string, scopes []string) (id, token string, err error) {
	if name == "" || len(name) > 64 {
		return "", "", fmt.Errorf("name must have 1 to 64 characters")
	}
	if kind == "" {
		kind = "other"
	}
	if !slices.Contains(integrationTypes, kind) {
		return "", "", fmt.Errorf("unknown integration type %q", kind)
	}
	if len(scopes) == 0 {
		return "", "", fmt.Errorf("a credential needs at least one scope")
	}
	for _, s := range scopes {
		if !slices.Contains(allScopes, s) {
			return "", "", fmt.Errorf("unknown scope %q", s)
		}
	}
	token, err = newToken()
	if err != nil {
		return "", "", err
	}
	idRaw := make([]byte, 6)
	if _, err := rand.Read(idRaw); err != nil {
		return "", "", err
	}
	grant := &Grant{ID: base64.RawURLEncoding.EncodeToString(idRaw), Name: name, Type: kind, Scopes: slices.Compact(slices.Sorted(slices.Values(scopes))),
		Created: g.now().UTC().Truncate(time.Second), Hash: hashOf(token)}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.LoadErr = nil // a new credential starts a clean store
	g.grants = append(g.grants, grant)
	if err := g.save(); err != nil {
		g.grants = g.grants[:len(g.grants)-1]
		return "", "", fmt.Errorf("storing the credential: %w", err)
	}
	return grant.ID, token, nil
}

// Rotate replaces a credential's token, keeping its id and scopes. The old
// token stops working at once.
func (g *Grants) Rotate(id string) (string, error) {
	token, err := newToken()
	if err != nil {
		return "", err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, x := range g.grants {
		if x.ID == id {
			old := x.Hash
			x.Hash = hashOf(token)
			if err := g.save(); err != nil {
				x.Hash = old
				return "", fmt.Errorf("storing the credential: %w", err)
			}
			return token, nil
		}
	}
	return "", errNoGrant
}

var errNoGrant = errors.New("no such integration")

// Revoke removes a credential; its token stops working at once, and stays
// revoked after a restart. It is refused for good only if the removal could not
// be stored, in which case the credential stays active and the error says so.
func (g *Grants) Revoke(id string) (bool, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	i := slices.IndexFunc(g.grants, func(x *Grant) bool { return x.ID == id })
	if i < 0 {
		return false, nil
	}
	removed := g.grants[i]
	g.grants = slices.Delete(slices.Clone(g.grants), i, i+1)
	if err := g.save(); err != nil {
		// not stored: it would come back after a restart, so keep it visible
		g.grants = slices.Insert(g.grants, i, removed)
		return false, fmt.Errorf("storing the revocation: %w", err)
	}
	return true, nil
}

// List returns the credentials without their hashes or tokens.
func (g *Grants) List() []View {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := g.now()
	out := make([]View, 0, len(g.grants))
	for _, x := range g.grants {
		out = append(out, View{ID: x.ID, Name: x.Name, Type: x.Type, Scopes: slices.Clone(x.Scopes), Created: x.Created, LastUsed: x.LastUsed,
			Connected: !x.LastUsed.IsZero() && now.Sub(x.LastUsed) < connectedWithin})
	}
	return out
}

// find returns a copy of the credential a token belongs to and notes its use.
func (g *Grants) find(token string) *Grant {
	sum := hashOf(token)
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, x := range g.grants {
		if subtle.ConstantTimeCompare([]byte(x.Hash), []byte(sum)) == 1 {
			now := g.now()
			x.LastUsed = now.UTC().Truncate(time.Second)
			if now.Sub(g.persisted) > time.Minute {
				_ = g.save() // best effort: "last used" is not worth failing a request
			}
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
	case route == "POST /api/chat/messages":
		if !g.has(ScopeChat) {
			writeError(w, http.StatusForbidden, "this credential may not send chat messages")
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

var readRoutes = []string{"/api/status", "/api/delay", "/api/buffer/status", "/api/platforms", "/api/metrics", "/api/commands",
	"/api/presets", "/api/integration/state"}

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

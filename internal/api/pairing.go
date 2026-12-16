package api

import (
	"crypto/rand"
	"crypto/subtle"
	"fmt"
	"math/big"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
)

// Pairing lets a plugin obtain its own credential without the user copying a
// token. The plugin asks, showing a six digit code; the user sees the same code
// in the window and approves; the plugin collects the credential once, with a
// secret only it received. Asking grants nothing by itself.
const (
	pairingLife    = 2 * time.Minute
	maxPairings    = 3
	pairingsPerMin = 10
	// pairingHeader makes a request from a web page need a CORS preflight,
	// which is never granted.
	pairingHeader = "X-LDC-Pairing"
	secretHeader  = "X-LDC-Pairing-Secret"
)

type pairing struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Type    string    `json:"type"`
	Scopes  []string  `json:"scopes"` // asked for
	Code    string    `json:"code"`
	Expires time.Time `json:"expires"`

	secret   string
	approved bool
	token    string
	granted  []string
	grantID  string
}

type pairings struct {
	mu     sync.Mutex
	open   []*pairing
	recent []time.Time
	clock  func() time.Time
}

func (p *pairings) now() time.Time {
	if p.clock != nil {
		return p.clock()
	}
	return time.Now()
}

// prune drops expired requests. The caller holds the lock.
func (p *pairings) prune() {
	now := p.now()
	p.open = slices.DeleteFunc(p.open, func(x *pairing) bool { return now.After(x.Expires) })
	p.recent = slices.DeleteFunc(p.recent, func(t time.Time) bool { return now.Sub(t) > time.Minute })
}

func (p *pairings) find(id string) *pairing {
	if i := slices.IndexFunc(p.open, func(x *pairing) bool { return x.ID == id }); i >= 0 {
		return p.open[i]
	}
	return nil
}

// fromProgram rejects what a web page could send.
func fromProgram(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	return err == nil && u.Host == r.Host
}

func (s *server) requestPairing(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get(pairingHeader) != "1" || !fromProgram(r) {
		writeError(w, http.StatusForbidden, "pairing is only for programs on this computer")
		return
	}
	var body struct {
		Name   string   `json:"name"`
		Type   string   `json:"type"`
		Scopes []string `json:"scopes"`
	}
	if !decode(w, r, &body) {
		return
	}
	name := strings.TrimSpace(body.Name)
	valid := name != "" && len([]rune(name)) <= 64 && slices.Contains(integrationTypes, body.Type) && len(body.Scopes) > 0
	for _, scope := range body.Scopes {
		valid = valid && slices.Contains(allScopes, scope)
	}
	if !valid {
		writeError(w, http.StatusBadRequest, "a pairing needs a name, a known type and known scopes")
		return
	}
	code, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		fail(w, err)
		return
	}
	id, err := newToken()
	if err != nil {
		fail(w, err)
		return
	}
	secret, err := newToken()
	if err != nil {
		fail(w, err)
		return
	}

	p := &s.pairs
	p.mu.Lock()
	defer p.mu.Unlock()
	p.prune()
	if len(p.open) >= maxPairings || len(p.recent) >= pairingsPerMin {
		writeError(w, http.StatusTooManyRequests, "too many pairing requests; try again in a moment")
		return
	}
	x := &pairing{ID: id[:16], Name: name, Type: body.Type, Scopes: slices.Compact(slices.Sorted(slices.Values(body.Scopes))),
		Code: fmt.Sprintf("%06d", code.Int64()), Expires: p.now().Add(pairingLife), secret: secret}
	p.open = append(p.open, x)
	p.recent = append(p.recent, p.now())
	writeJSON(w, http.StatusCreated, map[string]any{"id": x.ID, "secret": secret, "code": x.Code, "expires": x.Expires})
}

// collectPairing answers the plugin that asked. The credential is handed out
// once and the request is then gone.
func (s *server) collectPairing(w http.ResponseWriter, r *http.Request) {
	p := &s.pairs
	p.mu.Lock()
	defer p.mu.Unlock()
	p.prune()
	x := p.find(r.PathValue("id"))
	if x == nil || subtle.ConstantTimeCompare([]byte(r.Header.Get(secretHeader)), []byte(x.secret)) != 1 {
		writeError(w, http.StatusNotFound, "no such pairing request: it expired, was refused or already used")
		return
	}
	if !x.approved {
		writeJSON(w, http.StatusAccepted, map[string]string{"status": "pending"})
		return
	}
	p.open = slices.DeleteFunc(p.open, func(o *pairing) bool { return o == x })
	writeJSON(w, http.StatusOK, map[string]any{"status": "approved", "token": x.token, "id": x.grantID, "scopes": x.granted})
}

func (s *server) listPairings(w http.ResponseWriter, _ *http.Request) {
	p := &s.pairs
	p.mu.Lock()
	defer p.mu.Unlock()
	p.prune()
	out := []pairing{}
	for _, x := range p.open {
		if !x.approved {
			out = append(out, *x)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"requests": out})
}

// approvePairing is the user's decision, made in the window. The credential gets
// at most what was asked for.
func (s *server) approvePairing(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Scopes           []string `json:"scopes"`
		ConfirmSensitive bool     `json:"confirmSensitive"`
	}
	if !decode(w, r, &body) {
		return
	}
	p := &s.pairs
	p.mu.Lock()
	defer p.mu.Unlock()
	p.prune()
	x := p.find(r.PathValue("id"))
	if x == nil || x.approved {
		writeError(w, http.StatusNotFound, "no such pairing request")
		return
	}
	for _, scope := range body.Scopes {
		if !slices.Contains(x.Scopes, scope) {
			writeError(w, http.StatusBadRequest, "only what was asked for can be granted")
			return
		}
	}
	if slices.Contains(body.Scopes, ScopeSensitive) && !body.ConfirmSensitive {
		writeError(w, http.StatusBadRequest, "the sensitive permission needs its own confirmation")
		return
	}
	id, token, err := s.grants.Issue(x.Name, x.Type, body.Scopes)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	x.approved, x.token, x.grantID, x.granted = true, token, id, body.Scopes
	x.Expires = p.now().Add(pairingLife)
	writeJSON(w, http.StatusOK, map[string]string{"id": id})
}

func (s *server) refusePairing(w http.ResponseWriter, r *http.Request) {
	p := &s.pairs
	p.mu.Lock()
	defer p.mu.Unlock()
	p.open = slices.DeleteFunc(p.open, func(x *pairing) bool { return x.ID == r.PathValue("id") })
	w.WriteHeader(http.StatusNoContent)
}

package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func newPairingServer(t *testing.T) (http.Handler, *server) {
	t.Helper()
	// routes only: pairing does not touch the engine
	s := &server{token: "window", grants: &Grants{}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/pair", s.requestPairing)
	mux.HandleFunc("GET /api/pair/{id}", s.collectPairing)
	mux.HandleFunc("GET /api/pairing", s.listPairings)
	mux.HandleFunc("POST /api/pairing/{id}/approve", s.approvePairing)
	mux.HandleFunc("DELETE /api/pairing/{id}", s.refusePairing)
	return mux, s
}

func call(h http.Handler, method, path, body string, headers map[string]string) (int, map[string]any) {
	r := httptest.NewRequest(method, "http://127.0.0.1:8750"+path, strings.NewReader(body))
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func TestPairingGrantsOnceAndOnlyWhatWasApproved(t *testing.T) {
	h, s := newPairingServer(t)
	now := time.Unix(1000, 0)
	s.pairs.clock = func() time.Time { return now }
	ask := `{"name":"Deck","type":"streamdeck","scopes":["read","delay"]}`
	program := map[string]string{pairingHeader: "1"}

	for name, headers := range map[string]map[string]string{
		"no header": nil,
		"web page":  {pairingHeader: "1", "Origin": "https://example.com"},
	} {
		if code, _ := call(h, "POST", "/api/pair", ask, headers); code != http.StatusForbidden {
			t.Errorf("%s: %d", name, code)
		}
	}
	code, asked := call(h, "POST", "/api/pair", ask, program)
	if code != http.StatusCreated || len(asked["code"].(string)) != 6 {
		t.Fatalf("ask: %d %v", code, asked)
	}
	id, secret := asked["id"].(string), asked["secret"].(string)
	mine := map[string]string{secretHeader: secret}
	if code, _ := call(h, "GET", "/api/pair/"+id, "", mine); code != http.StatusAccepted {
		t.Fatalf("before approval: %d", code)
	}
	if code, _ := call(h, "GET", "/api/pair/"+id, "", map[string]string{secretHeader: "guess"}); code != http.StatusNotFound {
		t.Fatalf("wrong secret: %d", code)
	}
	if code, _ := call(h, "POST", "/api/pairing/"+id+"/approve", `{"scopes":["read","sensitive"],"confirmSensitive":true}`, nil); code != http.StatusBadRequest {
		t.Fatalf("more than asked: %d", code)
	}
	if code, out := call(h, "POST", "/api/pairing/"+id+"/approve", `{"scopes":["read"]}`, nil); code != http.StatusOK {
		t.Fatalf("approve: %d %v", code, out)
	}
	code, got := call(h, "GET", "/api/pair/"+id, "", mine)
	if code != http.StatusOK || got["token"] == "" {
		t.Fatalf("collect: %d %v", code, got)
	}
	if g := s.grants.find(got["token"].(string)); g == nil || g.has(ScopeDelay) || !g.has(ScopeRead) {
		t.Fatalf("grant: %+v", g)
	}
	if code, _ := call(h, "GET", "/api/pair/"+id, "", mine); code != http.StatusNotFound {
		t.Fatalf("collected twice: %d", code)
	}

	for range maxPairings {
		call(h, "POST", "/api/pair", ask, program)
	}
	if code, _ := call(h, "POST", "/api/pair", ask, program); code != http.StatusTooManyRequests {
		t.Fatalf("unbounded requests: %d", code)
	}
	now = now.Add(pairingLife + time.Second)
	if _, out := call(h, "GET", "/api/pairing", "", nil); len(out["requests"].([]any)) != 0 {
		t.Fatalf("expired requests remain: %v", out)
	}
}

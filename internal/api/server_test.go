package api

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Y4GoD957/live-delay-controller/internal/app"
	"github.com/Y4GoD957/live-delay-controller/internal/config"
	"github.com/Y4GoD957/live-delay-controller/internal/control"
	"github.com/Y4GoD957/live-delay-controller/internal/output"
	"github.com/Y4GoD957/live-delay-controller/internal/secrets"
)

const (
	token = "test-token"
	key   = "super-secret-stream-key"
)

type fixture struct {
	t       *testing.T
	handler http.Handler
	path    string
	store   *secrets.Memory
	control *control.Controller
	grants  *Grants
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	cfg := config.Default()
	path := filepath.Join(t.TempDir(), "config.json")
	store := &secrets.Memory{}
	pipeline := app.New(app.Options{
		MaxDelay: time.Duration(cfg.MaxDelaySeconds) * time.Second,
		MaxBytes: 1 << 20,
		Retry:    output.DefaultPolicy(),
		Logger:   slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	c, err := control.New(pipeline, cfg, path, store)
	if err != nil {
		t.Fatal(err)
	}
	grants := &Grants{}
	return &fixture{t: t, handler: Handler(c, token, nil, Extras{Grants: grants}), path: path, store: store, control: c, grants: grants}
}

func (f *fixture) do(method, path, body, auth string) (int, string) {
	f.t.Helper()
	code, response, _ := f.send(method, path, body, auth, "")
	return code, response
}

// send is do with the revision a write is made from, and returns the headers.
func (f *fixture) send(method, path, body, auth, base string) (int, string, http.Header) {
	f.t.Helper()
	r := httptest.NewRequest(method, "http://127.0.0.1:8750"+path, strings.NewReader(body))
	if auth != "" {
		r.Header.Set("Authorization", "Bearer "+auth)
	}
	if base != "" {
		r.Header.Set("If-Match", base)
	}
	w := httptest.NewRecorder()
	f.handler.ServeHTTP(w, r)
	return w.Code, w.Body.String(), w.Header()
}

// revision reads what a write to path would be made from, as a client does.
func (f *fixture) revision(path string) string {
	f.t.Helper()
	if id, ok := strings.CutPrefix(path, "/api/platforms/"); ok {
		var list []struct{ ID, Revision string }
		_, response := f.do("GET", "/api/platforms", "", token)
		if err := json.Unmarshal([]byte(response), &list); err != nil {
			f.t.Fatal(err)
		}
		for _, p := range list {
			if p.ID == id {
				return p.Revision
			}
		}
		return "unknown"
	}
	_, _, header := f.send("GET", path, "", token, "")
	return header.Get("ETag")
}

func (f *fixture) expect(want int, method, path, body string) string {
	f.t.Helper()
	base := ""
	if method == "PUT" && path != "/api/autostart" {
		base = f.revision(path)
	}
	code, response, _ := f.send(method, path, body, token, base)
	if code != want {
		f.t.Fatalf("%s %s = %d %s, want %d", method, path, code, response, want)
	}
	return response
}

func TestAuthentication(t *testing.T) {
	f := newFixture(t)

	for _, auth := range []string{"", "wrong"} {
		if code, _ := f.do("GET", "/api/status", "", auth); code != http.StatusUnauthorized {
			t.Errorf("status with token %q = %d", auth, code)
		}
		if code, _ := f.do("POST", "/api/delay/disable", "", auth); code != http.StatusUnauthorized {
			t.Errorf("disable with token %q = %d", auth, code)
		}
	}
	if code, _ := f.do("GET", "/api/health", "", ""); code != http.StatusOK {
		t.Errorf("health = %d", code)
	}
}

func TestForeignHostIsRejected(t *testing.T) {
	f := newFixture(t)
	r := httptest.NewRequest("GET", "http://attacker.example/api/health", nil)
	w := httptest.NewRecorder()
	f.handler.ServeHTTP(w, r)
	if w.Code != http.StatusForbidden {
		t.Errorf("code = %d", w.Code)
	}
}

func TestDelayEndpoints(t *testing.T) {
	f := newFixture(t)

	requested := func(response, want string) {
		t.Helper()
		if !strings.Contains(response, `"requestedSeconds":`+want+",") {
			t.Errorf("response %s, want requested %s", response, want)
		}
	}
	requested(f.expect(200, "POST", "/api/delay/enable", ""), "30")
	requested(f.expect(200, "POST", "/api/delay/set", `{"seconds":45}`), "45")
	requested(f.expect(200, "POST", "/api/delay/disable", ""), "0")
	requested(f.expect(200, "POST", "/api/delay/toggle", ""), "45")
	requested(f.expect(200, "POST", "/api/delay/toggle", ""), "0")
	requested(f.expect(200, "POST", "/api/delay/enable", `{"seconds":10}`), "10")

	for _, body := range []string{"", `{"seconds":-1}`, `{"seconds":301}`, `{"seconds":1e300}`, `{"secs":1}`, `nonsense`} {
		f.expect(400, "POST", "/api/delay/set", body)
	}
	f.expect(400, "POST", "/api/delay/enable", `{"seconds":0}`)
	requested(f.expect(200, "GET", "/api/delay", ""), "10")
}

func TestPlatformsNeverExposeStreamKeys(t *testing.T) {
	f := newFixture(t)

	body := `{"name":"Test","url":"rtmp://example.invalid/live","streamKey":"` + key + `","enabled":true}`
	created := f.expect(201, "POST", "/api/platforms", body)
	_, id, _ := strings.Cut(created, `"id":"`)
	id, _, _ = strings.Cut(id, `"`)

	for _, path := range []string{"/api/platforms", "/api/status"} {
		response := f.expect(200, "GET", path, "")
		if strings.Contains(response, key) {
			t.Errorf("%s leaks the stream key", path)
		}
		if !strings.Contains(response, `"hasStreamKey":true`) {
			t.Errorf("%s does not report the stored key: %s", path, response)
		}
	}
	if strings.Contains(created, key) {
		t.Error("creation response leaks the stream key")
	}

	saved, err := os.ReadFile(f.path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(saved), key) {
		t.Error("settings file contains the stream key")
	}

	// updating without a key keeps the stored one
	f.expect(200, "PUT", "/api/platforms/"+id, `{"name":"Renamed","url":"rtmp://example.invalid/live","enabled":false}`)
	if got, _ := f.store.Get(id); got != key {
		t.Errorf("key changed to %q", got)
	}

	f.expect(400, "POST", "/api/platforms", `{"name":"x","url":"http://`+key+`"}`)
	f.expect(404, "PUT", "/api/platforms/missing", body)
	f.expect(204, "DELETE", "/api/platforms/"+id, "")
	f.expect(404, "DELETE", "/api/platforms/"+id, "")
	if _, err := f.store.Get(id); err == nil {
		t.Error("stream key not deleted with the platform")
	}
}

func TestStoppingOutputsRequiresConfirmation(t *testing.T) {
	f := newFixture(t)
	f.expect(200, "POST", "/api/outputs/start", "")
	f.expect(400, "POST", "/api/outputs/stop", "")
	f.expect(400, "POST", "/api/outputs/stop", `{"confirm":false}`)
	if !strings.Contains(f.expect(200, "GET", "/api/status", ""), `"outputsRunning":true`) {
		t.Error("outputs stopped without confirmation")
	}
	f.expect(200, "POST", "/api/outputs/stop", `{"confirm":true}`)
}

func TestSettingsAndProtectionRoutes(t *testing.T) {
	f := newFixture(t)

	if got := f.expect(200, "POST", "/api/protection/enable", `{"seconds": 60}`); !strings.Contains(got, `"protection":"arming"`) {
		t.Errorf("protect = %s", got)
	}
	// the window's own token is no exception: nothing ordinary shortens it
	for route, body := range map[string]string{
		"/api/delay/decrease": "", "/api/delay/set": `{"seconds": 30}`, "/api/delay/enable": `{"seconds": 30}`,
		"/api/delay/toggle": "", "/api/delay/disable": "", "/api/protection/enable": `{"seconds": 30}`,
		"/api/commands/delay.set": `{"seconds": 30}`, "/api/commands/delay.decrease": "{}",
	} {
		f.expect(403, "POST", route, body)
	}
	if got := f.expect(200, "GET", "/api/delay", ""); !strings.Contains(got, `"requestedSeconds":60`) || strings.Contains(got, `"protection":"disabled"`) {
		t.Errorf("a refused request changed something: %s", got)
	}
	f.expect(400, "POST", "/api/protection/change", `{"seconds": 30}`)
	if got := f.expect(200, "POST", "/api/protection/change", `{"seconds": 30, "confirm": true}`); !strings.Contains(got, `"requestedSeconds":30`) || strings.Contains(got, `"protection":"disabled"`) {
		t.Errorf("change = %s", got)
	}
	if got := f.expect(200, "POST", "/api/delay/increase", ""); !strings.Contains(got, `"requestedSeconds":60`) {
		t.Errorf("increase = %s", got)
	}
	if got := f.expect(200, "POST", "/api/protection/toggle", ""); !strings.Contains(got, `"protection":"disabled"`) {
		t.Errorf("toggle = %s", got)
	}

	if got := f.expect(200, "PUT", "/api/settings", `{"defaultDelaySeconds": 45}`); !strings.Contains(got, `"defaultDelaySeconds":45`) {
		t.Errorf("settings = %s", got)
	}
	f.expect(400, "PUT", "/api/settings", `{"defaultDelaySeconds": 100000}`)
	f.expect(400, "PUT", "/api/settings", `{"hotkeys": [{"keys": "F6", "action": "format-disk"}]}`)
	f.expect(400, "PUT", "/api/transition", `{"backgroundColor": "red"}`)
	if got := f.expect(200, "POST", "/api/transition/preview", `{"text": "x"}`); !strings.HasPrefix(got, "\x89PNG") {
		t.Error("preview is not a PNG")
	}
	f.expect(404, "POST", "/api/platforms/missing/test", "")
	f.expect(200, "GET", "/api/logs", "")
	f.expect(200, "GET", "/api/autostart", "")
	f.expect(400, "PUT", "/api/autostart", `{"enabled": true}`)
}

func TestProfilingIsOffByDefaultAndNeedsTheToken(t *testing.T) {
	get := func(h http.Handler, token string) int {
		r := httptest.NewRequest("GET", "http://127.0.0.1/debug/pprof/heap", nil)
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}

	off := Handler(nil, "secret-token", nil, Extras{})
	if code := get(off, "secret-token"); code != http.StatusNotFound {
		t.Errorf("profiles served while off: %d", code)
	}
	on := Handler(nil, "secret-token", nil, Extras{Profiling: true})
	if code := get(on, ""); code != http.StatusUnauthorized {
		t.Errorf("without token: %d", code)
	}
	if code := get(on, "secret-token"); code != http.StatusOK {
		t.Errorf("with token: %d", code)
	}
}

func TestOBSInstallReport(t *testing.T) {
	for path, want := range map[string]string{"": `{"found":false,"path":""}`, `C:\obs`: `{"found":true,"path":"C:\\obs"}`} {
		h := Handler(nil, "secret-token", nil, Extras{FindOBS: func() string { return path }})
		r := httptest.NewRequest("GET", "http://127.0.0.1/api/obs/install", nil)
		r.Header.Set("Authorization", "Bearer secret-token")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if got := strings.TrimSpace(w.Body.String()); got != want {
			t.Errorf("%q: %s, want %s", path, got, want)
		}
	}
}

func TestDefaultPreferencesCanBeSavedAgain(t *testing.T) {
	f := newFixture(t)
	var body struct {
		Settings   json.RawMessage `json:"settings"`
		Transition json.RawMessage `json:"transition"`
	}
	if err := json.Unmarshal([]byte(f.expect(200, "GET", "/api/defaults", "")), &body); err != nil {
		t.Fatal(err)
	}
	f.expect(200, "PUT", "/api/settings", string(body.Settings))
	f.expect(200, "PUT", "/api/transition", string(body.Transition))
}

func TestWindowCommandWithoutAWindow(t *testing.T) {
	f := newFixture(t)
	f.expect(http.StatusConflict, "POST", "/api/window/command", `{"action":"navigate","page":"settings"}`)
	f.expect(http.StatusBadRequest, "POST", "/api/window/command", `{"action":"navigate","page":"../x"}`)
	f.expect(http.StatusOK, "POST", "/api/window/ack", `{"id":99}`) // late: harmless
	if code, _ := f.do("POST", "/api/window/command", `{"action":"compact","mode":"on"}`, ""); code != http.StatusUnauthorized {
		t.Errorf("without a token: got %d, want 401", code)
	}
}

func TestCommandCatalogOverTheAPI(t *testing.T) {
	f := newFixture(t)
	body := f.expect(http.StatusOK, "GET", "/api/commands", "")
	for _, id := range []string{"delay.set", "protection.enable", "window.navigate"} {
		if !strings.Contains(body, `"`+id+`"`) {
			t.Errorf("catalog lacks %s: %s", id, body)
		}
	}
	f.expect(http.StatusBadRequest, "POST", "/api/commands/nothing", "")
	f.expect(http.StatusBadRequest, "POST", "/api/commands/delay.set", `{"seconds":-5}`)
	f.expect(http.StatusBadRequest, "POST", "/api/commands/delay.toggle", `{"extra":1}`)
	if code, _ := f.do("POST", "/api/commands/delay.toggle", "", ""); code != http.StatusUnauthorized {
		t.Errorf("without a token: got %d, want 401", code)
	}
}

func TestTokenDoesNotGrantProtectionRemoval(t *testing.T) {
	f := newFixture(t)
	for _, id := range []string{"protection.disable", "protection.toggle", "delay.live"} {
		f.expect(http.StatusForbidden, "POST", "/api/commands/"+id, "")
	}
	f.expect(http.StatusOK, "POST", "/api/commands/delay.toggle", "") // ordinary commands still work
}

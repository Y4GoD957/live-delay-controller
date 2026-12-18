// Package api exposes the local HTTP control API. See docs/api.md.
package api

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/Y4GoD957/live-delay-controller/internal/config"
	"github.com/Y4GoD957/live-delay-controller/internal/control"
	"github.com/Y4GoD957/live-delay-controller/internal/diagnostics"
	"github.com/Y4GoD957/live-delay-controller/internal/logring"
	"github.com/Y4GoD957/live-delay-controller/internal/output"
	"github.com/Y4GoD957/live-delay-controller/internal/update"
)

const maxBody = 16 << 10

type server struct {
	control *control.Controller
	token   string
	extras  Extras
	grants  *Grants
	pairs   pairings
}

// Autostart turns starting with the operating system on and off.
type Autostart interface {
	Enabled() (bool, error)
	Set(bool) error
}

// Extras are the parts of the API provided by the application around the
// pipeline. Any of them may be left empty.
type Extras struct {
	Version string
	Logs    func() []logring.Entry
	// Log receives the audit trail of what was asked to change; nil records none.
	Log *slog.Logger
	// Quit asks the application to exit; it confirms with the user first when
	// that would cut a broadcast.
	Quit func()
	// FindOBS returns where OBS Studio is installed, or "".
	FindOBS   func() string
	Autostart Autostart
	// StreamDeck installs the bundled plugin; nil where there is none.
	StreamDeck StreamDeck
	Updates    *update.Updater
	Diagnose   func() Diagnosis
	// Grants holds the credentials of integrations. Left empty, there are none.
	Grants *Grants
	// Profiling serves Go profiles under /debug/pprof, behind the token. For
	// development; off unless asked for.
	Profiling bool
}

// StreamDeck is the plugin that ships with the application.
type StreamDeck interface {
	Bundled() bool
	SoftwareInstalled() bool
	Install() error
}

// Diagnosis is the result of the checks and a report safe to share.
type Diagnosis struct {
	Checks []diagnostics.Check `json:"checks"`
	Report string              `json:"report"`
}

// Handler serves the API and, if ui is not nil, the static interface.
// Every /api route except health requires the bearer token.
func Handler(c *control.Controller, token string, ui fs.FS, extras Extras) http.Handler {
	if extras.Grants == nil {
		extras.Grants = &Grants{}
	}
	s := &server{control: c, token: token, extras: extras, grants: extras.Grants}

	api := http.NewServeMux()
	api.HandleFunc("GET /api/status", s.get(func() any { return c.Status() }))
	api.HandleFunc("GET /api/window/status", s.get(func() any {
		// the window's own poll: the only reader that is handed a command
		st := c.Status()
		st.Window = c.TakeWindowCommand()
		return st
	}))
	api.HandleFunc("GET /api/delay", s.get(func() any { return c.Delay() }))
	api.HandleFunc("GET /api/buffer/status", s.get(func() any { return c.Buffer() }))
	api.HandleFunc("GET /api/platforms", s.get(func() any { return c.PlatformStatuses() }))
	api.HandleFunc("GET /api/metrics", s.get(func() any { return c.Metrics() }))
	api.HandleFunc("POST /api/delay/enable", s.enable)
	api.HandleFunc("POST /api/delay/set", s.set)
	api.HandleFunc("POST /api/delay/disable", s.disable)
	api.HandleFunc("POST /api/delay/toggle", s.delayAction(c.Toggle))
	api.HandleFunc("POST /api/protection/enable", s.protect)
	api.HandleFunc("POST /api/protection/disable", s.delayAction(c.Unprotect))
	api.HandleFunc("POST /api/protection/change", s.changeProtection)
	api.HandleFunc("POST /api/protection/toggle", s.delayAction(c.ToggleProtection))
	api.HandleFunc("GET /api/commands", s.get(func() any {
		return map[string]any{"version": control.CommandsVersion, "commands": c.Commands()}
	}))
	api.HandleFunc("POST /api/commands/{id}", s.runCommand)
	api.HandleFunc("GET /api/integrations", s.listIntegrations)
	api.HandleFunc("POST /api/integrations", s.createIntegration)
	api.HandleFunc("POST /api/integrations/{id}/rotate", s.rotateIntegration)
	api.HandleFunc("DELETE /api/integrations/{id}", s.revokeIntegration)
	s.customRoutes(api)
	api.HandleFunc("GET /api/pairing", s.listPairings)
	api.HandleFunc("POST /api/pairing/{id}/approve", s.approvePairing)
	api.HandleFunc("DELETE /api/pairing/{id}", s.refusePairing)
	api.HandleFunc("POST /api/window/command", s.windowCommand)
	api.HandleFunc("POST /api/window/ack", s.windowAck)
	api.HandleFunc("POST /api/app/quit", func(w http.ResponseWriter, _ *http.Request) {
		if extras.Quit == nil {
			writeError(w, http.StatusBadRequest, "quitting is not supported here")
			return
		}
		// answered first: the confirmation may wait for the user
		go extras.Quit()
		w.WriteHeader(http.StatusAccepted)
	})
	api.HandleFunc("GET /api/defaults", s.get(func() any { return control.DefaultPreferences() }))
	api.HandleFunc("GET /api/transition", s.editable(func() (any, any) { t := c.Transition(); return t, t }))
	api.HandleFunc("PUT /api/transition", s.setTransition)
	api.HandleFunc("POST /api/transition/preview", s.previewTransition)
	// the shared commands, so the configured step means the same everywhere
	api.HandleFunc("POST /api/delay/increase", s.delayAction(func() error { return c.Execute("delay.increase", nil) }))
	api.HandleFunc("POST /api/delay/decrease", s.delayAction(func() error { return c.Execute("delay.decrease", nil) }))
	api.HandleFunc("GET /api/settings", s.editable(func() (any, any) { v := c.Settings(); return v, v }))
	api.HandleFunc("PUT /api/settings", s.setSettings)
	api.HandleFunc("GET /api/hotkeys/problems", s.get(func() any { return c.HotkeyProblems() }))
	api.HandleFunc("GET /api/hotkeys/test", s.get(func() any { return c.HotkeyTest() }))
	api.HandleFunc("PUT /api/hotkeys/test", s.setHotkeyTest)
	api.HandleFunc("PUT /api/hotkeys/capture", s.setHotkeyCapture)
	api.HandleFunc("GET /api/about", s.get(func() any { return map[string]string{"version": extras.Version} }))
	s.updateRoutes(api)
	if extras.Diagnose != nil {
		api.HandleFunc("GET /api/diagnostics", s.get(func() any { return extras.Diagnose() }))
	}
	api.HandleFunc("GET /api/backup", s.exportSettings)
	api.HandleFunc("POST /api/backup", s.importSettings)
	api.HandleFunc("GET /api/logs", s.get(func() any {
		if extras.Logs == nil {
			return []logring.Entry{}
		}
		return extras.Logs()
	}))
	api.HandleFunc("GET /api/autostart", s.autostart)
	api.HandleFunc("PUT /api/autostart", s.setAutostart)
	api.HandleFunc("POST /api/platforms/{id}/test", s.testPlatform)
	api.HandleFunc("GET /api/streamdeck", s.streamDeck)
	api.HandleFunc("POST /api/streamdeck/install", s.installStreamDeck)
	api.HandleFunc("GET /api/streamerbot", s.editable(func() (any, any) { v := c.Streamerbot(); return v, v.Streamerbot }))
	api.HandleFunc("PUT /api/streamerbot", s.setStreamerbot)
	api.HandleFunc("GET /api/obs", s.editable(func() (any, any) { v := c.OBS(); return v, v.OBS }))
	api.HandleFunc("PUT /api/obs", s.setOBS)
	api.HandleFunc("GET /api/obs/install", s.get(func() any {
		path := ""
		if extras.FindOBS != nil {
			path = extras.FindOBS()
		}
		return map[string]any{"found": path != "", "path": path}
	}))
	api.HandleFunc("POST /api/platforms", s.createPlatform)
	api.HandleFunc("PUT /api/platforms/{id}", s.updatePlatform)
	api.HandleFunc("DELETE /api/platforms/{id}", s.deletePlatform)
	api.HandleFunc("POST /api/outputs/start", s.startOutputs)
	api.HandleFunc("POST /api/outputs/stop", s.stopOutputs)
	api.HandleFunc("POST /api/outputs/hold", s.holdOutputs)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.get(func() any { return map[string]string{"status": "ok"} }))
	// asking to pair needs no credential: it grants nothing until the user
	// approves it in the window
	mux.HandleFunc("POST /api/pair", s.requestPairing)
	mux.HandleFunc("GET /api/pair/{id}", s.collectPairing)
	mux.Handle("/api/", s.authenticated(api))
	if extras.Profiling {
		mux.Handle("/debug/pprof/", s.authenticated(profiles()))
	} else {
		// otherwise the interface file server would answer for these paths
		mux.Handle("/debug/", http.NotFoundHandler())
	}
	if ui != nil {
		mux.Handle("/", http.FileServerFS(ui))
	}
	return secured(mux)
}

// secured rejects requests addressed to another host name, which blocks DNS
// rebinding from web pages, and sets browser hardening headers.
func secured(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		if ip := net.ParseIP(strings.Trim(host, "[]")); host != "localhost" && (ip == nil || !ip.IsLoopback()) {
			writeError(w, http.StatusForbidden, "this API only answers to localhost")
			return
		}

		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' blob:; frame-ancestors 'none'; form-action 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func (s *server) authenticated(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if ok && subtle.ConstantTimeCompare([]byte(token), []byte(s.token)) == 1 {
			// the interface's own credential
			s.audit(w, r, []any{"by", "window"}, reportRevision(s.control.SettingsRevision, next))
			return
		}
		if ok {
			if g := s.grants.find(token); g != nil {
				s.audit(w, r, []any{"by", "integration", "kind", g.Type, "credential", g.ID},
					http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { s.scoped(w, r, g, next) }))
				return
			}
		}
		s.audit(w, r, []any{"by", "unknown"}, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			writeError(w, http.StatusUnauthorized, "missing or invalid token")
		}))
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	// the client is gone if this fails; there is nothing left to do
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func fail(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, control.ErrForbidden):
		writeError(w, http.StatusForbidden, err.Error())
	case errors.Is(err, control.ErrNoWindow):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, control.ErrWindowUnconfirmed):
		writeError(w, http.StatusGatewayTimeout, err.Error())
	case errors.Is(err, control.ErrShuttingDown):
		writeError(w, http.StatusServiceUnavailable, err.Error())
	case errors.Is(err, control.ErrStale):
		writeError(w, http.StatusPreconditionFailed, err.Error())
	case errors.Is(err, control.ErrInvalid):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, output.ErrNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	default:
		writeError(w, http.StatusInternalServerError, err.Error())
	}
}

// decode reads a JSON body. An empty body leaves v unchanged. Parse errors are
// reported without quoting the input, which may contain a stream key.
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil && !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return false
	}
	return true
}

func (s *server) get(value func() any) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, http.StatusOK, value()) }
}

func (s *server) delayAction(action func() error) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		if err := action(); err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, s.control.Delay())
	}
}

type delayBody struct {
	Seconds *float64 `json:"seconds"`
}

func (b delayBody) duration() time.Duration {
	// bound before converting so huge values cannot overflow into range
	seconds := min(max(*b.Seconds, -1), 1e6)
	return time.Duration(seconds * float64(time.Second))
}

func (s *server) enable(w http.ResponseWriter, r *http.Request) {
	var body delayBody
	if !decode(w, r, &body) {
		return
	}
	var d time.Duration // zero selects the configured default
	if body.Seconds != nil {
		if *body.Seconds <= 0 {
			writeError(w, http.StatusBadRequest, "seconds must be positive")
			return
		}
		d = body.duration()
	}
	s.delayAction(func() error { return s.control.Enable(d) })(w, r)
}

func (s *server) set(w http.ResponseWriter, r *http.Request) {
	var body delayBody
	if !decode(w, r, &body) {
		return
	}
	if body.Seconds == nil {
		writeError(w, http.StatusBadRequest, "seconds is required")
		return
	}
	s.delayAction(func() error { return s.control.SetDelay(body.duration()) })(w, r)
}

// disable returns to live. While protection is on it is refused, unless the
// request says it means to remove protection as well.
func (s *server) disable(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Confirm bool `json:"confirm"`
	}
	if !decode(w, r, &body) {
		return
	}
	action := s.control.Disable
	if body.Confirm {
		action = s.control.GoLive
	}
	s.delayAction(action)(w, r)
}

// changeProtection lowers or raises what protection holds. It is asked for by
// name and confirmed, unlike an ordinary change of delay.
func (s *server) changeProtection(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Seconds *float64 `json:"seconds"`
		Confirm bool     `json:"confirm"`
	}
	if !decode(w, r, &body) {
		return
	}
	if body.Seconds == nil || *body.Seconds <= 0 || !body.Confirm {
		writeError(w, http.StatusBadRequest, `a positive "seconds" and "confirm": true are required`)
		return
	}
	d := delayBody{Seconds: body.Seconds}.duration()
	s.delayAction(func() error { return s.control.ChangeProtection(d) })(w, r)
}

func (s *server) protect(w http.ResponseWriter, r *http.Request) {
	var body delayBody
	if !decode(w, r, &body) {
		return
	}
	var d time.Duration // zero keeps the current delay or the configured one
	if body.Seconds != nil {
		if *body.Seconds <= 0 {
			writeError(w, http.StatusBadRequest, "seconds must be positive")
			return
		}
		d = body.duration()
	}
	s.delayAction(func() error { return s.control.Protect(d) })(w, r)
}

func (s *server) setTransition(w http.ResponseWriter, r *http.Request) {
	base, ok := precondition(w, r)
	if !ok {
		return
	}
	t := s.control.Transition()
	if !decode(w, r, &t) {
		return
	}
	if err := s.control.SetTransition(t, base); err != nil {
		fail(w, err)
		return
	}
	writeEditable(w, t, t)
}

func (s *server) previewTransition(w http.ResponseWriter, r *http.Request) {
	t := s.control.Transition()
	if !decode(w, r, &t) {
		return
	}
	image, err := s.control.TransitionPreview(t)
	if err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	// the client is gone if this fails; there is nothing left to do
	_, _ = w.Write(image)
}

func (s *server) setSettings(w http.ResponseWriter, r *http.Request) {
	base, ok := precondition(w, r)
	if !ok {
		return
	}
	settings := s.control.Settings() // omitted fields keep their value
	// decoding into the current lists would leave fields of their elements, such
	// as a confirmation, behind in the new ones
	current := settings
	settings.Hotkeys, settings.PresetList, settings.Presets, settings.Themes, settings.Chat.Colors = nil, nil, nil, nil, nil
	if !decode(w, r, &settings) {
		return
	}
	if settings.Hotkeys == nil {
		settings.Hotkeys = current.Hotkeys
	}
	if settings.PresetList == nil && settings.Presets == nil {
		settings.PresetList = current.PresetList
	}
	if settings.Presets == nil {
		settings.Presets = current.Presets
	}
	if settings.Themes == nil {
		settings.Themes = current.Themes
	}
	if settings.Chat.Colors == nil {
		settings.Chat.Colors = current.Chat.Colors
	}
	if err := s.control.SetSettings(settings, base); err != nil {
		fail(w, err)
		return
	}
	saved := s.control.Settings()
	writeEditable(w, saved, saved)
}

func (s *server) streamDeck(w http.ResponseWriter, _ *http.Request) {
	d := s.extras.StreamDeck
	writeJSON(w, http.StatusOK, map[string]bool{
		"bundled": d != nil && d.Bundled(), "softwareInstalled": d != nil && d.SoftwareInstalled(),
	})
}

func (s *server) installStreamDeck(w http.ResponseWriter, _ *http.Request) {
	if s.extras.StreamDeck == nil {
		writeError(w, http.StatusNotFound, "the plugin is not available here")
		return
	}
	if err := s.extras.StreamDeck.Install(); err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) setStreamerbot(w http.ResponseWriter, r *http.Request) {
	base, ok := precondition(w, r)
	if !ok {
		return
	}
	settings := s.control.Streamerbot() // omitted fields keep their value
	scopes := settings.Scopes
	settings.Scopes = nil // decoding must not write into the stored slice
	if !decode(w, r, &settings) {
		return
	}
	if settings.Scopes == nil {
		settings.Scopes = scopes
	}
	if err := s.control.SetStreamerbot(settings, base); err != nil {
		fail(w, err)
		return
	}
	saved := s.control.Streamerbot()
	writeEditable(w, saved, saved.Streamerbot)
}

func (s *server) setOBS(w http.ResponseWriter, r *http.Request) {
	base, ok := precondition(w, r)
	if !ok {
		return
	}
	settings := s.control.OBS() // omitted fields keep their value
	if !decode(w, r, &settings) {
		return
	}
	if err := s.control.SetOBS(settings, base); err != nil {
		fail(w, err)
		return
	}
	saved := s.control.OBS()
	writeEditable(w, saved, saved.OBS)
}

type autostartBody struct {
	Supported bool `json:"supported"`
	Enabled   bool `json:"enabled"`
}

func (s *server) autostart(w http.ResponseWriter, _ *http.Request) {
	if s.extras.Autostart == nil {
		writeJSON(w, http.StatusOK, autostartBody{})
		return
	}
	enabled, err := s.extras.Autostart.Enabled()
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, autostartBody{Supported: true, Enabled: enabled})
}

func (s *server) setHotkeyCapture(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Capturing bool `json:"capturing"`
	}
	if !decode(w, r, &body) {
		return
	}
	s.control.SetHotkeyCapture(body.Capturing)
	// a combination already registered reaches the engine and not the window
	writeJSON(w, http.StatusOK, map[string]string{"pressed": s.control.TakeRecordedPress()})
}

func (s *server) setHotkeyTest(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Enabled bool `json:"enabled"`
	}
	if !decode(w, r, &body) {
		return
	}
	s.control.SetHotkeyTest(body.Enabled)
	writeJSON(w, http.StatusOK, s.control.HotkeyTest())
}

func (s *server) setAutostart(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Enabled bool `json:"enabled"`
	}
	if !decode(w, r, &body) {
		return
	}
	if s.extras.Autostart == nil {
		writeError(w, http.StatusBadRequest, "starting with the system is not supported here")
		return
	}
	if err := s.extras.Autostart.Set(body.Enabled); err != nil {
		fail(w, err)
		return
	}
	s.autostart(w, r)
}

func (s *server) testPlatform(w http.ResponseWriter, r *http.Request) {
	elapsed, err := s.control.TestPlatform(r.Context(), r.PathValue("id"))
	switch {
	case errors.Is(err, output.ErrNotFound):
		fail(w, err)
	case err != nil:
		writeJSON(w, http.StatusOK, map[string]any{"reachable": false, "error": err.Error()})
	default:
		writeJSON(w, http.StatusOK, map[string]any{"reachable": true, "milliseconds": elapsed.Milliseconds()})
	}
}

func (s *server) createPlatform(w http.ResponseWriter, r *http.Request) {
	var in control.PlatformInput
	if !decode(w, r, &in) {
		return
	}
	p, err := s.control.AddPlatform(in)
	s.platformResult(w, http.StatusCreated, p, err)
}

func (s *server) updatePlatform(w http.ResponseWriter, r *http.Request) {
	base, ok := precondition(w, r)
	if !ok {
		return
	}
	var in control.PlatformInput
	if !decode(w, r, &in) {
		return
	}
	p, err := s.control.UpdatePlatform(r.PathValue("id"), in, base)
	s.platformResult(w, http.StatusOK, p, err)
}

func (s *server) platformResult(w http.ResponseWriter, status int, p config.Platform, err error) {
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, status, p)
}

func (s *server) deletePlatform(w http.ResponseWriter, r *http.Request) {
	if err := s.control.RemovePlatform(r.PathValue("id")); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) startOutputs(w http.ResponseWriter, _ *http.Request) {
	s.control.StartOutputs()
	writeJSON(w, http.StatusOK, map[string]bool{"running": true})
}

func (s *server) holdOutputs(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Hold bool `json:"hold"`
	}
	if !decode(w, r, &body) {
		return
	}
	if err := s.control.HoldOutputs(body.Hold); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"held": body.Hold})
}

// stopOutputs ends the broadcast on every platform, so it demands confirmation.
func (s *server) stopOutputs(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Confirm bool `json:"confirm"`
	}
	if !decode(w, r, &body) {
		return
	}
	if !body.Confirm {
		writeError(w, http.StatusBadRequest, `stopping ends the broadcast: send {"confirm": true}`)
		return
	}
	s.control.StopOutputs()
	writeJSON(w, http.StatusOK, map[string]bool{"running": false})
}

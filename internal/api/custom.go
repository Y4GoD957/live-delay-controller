package api

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/Y4GoD957/live-delay-controller/internal/chat"
	"github.com/Y4GoD957/live-delay-controller/internal/control"
)

// maxWait is how long a state request waits for a change. It stays below the
// server's write timeout.
const maxWait = 10 * time.Second

func (s *server) customRoutes(api *http.ServeMux) {
	c := s.control
	api.HandleFunc("GET /api/presets", s.get(func() any { return map[string]any{"presets": c.Presets()} }))
	api.HandleFunc("POST /api/hotkeys/profiles", s.profiles)
	api.HandleFunc("POST /api/hotkeys/run", s.runAppShortcut)
	api.HandleFunc("GET /api/integration/state", s.integrationState)
	api.HandleFunc("GET /api/chat", s.chatFeed)
	api.HandleFunc("POST /api/chat/messages", s.chatPublish)
	api.HandleFunc("POST /api/chat/simulate", func(w http.ResponseWriter, _ *http.Request) {
		s.chatResult(w, c.Chat().Simulate(time.Now()))
	})
	api.HandleFunc("DELETE /api/chat", func(w http.ResponseWriter, _ *http.Request) {
		c.Chat().Clear()
		w.WriteHeader(http.StatusNoContent)
	})
}

func (s *server) profiles(w http.ResponseWriter, r *http.Request) {
	var body control.ProfileRequest
	if !decode(w, r, &body) {
		return
	}
	settings, err := s.control.Profiles(body)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

// runAppShortcut is the window reporting an application-only shortcut.
func (s *server) runAppShortcut(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Keys string `json:"keys"`
	}
	if !decode(w, r, &body) {
		return
	}
	if err := s.control.RunAppShortcut(body.Keys); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.control.Delay())
}

// integrationState answers at once, or, with ?since=<revision>, when the state
// is no longer that one. Control surfaces follow the engine with it.
func (s *server) integrationState(w http.ResponseWriter, r *http.Request) {
	since := r.URL.Query().Get("since")
	deadline := time.NewTimer(maxWait)
	defer deadline.Stop()
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	for {
		state, revision := s.control.State()
		done := revision != since || s.control.ShuttingDown()
		if !done {
			select {
			case <-tick.C:
				continue
			case <-r.Context().Done():
				return
			case <-deadline.C:
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"revision": revision, "appVersion": s.extras.Version, "state": state})
		return
	}
}

func (s *server) chatFeed(w http.ResponseWriter, r *http.Request) {
	after, _ := strconv.ParseUint(r.URL.Query().Get("after"), 10, 64) // empty means everything
	writeJSON(w, http.StatusOK, s.control.Chat().Since(after))
}

// chatPublish takes a message from a source the user authorized.
func (s *server) chatPublish(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Platform string `json:"platform"`
		Author   string `json:"author"`
		Text     string `json:"text"`
	}
	if !decode(w, r, &body) {
		return
	}
	s.chatResult(w, s.control.Chat().Publish(chat.Message{Platform: body.Platform, Author: body.Author, Text: body.Text}, time.Now()))
}

func (s *server) chatResult(w http.ResponseWriter, err error) {
	switch {
	case err == nil:
		w.WriteHeader(http.StatusAccepted)
	case errors.Is(err, chat.ErrDisabled):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, chat.ErrTooFast):
		writeError(w, http.StatusTooManyRequests, err.Error())
	default:
		writeError(w, http.StatusBadRequest, err.Error())
	}
}

package api

import (
	"errors"
	"net/http"

	"github.com/Y4GoD957/live-delay-controller/internal/update"
)

// updateRoutes serve the graphical updater. Every action is started by the user
// and the state is read back with GET.
func (s *server) updateRoutes(api *http.ServeMux) {
	u := s.extras.Updates
	if u == nil {
		return
	}
	api.HandleFunc("GET /api/update", s.get(func() any { return u.State() }))
	api.HandleFunc("POST /api/update/check", func(w http.ResponseWriter, r *http.Request) {
		// the failure, if any, is part of the state the client shows
		if err := u.Check(r.Context(), s.control.Settings().Updates.Channel); errors.Is(err, update.ErrUnsupported) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, u.State())
	})
	api.HandleFunc("POST /api/update/download", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, u, u.DownloadInBackground())
	})
	api.HandleFunc("POST /api/update/install", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, u, u.Install())
	})
}

// reply answers an action with the new state, or with why it was refused.
func reply(w http.ResponseWriter, u *update.Updater, err error) {
	status := http.StatusInternalServerError
	switch {
	case err == nil:
		writeJSON(w, http.StatusAccepted, u.State())
		return
	case errors.Is(err, update.ErrBusy), errors.Is(err, update.ErrNotReady):
		status = http.StatusConflict
	case errors.Is(err, update.ErrUnsupported):
		status = http.StatusBadRequest
	}
	writeError(w, status, errorCode(err))
}

// errorCode is the name of an updater error, which the interface translates.
func errorCode(err error) string {
	for _, known := range []error{update.ErrBusy, update.ErrNotReady, update.ErrUnsupported, update.ErrChecksum, update.ErrDisk} {
		if errors.Is(err, known) {
			return known.Error()
		}
	}
	return err.Error()
}

package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/Y4GoD957/live-delay-controller/internal/control"
)

// maxBackup is larger than other bodies: a settings file has every destination
// and scene rule.
const maxBackup = 256 << 10

func (s *server) exportSettings(w http.ResponseWriter, _ *http.Request) {
	b, err := s.control.Export()
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, b)
}

func (s *server) importSettings(w http.ResponseWriter, r *http.Request) {
	var b control.Backup
	// unknown fields are refused, so a file with keys added by hand is noticed
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBackup))
	d.DisallowUnknownFields()
	if err := d.Decode(&b); err != nil {
		writeError(w, http.StatusBadRequest, "this is not a settings file of Live Delay Controller")
		return
	}
	result, err := s.control.Import(b)
	switch {
	case errors.Is(err, control.ErrBusy):
		writeError(w, http.StatusConflict, "busy")
	case err != nil:
		fail(w, err)
	default:
		writeJSON(w, http.StatusOK, result)
	}
}

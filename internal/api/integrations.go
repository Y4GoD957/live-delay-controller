package api

import (
	"errors"
	"net/http"
	"slices"

	"github.com/Y4GoD957/live-delay-controller/internal/control"
)

// These routes manage integration credentials. They are reached only with the
// interface's own token: a credential is never offered a route that lists,
// creates, rotates or revokes credentials (see scoped), so an integration cannot
// widen its own access or issue itself another one.

type integrationRequest struct {
	Name   string   `json:"name"`
	Type   string   `json:"type"`
	Scopes []string `json:"scopes"`
	// ConfirmSensitive is the user's explicit yes to the sensitive scope, given on
	// the screen that asked for it. Without it that scope is refused.
	ConfirmSensitive bool `json:"confirmSensitive"`
}

func (s *server) listIntegrations(w http.ResponseWriter, _ *http.Request) {
	body := map[string]any{"integrations": s.grants.List(), "scopes": allScopes, "types": integrationTypes}
	if err := s.grants.LoadErr; err != nil {
		body["problem"] = err.Error()
	}
	writeJSON(w, http.StatusOK, body)
}

func (s *server) createIntegration(w http.ResponseWriter, r *http.Request) {
	var req integrationRequest
	if !decode(w, r, &req) {
		return
	}
	if slices.Contains(req.Scopes, ScopeSensitive) && !req.ConfirmSensitive {
		writeError(w, http.StatusBadRequest, "the sensitive scope needs the user's explicit confirmation")
		return
	}
	id, token, err := s.grants.Issue(req.Name, req.Type, req.Scopes)
	if err != nil {
		fail(w, errors.Join(control.ErrInvalid, err))
		return
	}
	// the only time the token is shown
	writeJSON(w, http.StatusCreated, map[string]string{"id": id, "token": token})
}

func (s *server) rotateIntegration(w http.ResponseWriter, r *http.Request) {
	token, err := s.grants.Rotate(r.PathValue("id"))
	switch {
	case errors.Is(err, errNoGrant):
		writeError(w, http.StatusNotFound, err.Error())
	case err != nil:
		writeError(w, http.StatusInternalServerError, err.Error())
	default:
		writeJSON(w, http.StatusOK, map[string]string{"id": r.PathValue("id"), "token": token})
	}
}

func (s *server) revokeIntegration(w http.ResponseWriter, r *http.Request) {
	ok, err := s.grants.Revoke(r.PathValue("id"))
	switch {
	case err != nil:
		writeError(w, http.StatusInternalServerError, err.Error())
	case !ok:
		writeError(w, http.StatusNotFound, errNoGrant.Error())
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

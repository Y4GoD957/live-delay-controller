package api

import (
	"net/http"

	"github.com/Y4GoD957/live-delay-controller/internal/control"
)

// windowCommand sends a command to the open window and answers once the window
// has carried it out. It answers 409 when no window did.
func (s *server) windowCommand(w http.ResponseWriter, r *http.Request) {
	var cmd control.WindowCommand
	if !decode(w, r, &cmd) {
		return
	}
	cmd.ID = 0
	if err := s.control.SendWindow(cmd); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"done": true})
}

type windowAckBody struct {
	ID uint64 `json:"id"`
}

// windowAck is the window's answer to a command it has carried out.
func (s *server) windowAck(w http.ResponseWriter, r *http.Request) {
	var body windowAckBody
	if !decode(w, r, &body) {
		return
	}
	s.control.AckWindow(body.ID)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// runCommand executes a catalog command with the same handlers as the
// interface. The body holds the command's parameters, if it has any.
func (s *server) runCommand(w http.ResponseWriter, r *http.Request) {
	var args control.Args
	if !decode(w, r, &args) {
		return
	}
	if err := s.control.ExecuteExternal(r.PathValue("id"), args); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.control.Delay())
}

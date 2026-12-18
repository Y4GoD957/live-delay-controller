package api

import (
	"net/http"
	"strings"

	"github.com/Y4GoD957/live-delay-controller/internal/control"
)

// revisionWriter adds, to the answer of a write, the revision of the settings
// before and after it, so that the window that asked can tell its own change
// from one made elsewhere.
type revisionWriter struct {
	http.ResponseWriter
	before  string
	current func() string
	sent    bool
}

func (w *revisionWriter) report() {
	if !w.sent {
		w.sent = true
		w.Header().Set("X-Settings-Before", w.before)
		w.Header().Set("X-Settings-After", w.current())
	}
}

func (w *revisionWriter) WriteHeader(status int) {
	w.report()
	w.ResponseWriter.WriteHeader(status)
}

func (w *revisionWriter) Write(b []byte) (int, error) {
	w.report()
	return w.ResponseWriter.Write(b)
}

// Unwrap lets the response controller reach the connection.
func (w *revisionWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func reportRevision(current func() string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			next.ServeHTTP(w, r)
			return
		}
		reporting := &revisionWriter{ResponseWriter: w, before: current(), current: current}
		next.ServeHTTP(reporting, r)
		reporting.report() // a handler that wrote nothing
	})
}

// What can be read, edited and written back is served with its revision, and a
// write names the one it was made from: a write made from older values is
// refused, so that it cannot silently undo a newer change.

// editable serves a value with its revision; versioned is the part a write
// replaces, without what only describes the moment.
func (s *server) editable(read func() (body, versioned any)) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		body, versioned := read()
		writeEditable(w, body, versioned)
	}
}

func writeEditable(w http.ResponseWriter, body, versioned any) {
	w.Header().Set("ETag", `"`+control.Revision(versioned)+`"`)
	writeJSON(w, http.StatusOK, body)
}

// precondition returns the revision a write was made from. A write without one
// is refused: it could not be told from a stale one.
func precondition(w http.ResponseWriter, r *http.Request) (string, bool) {
	base := strings.Trim(r.Header.Get("If-Match"), `"`)
	if base == "" {
		writeError(w, http.StatusPreconditionRequired,
			"send If-Match with the revision of what you read: the ETag of the resource, or the revision of the platform")
		return "", false
	}
	return base, true
}

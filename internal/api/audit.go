package api

import (
	"log/slog"
	"net/http"
	"slices"
)

// Requests the interface repeats while it is open, which change nothing worth
// recording.
var unrecorded = []string{"/api/window/ack", "/api/hotkeys/capture", "/api/chat/messages"}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

// Unwrap lets the response controller reach the connection.
func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

// audit records what was asked to change, by whom and with what outcome. The
// caller is named by the kind and public identifier of its credential; tokens,
// headers, bodies and queries are never recorded.
func (s *server) audit(w http.ResponseWriter, r *http.Request, origin []any, next http.Handler) {
	if s.extras.Log == nil || r.Method == http.MethodGet || slices.Contains(unrecorded, r.URL.Path) {
		next.ServeHTTP(w, r)
		return
	}
	recorded := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
	next.ServeHTTP(recorded, r)

	level, message := slog.LevelInfo, "request"
	if recorded.status >= 400 {
		level, message = slog.LevelWarn, "request refused"
	}
	path := r.URL.Path
	if len(path) > 100 {
		path = path[:100]
	}
	s.extras.Log.Log(r.Context(), level, message,
		append([]any{"method", r.Method, "path", path, "status", recorded.status}, origin...)...)
}

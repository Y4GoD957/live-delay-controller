package api

import "net/http"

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

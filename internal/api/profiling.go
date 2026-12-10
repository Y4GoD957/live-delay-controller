package api

import (
	"net/http"
	"net/http/pprof"
)

// profiles serves the runtime profiles. Profiles hold call stacks and sizes,
// not the contents of memory. The command line endpoint is left out. CPU and
// trace durations are bounded by the server write timeout.
func profiles() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("GET /debug/pprof/trace", pprof.Trace)
	for _, name := range []string{"heap", "allocs", "goroutine", "mutex", "block", "threadcreate"} {
		mux.Handle("GET /debug/pprof/"+name, pprof.Handler(name))
	}
	return mux
}

package handler

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/greyw0rks/realm/realmapp"
)

var runtime struct {
	sync.Mutex
	handler http.Handler
}

func load(ctx context.Context) (http.Handler, error) {
	runtime.Lock()
	defer runtime.Unlock()
	if runtime.handler == nil {
		start, stop := context.WithTimeout(ctx, 12*time.Second)
		defer stop()
		app, _, err := realmapp.Open(start)
		if err != nil {
			return nil, err
		}
		runtime.handler = http.TimeoutHandler(app.Handler(), 45*time.Second, "request timed out")
	}
	return runtime.handler, nil
}

// Handler serves the Go API in a Vercel function. Convex schedules worker ticks.
func Handler(w http.ResponseWriter, r *http.Request) {
	handle, err := load(r.Context())
	if err != nil {
		slog.Error("Realm startup failed", "error", err)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"error":"Realm service is starting"}`))
		return
	}
	if route := r.URL.Query().Get("__realm_route"); route != "" {
		r = r.Clone(r.Context())
		r.URL.Path = "/api/" + strings.TrimPrefix(route, "/")
		r.URL.RawPath = ""
	}
	handle.ServeHTTP(w, r)
}

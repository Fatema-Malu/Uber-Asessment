// Package httpapi exposes the JSON API and serves the built frontend.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/Fatema-Malu/Uber-Asessment/internal/engine"
)

// Recommender is implemented by *engine.Service.
type Recommender interface {
	Recommend(ctx context.Context, scenario string) (engine.Recommendation, error)
}

type Pinger interface {
	Ping(ctx context.Context) error
}

// New builds the router. static may be nil (API only).
func New(rec Recommender, db Pinger, static fs.FS, log *slog.Logger) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/recommendation", func(w http.ResponseWriter, r *http.Request) {
		scenario := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("simulate")))
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		out, err := rec.Recommend(ctx, scenario)
		if err != nil {
			status := http.StatusInternalServerError
			if errors.Is(err, engine.ErrUnknownScenario) {
				status = http.StatusBadRequest
			}
			log.Error("recommendation failed", "err", err)
			writeJSON(w, status, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, out)
	})

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		if err := db.Ping(ctx); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "db unavailable"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	if static != nil {
		mux.Handle("GET /", spa(static))
	}
	return logRequests(log, mux)
}

// spa serves built assets and falls back to index.html for client routes.
func spa(static fs.FS) http.Handler {
	files := http.FileServer(http.FS(static))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/")
		if p != "" {
			if _, err := fs.Stat(static, p); errors.Is(err, fs.ErrNotExist) {
				r = r.Clone(r.Context())
				r.URL.Path = "/"
			}
		}
		files.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func logRequests(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		if strings.HasPrefix(r.URL.Path, "/api") {
			log.Info("request", "method", r.Method, "path", r.URL.Path, "query", r.URL.RawQuery, "took", time.Since(start).Round(time.Millisecond))
		}
	})
}

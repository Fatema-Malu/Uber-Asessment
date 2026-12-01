// Command server runs the Operations Control Room: it migrates and seeds
// Postgres if needed, then serves the JSON API and the embedded frontend.
//
//	go run ./cmd/server          (reads DATABASE_URL from the environment or ./.env)
package main

import (
	"bufio"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata" // embed the tz database so America/Chicago works on any OS

	"github.com/Fatema-Malu/Uber-Asessment/internal/db"
	"github.com/Fatema-Malu/Uber-Asessment/internal/engine"
	"github.com/Fatema-Malu/Uber-Asessment/internal/httpapi"
	"github.com/Fatema-Malu/Uber-Asessment/internal/store"
	"github.com/Fatema-Malu/Uber-Asessment/internal/weather"
	"github.com/Fatema-Malu/Uber-Asessment/web"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stdout, nil))
	loadDotEnv(".env", log)

	if err := run(log); err != nil {
		log.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	loc, err := time.LoadLocation("America/Chicago")
	if err != nil {
		return err
	}

	pool, err := db.Connect(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer pool.Close()

	if err := db.Migrate(ctx, pool); err != nil {
		return err
	}
	dataDir := envOr("DATA_DIR", "data")
	if err := db.SeedIfEmpty(ctx, pool, dataDir, log); err != nil {
		return err
	}

	svc := engine.NewService(store.New(pool), weather.NewClient(loc), loc, engine.DefaultConfig(), log)

	static, err := web.Dist()
	if err != nil {
		return err
	}
	addr := ":" + envOr("PORT", "8080")
	srv := &http.Server{
		Addr:              addr,
		Handler:           httpapi.New(svc, pool, static, log),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	log.Info("listening", "url", "http://localhost"+addr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// loadDotEnv sets KEY=VALUE pairs from a .env file without overriding real env vars.
// Tiny on purpose: avoids a dependency for a two-variable config.
func loadDotEnv(path string, log *slog.Logger) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k, v = strings.TrimSpace(k), strings.Trim(strings.TrimSpace(v), `"'`)
		if _, exists := os.LookupEnv(k); !exists {
			os.Setenv(k, v)
		}
	}
	log.Info("loaded .env")
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

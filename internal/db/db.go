// Package db owns the Postgres connection, schema migrations and seeding.
package db

import (
	"compress/gzip"
	"context"
	"embed"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// Connect opens a pool and verifies the connection.
func Connect(ctx context.Context, url string) (*pgxpool.Pool, error) {
	if url == "" {
		return nil, errors.New("DATABASE_URL is not set (copy .env.example to .env)")
	}
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("parse DATABASE_URL: %w", err)
	}
	cfg.MaxConns = 8
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	pctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if err := pool.Ping(pctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return pool, nil
}

// Execer is satisfied by *pgxpool.Pool and pgx.Tx.
type Execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// Migrate applies every embedded migration in filename order. Migrations are
// written to be idempotent, so no version table is needed for this small app.
func Migrate(ctx context.Context, db Execer) error {
	files, err := fs.Glob(migrationsFS, "migrations/*.sql")
	if err != nil {
		return err
	}
	sort.Strings(files)
	for _, f := range files {
		sqlBytes, err := migrationsFS.ReadFile(f)
		if err != nil {
			return err
		}
		if _, err := db.Exec(ctx, string(sqlBytes)); err != nil {
			return fmt.Errorf("migration %s: %w", f, err)
		}
	}
	return nil
}

// SeedIfEmpty loads the committed CSV snapshots in dataDir into empty tables.
// It is a no-op for tables that already contain rows.
func SeedIfEmpty(ctx context.Context, pool *pgxpool.Pool, dataDir string, log *slog.Logger) error {
	if err := seedTable(ctx, pool, log, "weather_hourly", filepath.Join(dataDir, "weather_hourly.csv.gz"),
		[]string{"hour_ts", "temp_c", "precip_mm", "snow_cm", "wind_kmh", "weather_code"}, parseWeather); err != nil {
		return err
	}
	return seedTable(ctx, pool, log, "trips_hourly", filepath.Join(dataDir, "trips_hourly.csv.gz"),
		[]string{"community_area", "hour_ts", "trips", "avg_fare", "avg_miles"}, parseTrips)
}

type rowParser func(rec []string) ([]any, error)

func seedTable(ctx context.Context, pool *pgxpool.Pool, log *slog.Logger, table, path string, cols []string, parse rowParser) error {
	var exists bool
	if err := pool.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM "+pgx.Identifier{table}.Sanitize()+")").Scan(&exists); err != nil {
		return err
	}
	if exists {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("seed %s: %w (run from the repo root, or set DATA_DIR)", table, err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("seed %s: %w", table, err)
	}
	r := csv.NewReader(gz)
	if _, err := r.Read(); err != nil { // header
		return fmt.Errorf("seed %s header: %w", table, err)
	}

	// Stream CSV rows straight into COPY; nothing is held in memory.
	line := 1
	next := func() ([]any, error) {
		line++
		rec, err := r.Read()
		if errors.Is(err, io.EOF) {
			return nil, nil
		}
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", line, err)
		}
		vals, err := parse(rec)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", line, err)
		}
		return vals, nil
	}
	start := time.Now()
	n, err := pool.CopyFrom(ctx, pgx.Identifier{table}, cols, pgx.CopyFromFunc(next))
	if err != nil {
		return fmt.Errorf("seed %s: %w", table, err)
	}
	// Fresh statistics so the planner picks good plans for the analytical queries.
	if _, err := pool.Exec(ctx, "ANALYZE "+pgx.Identifier{table}.Sanitize()); err != nil {
		return err
	}
	log.Info("seeded table", "table", table, "rows", n, "took", time.Since(start).Round(time.Millisecond))
	return nil
}

const tsLayout = "2006-01-02T15:04:05"

func parseTrips(rec []string) ([]any, error) {
	if len(rec) != 5 {
		return nil, fmt.Errorf("want 5 fields, got %d", len(rec))
	}
	area, err1 := strconv.Atoi(rec[0])
	ts, err2 := time.Parse(tsLayout, rec[1])
	trips, err3 := strconv.Atoi(rec[2])
	fare, err4 := strconv.ParseFloat(rec[3], 64)
	miles, err5 := strconv.ParseFloat(rec[4], 64)
	if err := errors.Join(err1, err2, err3, err4, err5); err != nil {
		return nil, err
	}
	return []any{int16(area), ts, int32(trips), fare, miles}, nil
}

func parseWeather(rec []string) ([]any, error) {
	if len(rec) != 6 {
		return nil, fmt.Errorf("want 6 fields, got %d", len(rec))
	}
	ts, err1 := time.Parse(tsLayout, rec[0])
	temp, err2 := strconv.ParseFloat(rec[1], 32)
	precip, err3 := strconv.ParseFloat(rec[2], 32)
	snow, err4 := strconv.ParseFloat(rec[3], 32)
	wind, err5 := strconv.ParseFloat(rec[4], 32)
	code, err6 := strconv.Atoi(rec[5])
	if err := errors.Join(err1, err2, err3, err4, err5, err6); err != nil {
		return nil, err
	}
	return []any{ts, float32(temp), float32(precip), float32(snow), float32(wind), int16(code)}, nil
}

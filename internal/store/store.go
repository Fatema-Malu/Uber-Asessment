// Package store holds every SQL query the app runs.
//
// The heavy lifting â€” densifying the hourly calendar, computing per-area
// baselines with percentiles, learning weather lift, and ranking areas â€” is
// done in Postgres, not Go. See docs/DATABASE.md for a walkthrough.
package store

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// DB is satisfied by *pgxpool.Pool and pgx.Tx (tests run inside a rolled-back transaction).
type DB interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type Store struct{ db DB }

func New(db DB) *Store { return &Store{db: db} }

// AreaScore is one community area's demand outlook for a target hour.
type AreaScore struct {
	Area          int     `json:"area"`
	BaselineN     int     `json:"baseline_samples"` // dry same-weekday-same-hour observations
	TypicalTrips  float64 `json:"typical_trips"`    // median trips in those observations
	P10Trips      float64 `json:"p10_trips"`
	P90Trips      float64 `json:"p90_trips"`
	LiftSamples   int     `json:"lift_samples"` // historical hours with this condition near this hour
	AreaLiftRaw   float64 `json:"area_lift_raw"`
	LiftP25       float64 `json:"lift_p25"`
	LiftP75       float64 `json:"lift_p75"`
	CityLift      float64 `json:"city_lift"`
	Lift          float64 `json:"lift"` // shrunk toward city lift
	ExpectedTrips float64 `json:"expected_trips"`
	ExcessTrips   float64 `json:"excess_trips"`
	Rank          int     `json:"rank"`
}

// RankParams selects the target slot and tuning knobs for RankAreas.
type RankParams struct {
	ISODow     int    // 1=Mon â€¦ 7=Sun
	Hour       int    // 0-23, Chicago local
	Condition  string // dry | rain | snow | cold
	MinTypical int    // ignore areas whose typical volume is below this (noise floor)
	Shrinkage  int    // pseudo-observations pulling a sparse area's lift toward the city lift
	HourBand   int    // use condition hours within Â±HourBand of the target hour to learn lift
}

//go:embed rank_areas.sql
var rankAreasSQL string

// RankAreas returns every sufficiently busy area ranked by expected excess trips
// (expected âˆ’ typical) for the target slot, given the forecast condition.
func (s *Store) RankAreas(ctx context.Context, p RankParams) ([]AreaScore, error) {
	rows, err := s.db.Query(ctx, rankAreasSQL, p.ISODow, p.Hour, p.Condition, p.MinTypical, p.Shrinkage, p.HourBand)
	if err != nil {
		return nil, fmt.Errorf("rank areas: %w", err)
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (AreaScore, error) {
		var a AreaScore
		err := r.Scan(&a.Area, &a.BaselineN, &a.TypicalTrips, &a.P10Trips, &a.P90Trips,
			&a.LiftSamples, &a.AreaLiftRaw, &a.LiftP25, &a.LiftP75, &a.CityLift, &a.Lift,
			&a.ExpectedTrips, &a.ExcessTrips, &a.Rank)
		return a, err
	})
}

// HourProfile is the typical (dry-weather) demand for one hour of a weekday.
type HourProfile struct {
	Hour    int     `json:"hour"`
	Samples int     `json:"samples"`
	P10     float64 `json:"p10"`
	P50     float64 `json:"p50"`
	P90     float64 `json:"p90"`
}

const areaProfileSQL = `
-- Typical demand curve for one area on one weekday, per hour, dry hours only.
-- Hours with no trip row count as zero trips (calendar densified from weather_hourly).
WITH bounds AS (
    SELECT min(hour_ts) AS lo, max(hour_ts) AS hi FROM trips_hourly
), slots AS (
    SELECT w.hour_ts, EXTRACT(HOUR FROM w.hour_ts)::int AS hr
    FROM weather_hourly w, bounds b
    WHERE w.hour_ts BETWEEN b.lo AND b.hi
      AND EXTRACT(ISODOW FROM w.hour_ts) = $2
      AND weather_condition(w.precip_mm, w.snow_cm, w.temp_c) = 'dry'
)
SELECT s.hr,
       count(*)::int,
       percentile_cont(0.10) WITHIN GROUP (ORDER BY COALESCE(t.trips, 0)),
       percentile_cont(0.50) WITHIN GROUP (ORDER BY COALESCE(t.trips, 0)),
       percentile_cont(0.90) WITHIN GROUP (ORDER BY COALESCE(t.trips, 0))
FROM slots s
LEFT JOIN trips_hourly t ON t.hour_ts = s.hour_ts AND t.community_area = $1
GROUP BY s.hr
ORDER BY s.hr`

// AreaProfile returns 24 hourly demand bands for an area on a weekday.
func (s *Store) AreaProfile(ctx context.Context, area, isoDow int) ([]HourProfile, error) {
	rows, err := s.db.Query(ctx, areaProfileSQL, area, isoDow)
	if err != nil {
		return nil, fmt.Errorf("area profile: %w", err)
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (HourProfile, error) {
		var h HourProfile
		err := r.Scan(&h.Hour, &h.Samples, &h.P10, &h.P50, &h.P90)
		return h, err
	})
}

// HistoryInfo describes the loaded historical window.
type HistoryInfo struct {
	From       time.Time `json:"from"`
	To         time.Time `json:"to"`
	AreaHours  int64     `json:"area_hours"`
	TotalTrips int64     `json:"total_trips"`
	Areas      int       `json:"areas"`
}

func (s *Store) History(ctx context.Context) (HistoryInfo, error) {
	var h HistoryInfo
	err := s.db.QueryRow(ctx, `
		SELECT min(hour_ts), max(hour_ts), count(*), COALESCE(sum(trips), 0), count(DISTINCT community_area)
		FROM trips_hourly`).Scan(&h.From, &h.To, &h.AreaHours, &h.TotalTrips, &h.Areas)
	if err != nil {
		return h, fmt.Errorf("history info: %w", err)
	}
	return h, nil
}

// LogEntry is one served recommendation.
type LogEntry struct {
	TargetHour    time.Time
	Action        string
	Area          *int
	ExpectedTrips *float64
	TypicalTrips  *float64
	Confidence    string
	WeatherStatus string
	Payload       any
}

func (s *Store) LogRecommendation(ctx context.Context, e LogEntry) error {
	payload, err := json.Marshal(e.Payload)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(ctx, `
		INSERT INTO recommendation_log
		    (target_hour, action, community_area, expected_trips, typical_trips, confidence, weather_status, payload)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		e.TargetHour, e.Action, e.Area, e.ExpectedTrips, e.TypicalTrips, e.Confidence, e.WeatherStatus, payload)
	return err
}

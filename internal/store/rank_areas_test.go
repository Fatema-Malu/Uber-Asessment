package store_test

import (
	"context"
	"math"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Fatema-Malu/Uber-Asessment/internal/db"
	"github.com/Fatema-Malu/Uber-Asessment/internal/store"
)

// TestRankAreas checks the core SQL against a tiny hand-computed fixture.
// It runs in a throwaway schema inside a transaction that is always rolled back,
// so it is safe against any database. Set TEST_DATABASE_URL to run it.
//
// Fixture: six Mondays at 17:00 — four dry, two rainy — for two areas, plus a
// seventh Monday with weather but no trips at all (a week missing from the seed).
//
//	area 1  dry 100,110,90,100 → median 100   rain 150,130 → ratios 1.5,1.3 → median 1.4
//	area 2  dry 50,50,50,(no row = 0 trips)    rain 55,45   → ratios 1.1,0.9 → median 1.0
//	city rain lift = median(1.5,1.3,1.1,0.9) = 1.2
//	shrinkage k=2: area 1 lift = (2·1.4 + 2·1.2)/4 = 1.3 → expected 130, excess +30
//	               area 2 lift = (2·1.0 + 2·1.2)/4 = 1.1 → expected 55,  excess +5
func TestRankAreas(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)

	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)

	mustExec(t, tx, "CREATE SCHEMA rank_test; SET LOCAL search_path TO rank_test")
	if err := db.Migrate(ctx, tx); err != nil {
		t.Fatal(err)
	}
	seedFixture(t, tx)
	s := store.New(tx)

	rain := store.RankParams{ISODow: 1, Hour: 17, Condition: "rain", MinTypical: 20, Shrinkage: 2, HourBand: 2}
	got, err := s.RankAreas(ctx, rain)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("want 2 areas, got %d: %+v", len(got), got)
	}
	a1, a2 := got[0], got[1]
	expect(t, "top area", float64(a1.Area), 1)
	expect(t, "area 1 rank", float64(a1.Rank), 1)
	expect(t, "area 1 typical", a1.TypicalTrips, 100)
	expect(t, "area 1 dry weeks (uncovered week ignored)", float64(a1.BaselineN), 4)
	expect(t, "area 1 raw lift", a1.AreaLiftRaw, 1.4)
	expect(t, "city lift", a1.CityLift, 1.2)
	expect(t, "area 1 shrunk lift", a1.Lift, 1.3)
	expect(t, "area 1 expected", a1.ExpectedTrips, 130)
	expect(t, "area 1 excess", a1.ExcessTrips, 30)
	expect(t, "area 1 rain samples", float64(a1.LiftSamples), 2)
	expect(t, "area 2 excess", a2.ExcessTrips, 5)
	// The missing hour must count as zero trips: p10 of {0,50,50,50} is 15, not 50.
	expect(t, "area 2 p10 (zero-filled)", a2.P10Trips, 15)

	dry := rain
	dry.Condition = "dry"
	got, err = s.RankAreas(ctx, dry)
	if err != nil {
		t.Fatal(err)
	}
	expect(t, "dry lift", got[0].Lift, 1)
	expect(t, "dry excess", got[0].ExcessTrips, 0)

	floor := rain
	floor.MinTypical = 60
	got, err = s.RankAreas(ctx, floor)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Area != 1 {
		t.Fatalf("noise floor should drop area 2, got %+v", got)
	}
}

func seedFixture(t *testing.T, tx pgx.Tx) {
	t.Helper()
	mondays := []string{"2026-01-05", "2026-01-12", "2026-01-19", "2026-01-26", "2026-02-02", "2026-02-09"}
	precip := []float64{0, 0, 0, 0, 3, 2}
	area1 := []int{100, 110, 90, 100, 150, 130}
	area2 := []int{50, 50, 50, -1, 55, 45} // -1: no row (zero trips that hour)

	for i, d := range mondays {
		ts, _ := time.Parse("2006-01-02 15:04", d+" 17:00")
		mustExec(t, tx, "INSERT INTO weather_hourly (hour_ts, temp_c, precip_mm) VALUES ($1, 10, $2)", ts, precip[i])
		mustExec(t, tx, "INSERT INTO trips_hourly (community_area, hour_ts, trips) VALUES (1, $1, $2)", ts, area1[i])
		if area2[i] >= 0 {
			mustExec(t, tx, "INSERT INTO trips_hourly (community_area, hour_ts, trips) VALUES (2, $1, $2)", ts, area2[i])
		}
	}
	// A week missing from the seed: weather exists, no area has trips. It must be ignored, not read as zero demand.
	mustExec(t, tx, "INSERT INTO weather_hourly (hour_ts, temp_c, precip_mm) VALUES ('2026-02-16 17:00', 10, 0)")
}

func mustExec(t *testing.T, tx pgx.Tx, sql string, args ...any) {
	t.Helper()
	if _, err := tx.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func expect(t *testing.T, name string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-6 {
		t.Errorf("%s = %v, want %v", name, got, want)
	}
}

package engine

import (
	"testing"
	"time"

	"github.com/Fatema-Malu/Uber-Asessment/internal/store"
	"github.com/Fatema-Malu/Uber-Asessment/internal/weather"
)

// TestDecide covers the business rules that turn rankings into one action.
func TestDecide(t *testing.T) {
	loc, _ := time.LoadLocation("America/Chicago")
	now := time.Date(2026, 12, 2, 15, 20, 0, 0, loc) // ordinary Wednesday afternoon
	hist := store.HistoryInfo{From: now.AddDate(-1, 0, 0), To: now.AddDate(0, 0, -30)}
	live := weather.Forecast{Status: weather.StatusLive, FetchedAt: now}

	// score builds a ranked area outlook: typical demand × lift.
	score := func(area int, typical, lift float64, samples int) store.AreaScore {
		return store.AreaScore{Area: area, BaselineN: 40, TypicalTrips: typical, P10Trips: typical * 0.8, P90Trips: typical * 1.2,
			LiftSamples: samples, AreaLiftRaw: lift, LiftP25: lift - 0.05, LiftP75: lift + 0.05, CityLift: lift, Lift: lift,
			ExpectedTrips: typical * lift, ExcessTrips: typical*lift - typical}
	}
	hour := func(offset int, cond string, scores ...store.AreaScore) HourOutlook {
		h := weather.Hour{Time: now.Truncate(time.Hour).Add(time.Duration(offset) * time.Hour), PrecipProbPct: 90}
		return HourOutlook{Time: h.Time, Forecast: h, Condition: cond, Scores: scores}
	}

	tests := []struct {
		name        string
		weather     weather.Forecast
		window      []HourOutlook
		wantAction  string
		wantArea    int
		wantDrivers int
		wantLevel   string
	}{
		{
			name:    "rain pushes a busy area well above normal → reposition the biggest absolute gap",
			weather: live,
			window: []HourOutlook{
				hour(1, CondDry, score(8, 600, 1.0, 0)),
				// area 32: +25% on 400 = +100 trips; area 77: +60% on 50 = +30 trips. Absolute gap wins.
				hour(2, CondRain, score(32, 400, 1.25, 60), score(77, 50, 1.6, 60)),
			},
			wantAction: ActionReposition, wantArea: 32, wantDrivers: 50, wantLevel: "High",
		},
		{
			name:    "top gap fails the % bar but a runner-up clears both → reposition the runner-up",
			weather: live,
			// area 8: +7% on 1200 = +84 trips (fails 10%); area 6: +15% on 330 = +49.5 trips (passes both).
			window:     []HourOutlook{hour(1, CondSnow, score(8, 1200, 1.07, 60), score(6, 330, 1.15, 60))},
			wantAction: ActionReposition, wantArea: 6, wantDrivers: 25, wantLevel: "High",
		},
		{
			name:       "dry window → hold, even though some area is always busiest",
			weather:    live,
			window:     []HourOutlook{hour(1, CondDry, score(8, 900, 1.0, 0)), hour(2, CondDry, score(8, 950, 1.0, 0))},
			wantAction: ActionHold, wantLevel: "High",
		},
		{
			name:       "rain with a small effect → hold (below the extra-trips threshold)",
			weather:    live,
			window:     []HourOutlook{hour(1, CondRain, score(8, 200, 1.15, 60))}, // +30 trips < 40
			wantAction: ActionHold, wantLevel: "High",
		},
		{
			name:       "big gap but thin weather history → still acts, with low confidence",
			weather:    live,
			window:     []HourOutlook{hour(1, CondSnow, func() store.AreaScore { s := score(8, 500, 1.3, 4); s.LiftP25 = 0.95; return s }())},
			wantAction: ActionReposition, wantArea: 8, wantDrivers: 75, wantLevel: "Low",
		},
		{
			name:       "no weather at all → refuse to recommend",
			weather:    weather.Forecast{Status: weather.StatusUnavailable, Error: "timeout"},
			window:     []HourOutlook{hour(1, CondDry, score(8, 600, 1.0, 0))},
			wantAction: ActionInsufficientData, wantLevel: "Low",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := Decide(Input{Now: now, Weather: tc.weather, Window: tc.window, History: hist, Config: DefaultConfig()})

			if rec.Action != tc.wantAction {
				t.Fatalf("action = %s, want %s (%s)", rec.Action, tc.wantAction, rec.Headline)
			}
			if rec.Confidence.Level != tc.wantLevel {
				t.Errorf("confidence = %s, want %s (%v)", rec.Confidence.Level, tc.wantLevel, rec.Confidence.Reasons)
			}
			if tc.wantAction == ActionReposition {
				if rec.Area == nil || rec.Area.ID != tc.wantArea {
					t.Fatalf("area = %+v, want %d", rec.Area, tc.wantArea)
				}
				if rec.ExtraDrivers != tc.wantDrivers {
					t.Errorf("drivers = %d, want %d", rec.ExtraDrivers, tc.wantDrivers)
				}
			} else if rec.Area != nil {
				t.Errorf("a %s must not name an area, got %+v", rec.Action, rec.Area)
			}
			if rec.Headline == "" || rec.Summary == "" || len(rec.Risks) == 0 || len(rec.Figures) == 0 {
				t.Error("every recommendation needs a headline, summary, figures and risks")
			}
		})
	}
}

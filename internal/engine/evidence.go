package engine

import (
	"fmt"
	"strings"

	"github.com/Fatema-Malu/Uber-Asessment/internal/store"
)

const maxCandidates = 5

// candidates converts the top-ranked areas into the comparison table.
// Scores arrive from SQL already ordered by rank.
func candidates(scores []store.AreaScore) []Candidate {
	n := min(len(scores), maxCandidates)
	out := make([]Candidate, 0, n)
	for _, s := range scores[:n] {
		out = append(out, Candidate{
			Area:          areaRef(s.Area),
			TypicalTrips:  s.TypicalTrips,
			ExpectedTrips: s.ExpectedTrips,
			ExcessTrips:   s.ExcessTrips,
			LiftPct:       liftPct(s.Lift),
			LiftSamples:   s.LiftSamples,
		})
	}
	return out
}

func windowHours(window []HourOutlook) []WindowHour {
	out := make([]WindowHour, 0, len(window))
	for _, h := range window {
		out = append(out, WindowHour{
			Time: h.Time, Condition: h.Condition, TempC: h.Forecast.TempC,
			PrecipMM: h.Forecast.PrecipMM, PrecipProbPct: h.Forecast.PrecipProbPct, SnowCM: h.Forecast.SnowCM,
		})
	}
	return out
}

func metricsFor(cond string, s *store.AreaScore) *Metrics {
	return &Metrics{
		Condition:       cond,
		TypicalTrips:    s.TypicalTrips,
		P10Trips:        s.P10Trips,
		P90Trips:        s.P90Trips,
		ExpectedTrips:   s.ExpectedTrips,
		ExcessTrips:     s.ExcessTrips,
		LiftPct:         liftPct(s.Lift),
		LiftP25Pct:      liftPct(s.LiftP25),
		LiftP75Pct:      liftPct(s.LiftP75),
		CityLiftPct:     liftPct(s.CityLift),
		LiftSamples:     s.LiftSamples,
		BaselineSamples: s.BaselineN,
	}
}

func busiestTypical(scores []store.AreaScore) store.AreaScore {
	b := scores[0]
	for _, s := range scores[1:] {
		if s.TypicalTrips > b.TypicalTrips {
			b = s
		}
	}
	return b
}

func allDry(window []HourOutlook) bool {
	for _, h := range window {
		if h.Condition != CondDry {
			return false
		}
	}
	return true
}

func areaRef(id int) AreaRef { return AreaRef{ID: id, Name: AreaName(id)} }

// liftPct turns a multiplier (1.18) into a percentage change (18).
func liftPct(multiplier float64) float64 { return (multiplier - 1) * 100 }

func probText(p float64) string {
	if p < 0 {
		return "unknown"
	}
	return fmt.Sprintf("%.0f%%", p)
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

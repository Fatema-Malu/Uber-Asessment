package engine

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/Fatema-Malu/Uber-Asessment/internal/store"
)

const maxCandidates = 5

// candidates converts the top-ranked areas into the comparison table, marking
// the recommended one. Scores arrive from SQL already ordered by rank.
func candidates(scores []store.AreaScore, selected int) []Candidate {
	n := min(len(scores), maxCandidates)
	out := make([]Candidate, 0, n)
	for _, s := range scores[:n] {
		out = append(out, Candidate{
			Area:          areaRef(s.Area),
			TypicalTrips:  s.TypicalTrips,
			ExpectedTrips: s.ExpectedTrips,
			ExcessTrips:   s.ExcessTrips,
			LiftPct:       liftPct(s.Lift),
			Selected:      s.Area == selected,
		})
	}
	return out
}

func windowHours(window []HourOutlook, known bool) []WindowHour {
	out := make([]WindowHour, 0, len(window))
	for _, h := range window {
		out = append(out, WindowHour{
			Time: h.Time, Condition: h.Condition, Label: capitalize(ConditionLabel(h.Condition)),
			TempC: h.Forecast.TempC, PrecipMM: h.Forecast.PrecipMM, PrecipProbPct: h.Forecast.PrecipProbPct,
			Known: known,
		})
	}
	return out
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

// num formats a trip count with thousands separators: 1200 → "1,200".
func num(v float64) string {
	s := fmt.Sprint(int(math.Round(math.Abs(v))))
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	if v < -0.5 {
		return "−" + s
	}
	return s
}

func signedNum(v float64) string {
	if v >= 0 {
		return "+" + num(v)
	}
	return num(v)
}

func signedPct(v float64) string {
	if math.Round(v) >= 0 {
		return fmt.Sprintf("+%.0f%%", v)
	}
	return fmt.Sprintf("−%.0f%%", -v)
}

// compact formats large counts: 74540660 → "74.5M".
func compact(v float64) string {
	switch {
	case v >= 1e6:
		return fmt.Sprintf("%.1fM", v/1e6)
	case v >= 1e3:
		return fmt.Sprintf("%.0fk", v/1e3)
	}
	return num(v)
}

// duration formats a lead time: 2h13m → "2 h 13 min".
func duration(d time.Duration) string {
	m := int(d.Round(time.Minute).Minutes())
	if m < 60 {
		return fmt.Sprintf("%d min", m)
	}
	return fmt.Sprintf("%d h %d min", m/60, m%60)
}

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

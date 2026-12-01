package engine

import (
	"fmt"

	"github.com/Fatema-Malu/Uber-Asessment/internal/store"
	"github.com/Fatema-Malu/Uber-Asessment/internal/weather"
)

// confidence starts at "high" and loses a level for each weakness in the evidence
// behind this specific recommendation. Every penalty comes with a plain reason.
func confidence(in Input, h *HourOutlook, s *store.AreaScore) Confidence {
	var reasons []string
	penalty := 0
	add := func(points int, format string, args ...any) {
		penalty += points
		reasons = append(reasons, fmt.Sprintf(format, args...))
	}

	if h.Condition != CondDry {
		switch {
		case s.LiftSamples < 10:
			add(2, "Only %d past %s hours for this area near this time; the effect is mostly borrowed from the city-wide average.", s.LiftSamples, h.Condition)
		case s.LiftSamples < 30:
			add(1, "Moderate evidence: %d past %s hours for this area.", s.LiftSamples, h.Condition)
		}
		if s.LiftP25 <= 1 {
			add(1, "In at least a quarter of past %s hours this area was not busier than normal.", h.Condition)
		}
		if isWet(h.Condition) && h.Forecast.PrecipProbPct >= 0 && h.Forecast.PrecipProbPct < in.Config.MinPrecipProbPct {
			add(1, "Forecast is uncertain: %.0f%% chance of precipitation.", h.Forecast.PrecipProbPct)
		}
	}
	if s.BaselineN < 8 {
		add(1, "Thin baseline: only %d comparable dry weeks.", s.BaselineN)
	}
	if s.TypicalTrips > 0 && (s.P90Trips-s.P10Trips)/s.TypicalTrips > 1 {
		add(1, "Demand at this hour swings widely from week to week.")
	}
	if in.Weather.Status == weather.StatusCached {
		add(1, "Using a cached forecast because the live refresh failed.")
	}
	if name := Holiday(h.Time); name != "" {
		add(1, "%s: holiday demand differs from the ordinary weeks in the baseline.", name)
	}
	if days := int(in.Now.Sub(in.History.To).Hours() / 24); days > in.Config.StaleHistoryDays {
		add(1, "Historical data ends %d days ago; demand levels may have drifted.", days)
	}

	if len(reasons) == 0 {
		reasons = []string{"Plenty of comparable history, a consistent weather effect and a live forecast."}
	}
	return Confidence{Level: levelFor(penalty), Reasons: reasons}
}

func levelFor(penalty int) string {
	switch {
	case penalty >= 3:
		return "low"
	case penalty >= 1:
		return "medium"
	default:
		return "high"
	}
}

// situationalRisks depend on this recommendation's hour, weather and data source.
func situationalRisks(in Input, h *HourOutlook, s *store.AreaScore) []Risk {
	var risks []Risk
	if in.Weather.Status == weather.StatusSimulated {
		risks = append(risks, Risk{"high", "Simulated scenario",
			"The weather in this view was chosen for a what-if check. Do not act on it."})
	}
	if isWet(h.Condition) {
		risks = append(risks, Risk{"high", "The weather may miss this neighbourhood",
			fmt.Sprintf("One forecast point covers the whole city, and showers are local: %s could stay dry while another area gets wet. Re-check the forecast before incentives start.", AreaName(s.Area))})
	}
	if name := Holiday(h.Time); name != "" {
		risks = append(risks, Risk{"high", name + " is not in the baseline",
			"Holiday demand follows its own pattern (airport surges, nightlife, closures). Treat the normal range as a rough guide."})
	}
	if in.Weather.Status == weather.StatusCached {
		risks = append(risks, Risk{"medium", "Forecast is not fresh",
			fmt.Sprintf("Live refresh failed (%s). Showing the forecast fetched at %s.", in.Weather.Error, in.Weather.FetchedAt.Format("3:04 PM"))})
	}
	return risks
}

// structuralRisks are limits of the approach itself; always shown.
func structuralRisks(hist store.HistoryInfo) []Risk {
	return []Risk{
		{"high", "We see demand, not supply",
			"The public dataset only has completed trips. If drivers are already plentiful in the area, no action is needed; check live supply before paying incentives."},
		{"medium", "Completed trips understate true demand",
			"When riders can't find a car the request never becomes a trip, so past weather spikes may have been capped by supply and the real effect could be larger."},
		{"medium", "Events and closures are not modelled",
			"Concerts, games, conventions and road closures can swamp a weather effect in either direction."},
		{"low", "History window and data quality",
			fmt.Sprintf("Baselines use %s to %s. The City rounds trip times to 15 minutes and hides some pickup areas for privacy; those trips are excluded.",
				hist.From.Format("Jan 2, 2006"), hist.To.Format("Jan 2, 2006"))},
	}
}

func isWet(cond string) bool { return cond == CondRain || cond == CondSnow }

package engine

import (
	"fmt"

	"github.com/Fatema-Malu/Uber-Asessment/internal/store"
	"github.com/Fatema-Malu/Uber-Asessment/internal/weather"
)

// scenarios are the weather options the operator can switch between.
var scenarios = []Option{
	{Value: "", Label: "Live forecast"},
	{Value: CondRain, Label: "Simulate rain"},
	{Value: CondSnow, Label: "Simulate snow"},
	{Value: CondCold, Label: "Simulate extreme cold"},
	{Value: CondDry, Label: "Simulate dry"},
}

// confidence starts at High and drops a level for each weakness in the evidence
// behind this recommendation. Each weakness is listed; strengths are not.
func confidence(in Input, h *HourOutlook, s *store.AreaScore) Confidence {
	reasons := []string{}
	penalty := 0
	add := func(points int, format string, args ...any) {
		penalty += points
		reasons = append(reasons, fmt.Sprintf(format, args...))
	}

	if h.Condition != CondDry {
		switch {
		case s.LiftSamples < 10:
			add(2, "Only %d similar hours on record; the effect is mostly the city average.", s.LiftSamples)
		case s.LiftSamples < 30:
			add(1, "%d similar hours on record.", s.LiftSamples)
		}
		if s.LiftP25 <= 1 {
			add(1, "In a quarter of similar hours, demand here was not above normal.")
		}
		if isWet(h.Condition) && h.Forecast.PrecipProbPct >= 0 && h.Forecast.PrecipProbPct < in.Config.MinPrecipProbPct {
			add(1, "Only a %.0f%% chance of precipitation.", h.Forecast.PrecipProbPct)
		}
	}
	if s.BaselineN < 8 {
		add(1, "Only %d comparable weeks of history.", s.BaselineN)
	}
	if s.TypicalTrips > 0 && (s.P90Trips-s.P10Trips)/s.TypicalTrips > 1 {
		add(1, "Demand at this hour swings widely week to week.")
	}
	if in.Weather.Status == weather.StatusCached {
		add(1, "Forecast is from an earlier refresh.")
	}
	if name := Holiday(h.Time); name != "" {
		add(1, "%s isn't an ordinary week.", name)
	}
	if days := int(in.Now.Sub(in.History.To).Hours() / 24); days > in.Config.StaleHistoryDays {
		add(1, "History ends %d days ago.", days)
	}
	return Confidence{Level: levelFor(penalty), Reasons: reasons}
}

func levelFor(penalty int) string {
	switch {
	case penalty >= 3:
		return "Low"
	case penalty >= 1:
		return "Medium"
	default:
		return "High"
	}
}

// situationalRisks depend on this recommendation's hour, weather and data source.
func situationalRisks(in Input, h *HourOutlook, s *store.AreaScore) []Risk {
	var risks []Risk
	if isWet(h.Condition) {
		risks = append(risks, Risk{"Local weather",
			fmt.Sprintf("One forecast point covers the city; %s may stay dry.", AreaName(s.Area))})
	}
	if name := Holiday(h.Time); name != "" {
		risks = append(risks, Risk{name, "Holiday demand follows its own pattern."})
	}
	return risks
}

// structuralRisks are limits of the approach itself; always shown.
func structuralRisks() []Risk {
	return []Risk{
		{"No supply data", "Trips show demand only. Check live driver supply before paying incentives."},
		{"Unmet demand", "Requests that never became trips aren't recorded, so real effects may be larger."},
		{"Events", "Games, concerts and closures can outweigh the weather."},
	}
}

// notice explains a non-live weather source; empty when the forecast is live.
func notice(f weather.Forecast) string {
	switch f.Status {
	case weather.StatusSimulated:
		return "Simulated weather. Not a live forecast."
	case weather.StatusCached:
		return "Live forecast unavailable. Using the " + f.FetchedAt.Format("3:04 PM") + " forecast."
	case weather.StatusUnavailable:
		return "Live forecast unavailable."
	}
	return ""
}

func sources(h store.HistoryInfo, f weather.Forecast) string {
	forecast := "no live forecast"
	switch {
	case f.Status == weather.StatusSimulated:
		forecast = "simulated weather"
	case f.Source != "":
		forecast = f.Source + " forecast"
	}
	return fmt.Sprintf("Chicago TNP trips, %s – %s · %s trips across %d community areas · %s",
		h.From.Format("Jan 2006"), h.To.Format("Jan 2006"), compact(float64(h.TotalTrips)), h.Areas, forecast)
}

func rules(c Config) string {
	return fmt.Sprintf("Act when an area expects %.0f+ extra trips an hour and %.0f%%+ above normal within %d hours. Drivers assume %.0f trips per driver-hour.",
		c.MinExcessTrips, c.MinLiftPct, c.WindowHours, c.TripsPerDriverHour)
}

func isWet(cond string) bool { return cond == CondRain || cond == CondSnow }

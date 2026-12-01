package engine

import (
	"errors"
	"time"

	"github.com/Fatema-Malu/Uber-Asessment/internal/weather"
)

// ErrUnknownScenario is returned for an unsupported ?simulate= value.
var ErrUnknownScenario = errors.New("unknown scenario")

// Weather conditions. Thresholds MUST match the SQL function weather_condition()
// in internal/db/migrations/002_weather_condition.sql, otherwise the live forecast
// would be bucketed differently from the history it is compared with.
const (
	CondDry  = "dry"
	CondRain = "rain"
	CondSnow = "snow"
	CondCold = "cold"

	snowThresholdCM   = 0.1
	rainThresholdMM   = 0.5
	coldThresholdTemp = -10.0
)

// Classify buckets one forecast hour. Priority: snow > rain > extreme cold > dry.
func Classify(h weather.Hour) string {
	switch {
	case h.SnowCM >= snowThresholdCM:
		return CondSnow
	case h.PrecipMM >= rainThresholdMM:
		return CondRain
	case h.TempC <= coldThresholdTemp:
		return CondCold
	default:
		return CondDry
	}
}

// ConditionLabel is operator-facing wording.
func ConditionLabel(c string) string {
	switch c {
	case CondRain:
		return "rain"
	case CondSnow:
		return "snow"
	case CondCold:
		return "extreme cold (≤ −10 °C)"
	default:
		return "dry, mild weather"
	}
}

// Simulate builds a scenario forecast for demos and what-if checks. It is always
// labelled "simulated" in the API and UI so it can't be mistaken for live data.
func Simulate(scenario string, now time.Time, hours int) (weather.Forecast, bool) {
	base := weather.Hour{TempC: 12, PrecipProbPct: 5}
	switch scenario {
	case CondRain:
		base = weather.Hour{TempC: 9, PrecipMM: 2.5, PrecipProbPct: 90, WeatherCode: 63}
	case CondSnow:
		base = weather.Hour{TempC: -3, PrecipMM: 1.2, SnowCM: 1.0, PrecipProbPct: 90, WeatherCode: 73}
	case CondCold:
		base = weather.Hour{TempC: -16, PrecipProbPct: 5, WeatherCode: 1}
	case CondDry:
	default:
		return weather.Forecast{}, false
	}
	start := now.Truncate(time.Hour)
	f := weather.Forecast{Status: weather.StatusSimulated, FetchedAt: now}
	for i := 0; i < hours; i++ {
		h := base
		h.Time = start.Add(time.Duration(i) * time.Hour)
		f.Hours = append(f.Hours, h)
	}
	return f, true
}

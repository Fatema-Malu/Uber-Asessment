package engine

import (
	"time"

	"github.com/Fatema-Malu/Uber-Asessment/internal/store"
	"github.com/Fatema-Malu/Uber-Asessment/internal/weather"
)

// Actions.
const (
	ActionReposition       = "reposition"
	ActionHold             = "hold"
	ActionInsufficientData = "insufficient_data"
)

// Config holds every tunable threshold. It is returned in the API response so
// the operator can see exactly which rules produced the recommendation.
type Config struct {
	WindowHours        int     `json:"window_hours"`          // look this many hours ahead, starting next hour
	MinExcessTrips     float64 `json:"min_excess_trips"`      // act only if an area expects ≥ this many extra trips/hour…
	MinLiftPct         float64 `json:"min_lift_pct"`          // …and ≥ this % above its normal
	TripsPerDriverHour float64 `json:"trips_per_driver_hour"` // converts extra trips into extra drivers
	MinTypicalTrips    int     `json:"min_typical_trips"`     // ignore quieter areas (noise floor)
	Shrinkage          int     `json:"shrinkage"`             // pseudo-samples pulling sparse areas toward the city lift
	HourBand           int     `json:"hour_band"`             // ± hours of history used to learn weather lift
	MinPrecipProbPct   float64 `json:"min_precip_prob_pct"`   // below this, a wet forecast is called uncertain
	StaleHistoryDays   int     `json:"stale_history_days"`    // history older than this → drift warning
}

func DefaultConfig() Config {
	return Config{
		WindowHours:        3,
		MinExcessTrips:     40,
		MinLiftPct:         10,
		TripsPerDriverHour: 2.0,
		MinTypicalTrips:    20,
		Shrinkage:          20,
		HourBand:           2,
		MinPrecipProbPct:   50,
		StaleHistoryDays:   60,
	}
}

// HourOutlook is one future hour: its forecast and every area's score, best first.
type HourOutlook struct {
	Time      time.Time
	Forecast  weather.Hour
	Condition string
	Scores    []store.AreaScore
}

// Input is everything Decide needs; it performs no I/O itself.
type Input struct {
	Now     time.Time // Chicago local
	Weather weather.Forecast
	Window  []HourOutlook
	NextWet *HourOutlook // first non-dry hour after the window, if any
	History store.HistoryInfo
	Config  Config
}

// Recommendation is the single answer the product shows.
type Recommendation struct {
	GeneratedAt  time.Time  `json:"generated_at"`
	Action       string     `json:"action"`
	Headline     string     `json:"headline"`
	Summary      string     `json:"summary"`
	Area         *AreaRef   `json:"area,omitempty"`
	TargetHour   *time.Time `json:"target_hour,omitempty"`
	LeadMinutes  int        `json:"lead_minutes,omitempty"`
	ExtraDrivers int        `json:"extra_drivers,omitempty"`
	Metrics      *Metrics   `json:"metrics,omitempty"`
	Why          []string   `json:"why"`
	Confidence   Confidence `json:"confidence"`
	Risks        []Risk     `json:"risks"`
	StandDown    string     `json:"stand_down,omitempty"` // completes "Stand down if …"
	NextWatch    *Watch     `json:"next_watch,omitempty"`
	Evidence     Evidence   `json:"evidence"`
	Config       Config     `json:"config"`
}

type AreaRef struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type Metrics struct {
	Condition       string  `json:"condition"`
	TypicalTrips    float64 `json:"typical_trips"`
	P10Trips        float64 `json:"p10_trips"`
	P90Trips        float64 `json:"p90_trips"`
	ExpectedTrips   float64 `json:"expected_trips"`
	ExcessTrips     float64 `json:"excess_trips"`
	LiftPct         float64 `json:"lift_pct"`
	LiftP25Pct      float64 `json:"lift_p25_pct"`
	LiftP75Pct      float64 `json:"lift_p75_pct"`
	CityLiftPct     float64 `json:"city_lift_pct"`
	LiftSamples     int     `json:"lift_samples"`
	BaselineSamples int     `json:"baseline_samples"`
}

type Confidence struct {
	Level   string   `json:"level"` // high | medium | low
	Reasons []string `json:"reasons"`
}

type Risk struct {
	Severity string `json:"severity"` // high | medium | low
	Title    string `json:"title"`
	Detail   string `json:"detail"`
}

type Watch struct {
	Time        time.Time `json:"time"`
	Condition   string    `json:"condition"`
	Area        AreaRef   `json:"area"`
	ExcessTrips float64   `json:"excess_trips"`
}

type Evidence struct {
	WeatherStatus weather.Status      `json:"weather_status"`
	WeatherError  string              `json:"weather_error,omitempty"`
	FetchedAt     time.Time           `json:"weather_fetched_at"`
	Window        []WindowHour        `json:"window"`
	Candidates    []Candidate         `json:"candidates"`
	Profile         []store.HourProfile `json:"profile,omitempty"`
	ProfileArea     *AreaRef            `json:"profile_area,omitempty"`
	ProfileDay      string              `json:"profile_day,omitempty"`
	ProfileExpected []ExpectedPoint     `json:"profile_expected,omitempty"`
	History         store.HistoryInfo   `json:"history"`
}

// ExpectedPoint is the profile area's expected demand for one window hour.
type ExpectedPoint struct {
	Time      time.Time `json:"time"`
	Hour      int       `json:"hour"`
	Trips     float64   `json:"trips"`
	Condition string    `json:"condition"`
}

type Candidate struct {
	Area          AreaRef `json:"area"`
	TypicalTrips  float64 `json:"typical_trips"`
	ExpectedTrips float64 `json:"expected_trips"`
	ExcessTrips   float64 `json:"excess_trips"`
	LiftPct       float64 `json:"lift_pct"`
	LiftSamples   int     `json:"lift_samples"`
}

type WindowHour struct {
	Time          time.Time `json:"time"`
	Condition     string    `json:"condition"`
	PrecipMM      float64   `json:"precip_mm"`
	PrecipProbPct float64   `json:"precip_prob_pct"`
	SnowCM        float64   `json:"snow_cm"`
	TempC         float64   `json:"temp_c"`
}

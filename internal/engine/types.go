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

// Config holds every tunable threshold.
type Config struct {
	WindowHours        int     // look this many hours ahead, starting next hour
	MinExcessTrips     float64 // act only if an area expects ≥ this many extra trips/hour…
	MinLiftPct         float64 // …and ≥ this % above its normal
	TripsPerDriverHour float64 // converts extra trips into extra drivers
	MinTypicalTrips    int     // ignore quieter areas (noise floor)
	Shrinkage          int     // pseudo-samples pulling sparse areas toward the city lift
	HourBand           int     // ± hours of history used to learn weather lift
	MinPrecipProbPct   float64 // below this, a wet forecast is called uncertain
	StaleHistoryDays   int     // history older than this → drift warning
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

// Recommendation is the single answer the product shows. Every string the UI
// displays comes from here, so wording and rules live in one place.
type Recommendation struct {
	GeneratedAt time.Time  `json:"generated_at"`
	Action      string     `json:"action"`
	Kicker      string     `json:"kicker"` // short line above the headline
	Headline    string     `json:"headline"`
	Summary     string     `json:"summary"`
	Notice      string     `json:"notice,omitempty"` // set when the weather is not live
	Figures     []Figure   `json:"figures"`
	Why         []string   `json:"why"`
	Confidence  Confidence `json:"confidence"`
	Risks       []Risk     `json:"risks"`
	StandDown   string     `json:"stand_down,omitempty"`
	Watch       string     `json:"watch,omitempty"`
	Evidence    Evidence   `json:"evidence"`
	Sources     string     `json:"sources"`
	Rules       string     `json:"rules"`
	Scenarios   []Option   `json:"scenarios"`

	// Structured result, used by the audit log.
	Area         *AreaRef   `json:"area,omitempty"`
	TargetHour   *time.Time `json:"target_hour,omitempty"`
	ExtraDrivers int        `json:"extra_drivers,omitempty"`
	Metrics      *Metrics   `json:"-"`
}

// Figure is one headline number, e.g. {"Drivers", "~32", "at 2 trips per driver-hour"}.
type Figure struct {
	Label string `json:"label"`
	Value string `json:"value"`
	Note  string `json:"note,omitempty"`
}

// Option is a selectable weather scenario.
type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type AreaRef struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type Metrics struct {
	TypicalTrips  float64
	ExpectedTrips float64
}

type Confidence struct {
	Level   string   `json:"level"`   // High | Medium | Low
	Reasons []string `json:"reasons"` // only the weaknesses; empty when there are none
}

type Risk struct {
	Title  string `json:"title"`
	Detail string `json:"detail"`
}

type Evidence struct {
	WeatherStatus   weather.Status      `json:"weather_status"`
	WeatherError    string              `json:"weather_error,omitempty"` // why the forecast isn't live, for debugging
	FetchedAt       time.Time           `json:"weather_fetched_at"`
	Window          []WindowHour        `json:"window"`
	Candidates      []Candidate         `json:"candidates"`
	Profile         []store.HourProfile `json:"profile,omitempty"`
	ProfileTitle    string              `json:"profile_title,omitempty"`
	ProfileExpected []ExpectedPoint     `json:"profile_expected,omitempty"`
}

type Candidate struct {
	Area          AreaRef `json:"area"`
	TypicalTrips  float64 `json:"typical_trips"`
	ExpectedTrips float64 `json:"expected_trips"`
	ExcessTrips   float64 `json:"excess_trips"`
	LiftPct       float64 `json:"lift_pct"`
	Selected      bool    `json:"selected"`
}

type WindowHour struct {
	Time          time.Time `json:"time"`
	Condition     string    `json:"condition"`
	Label         string    `json:"label"`
	PrecipMM      float64   `json:"precip_mm"`
	PrecipProbPct float64   `json:"precip_prob_pct"` // -1 when unknown
	TempC         float64   `json:"temp_c"`
	Known         bool      `json:"known"` // false when no forecast was available
}

// ExpectedPoint is the profile area's expected demand for one window hour.
type ExpectedPoint struct {
	Time  time.Time `json:"time"`
	Hour  int       `json:"hour"`
	Trips float64   `json:"trips"`
}

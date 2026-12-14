// Package weather fetches the live Chicago forecast from Open-Meteo.
//
// Failure policy: the operator must never get a blank screen or a confident
// recommendation built on missing data. So the client
//   - bounds every call with a short timeout and one retry,
//   - validates the payload (non-empty, aligned arrays, sane values),
//   - keeps the last good forecast and serves it as "cached" for up to MaxStale,
//   - otherwise reports "unavailable" and lets the engine degrade explicitly.
package weather

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sync"
	"time"
)

// Status says how trustworthy the forecast is.
type Status string

const (
	StatusLive        Status = "live"
	StatusCached      Status = "cached"      // live call failed; serving last good forecast
	StatusUnavailable Status = "unavailable" // no usable forecast at all
	StatusSimulated   Status = "simulated"   // operator-chosen scenario (demo / what-if)
)

// Hour is one forecast hour in Chicago local time.
type Hour struct {
	Time          time.Time `json:"time"`
	TempC         float64   `json:"temp_c"`
	PrecipMM      float64   `json:"precip_mm"`
	PrecipProbPct float64   `json:"precip_prob_pct"`
	SnowCM        float64   `json:"snow_cm"`
	WeatherCode   int       `json:"weather_code"`
}

// Forecast is the client's answer.
type Forecast struct {
	Status    Status    `json:"status"`
	Source    string    `json:"source,omitempty"` // which service answered
	FetchedAt time.Time `json:"fetched_at,omitempty"`
	Hours     []Hour    `json:"hours,omitempty"`
	Error     string    `json:"error,omitempty"` // why live data is missing, if it is
}

// Provider is what the engine depends on (lets tests and simulations swap it).
type Provider interface {
	Forecast(ctx context.Context) Forecast
}

// Client asks Open-Meteo first. Open-Meteo's free tier limits requests per IP
// address, and shared cloud hosts (like Render) can hit that limit through other
// tenants' traffic, so MET Norway (limited per app, not per IP) is the backup.
type Client struct {
	BaseURL   string // Open-Meteo
	BackupURL string // MET Norway; empty disables the backup
	UserAgent string // MET Norway requires apps to identify themselves
	HTTP      *http.Client
	Loc      *time.Location
	Lat, Lon float64
	Hours    int           // forecast hours to request
	CacheFor time.Duration // reuse a good forecast this long without calling out
	MaxStale time.Duration // after a failure, serve the last good forecast up to this age
	Retries  int
	Now      func() time.Time

	mu       sync.Mutex
	lastGood *Forecast
}

func NewClient(loc *time.Location) *Client {
	return &Client{
		BaseURL:   "https://api.open-meteo.com/v1/forecast",
		BackupURL: "https://api.met.no/weatherapi/locationforecast/2.0/compact",
		UserAgent: "ControlRoom/1.0 github.com/Fatema-Malu/Uber-Asessment",
		HTTP:      &http.Client{Timeout: 4 * time.Second},
		Loc:      loc,
		Lat:      41.8781,
		Lon:      -87.6298,
		Hours:    24,
		CacheFor: 10 * time.Minute,
		MaxStale: 3 * time.Hour,
		Retries:  1,
		Now:      time.Now,
	}
}

func (c *Client) Forecast(ctx context.Context) Forecast {
	now := c.Now()

	c.mu.Lock()
	if c.lastGood != nil && now.Sub(c.lastGood.FetchedAt) < c.CacheFor {
		f := *c.lastGood
		c.mu.Unlock()
		return f
	}
	c.mu.Unlock()

	var errs []error
	for _, src := range c.sources() {
		for attempt := 0; attempt <= c.Retries; attempt++ {
			hours, err := src.fetch(ctx)
			if err == nil {
				f := Forecast{Status: StatusLive, Source: src.name, FetchedAt: now, Hours: hours}
				c.mu.Lock()
				c.lastGood = &f
				c.mu.Unlock()
				return f
			}
			errs = append(errs, err)
			if ctx.Err() != nil {
				break
			}
		}
	}
	err := errors.Join(errs...)

	c.mu.Lock()
	defer c.mu.Unlock()
	if c.lastGood != nil && now.Sub(c.lastGood.FetchedAt) <= c.MaxStale {
		f := *c.lastGood
		f.Status = StatusCached
		f.Error = err.Error()
		return f
	}
	return Forecast{Status: StatusUnavailable, Error: err.Error()}
}

type source struct {
	name  string
	fetch func(context.Context) ([]Hour, error)
}

// sources lists the forecast services to try, in order.
func (c *Client) sources() []source {
	s := []source{{"Open-Meteo", c.fetch}}
	if c.BackupURL != "" {
		s = append(s, source{"MET Norway", c.fetchMetNo})
	}
	return s
}

func (c *Client) fetch(ctx context.Context) ([]Hour, error) {
	q := url.Values{}
	q.Set("latitude", fmt.Sprint(c.Lat))
	q.Set("longitude", fmt.Sprint(c.Lon))
	q.Set("hourly", "temperature_2m,precipitation,precipitation_probability,snowfall,weather_code")
	q.Set("forecast_hours", fmt.Sprint(c.Hours))
	q.Set("timezone", "America/Chicago")

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("open-meteo request: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		return nil, fmt.Errorf("open-meteo status %d: %s", resp.StatusCode, b)
	}
	return parse(io.LimitReader(resp.Body, 1<<20), c.Loc)
}

func parse(r io.Reader, loc *time.Location) ([]Hour, error) {
	var body struct {
		Hourly struct {
			Time   []string   `json:"time"`
			Temp   []*float64 `json:"temperature_2m"`
			Precip []*float64 `json:"precipitation"`
			Prob   []*float64 `json:"precipitation_probability"`
			Snow   []*float64 `json:"snowfall"`
			Code   []*float64 `json:"weather_code"`
		} `json:"hourly"`
	}
	if err := json.NewDecoder(r).Decode(&body); err != nil {
		return nil, fmt.Errorf("open-meteo decode: %w", err)
	}
	h := body.Hourly
	n := len(h.Time)
	if n == 0 {
		return nil, errors.New("open-meteo: no hourly data")
	}
	if len(h.Temp) != n || len(h.Precip) != n {
		return nil, fmt.Errorf("open-meteo: misaligned arrays (time=%d temp=%d precip=%d)", n, len(h.Temp), len(h.Precip))
	}
	out := make([]Hour, 0, n)
	for i, ts := range h.Time {
		t, err := time.ParseInLocation("2006-01-02T15:04", ts, loc)
		if err != nil {
			return nil, fmt.Errorf("open-meteo time %q: %w", ts, err)
		}
		if h.Temp[i] == nil || h.Precip[i] == nil {
			continue // model gap for this hour; don't invent it
		}
		hr := Hour{Time: t, TempC: *h.Temp[i], PrecipMM: *h.Precip[i],
			PrecipProbPct: at(h.Prob, i, -1), SnowCM: at(h.Snow, i, 0), WeatherCode: int(at(h.Code, i, -1))}
		if hr.PrecipMM < 0 || hr.TempC < -60 || hr.TempC > 60 {
			return nil, fmt.Errorf("open-meteo: implausible values at %s", ts)
		}
		out = append(out, hr)
	}
	if len(out) == 0 {
		return nil, errors.New("open-meteo: every hour had missing values")
	}
	return out, nil
}

func at(s []*float64, i int, def float64) float64 {
	if i < len(s) && s[i] != nil {
		return *s[i]
	}
	return def
}

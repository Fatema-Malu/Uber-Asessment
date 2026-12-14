package weather

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

const goodBody = `{"hourly":{
  "time":["2026-12-01T17:00","2026-12-01T18:00"],
  "temperature_2m":[2.5,2.1],
  "precipitation":[0.0,1.2],
  "precipitation_probability":[10,80],
  "snowfall":[0,0],
  "weather_code":[3,61]}}`

// TestForecastFailureHandling covers how the client behaves when Open-Meteo
// misbehaves: it must never return made-up data, and it must say how fresh
// the data it does return is.
func TestForecastFailureHandling(t *testing.T) {
	loc, _ := time.LoadLocation("America/Chicago")

	tests := []struct {
		name      string
		handler   http.HandlerFunc // Open-Meteo stand-in
		backup    http.HandlerFunc // MET Norway stand-in; nil means the backup is down too
		primed    bool             // a good forecast was fetched earlier
		staleBy   time.Duration
		want      Status
		wantHours int
		wantSrc   string
	}{
		{name: "healthy", handler: respond(200, goodBody), want: StatusLive, wantHours: 2, wantSrc: "Open-Meteo"},
		{name: "rate limited, backup answers", handler: respond(429, `{"reason":"Daily API request limit exceeded"}`), backup: respond(200, metNoBody), want: StatusLive, wantHours: 2, wantSrc: "MET Norway"},
		{name: "rate limited, backup down too", handler: respond(429, "limit"), backup: respond(500, "boom"), want: StatusUnavailable},
		{name: "server error, no cache", handler: respond(500, "boom"), want: StatusUnavailable},
		{name: "malformed json", handler: respond(200, `{"hourly":`), want: StatusUnavailable},
		{name: "misaligned arrays", handler: respond(200, `{"hourly":{"time":["2026-12-01T17:00"],"temperature_2m":[],"precipitation":[]}}`), want: StatusUnavailable},
		{name: "timeout", handler: slow(200 * time.Millisecond), want: StatusUnavailable},
		{name: "server error, recent cache", handler: respond(500, "boom"), primed: true, staleBy: time.Hour, want: StatusCached, wantHours: 2},
		{name: "server error, cache too old", handler: respond(500, "boom"), primed: true, staleBy: 4 * time.Hour, want: StatusUnavailable},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			now := time.Date(2026, 12, 1, 16, 30, 0, 0, loc)
			c := NewClient(loc)
			c.HTTP = &http.Client{Timeout: 50 * time.Millisecond}
			c.Now = func() time.Time { return now }

			backup := tc.backup
			if backup == nil {
				backup = respond(503, "down")
			}
			bsrv := httptest.NewServer(backup)
			defer bsrv.Close()
			c.BackupURL = bsrv.URL

			if tc.primed {
				good := httptest.NewServer(respond(200, goodBody))
				c.BaseURL = good.URL
				if f := c.Forecast(context.Background()); f.Status != StatusLive {
					t.Fatalf("priming failed: %+v", f)
				}
				good.Close()
				now = now.Add(tc.staleBy)
			}

			srv := httptest.NewServer(tc.handler)
			defer srv.Close()
			c.BaseURL = srv.URL

			f := c.Forecast(context.Background())
			if f.Status != tc.want {
				t.Fatalf("status = %s, want %s (err: %s)", f.Status, tc.want, f.Error)
			}
			if len(f.Hours) != tc.wantHours {
				t.Fatalf("hours = %d, want %d", len(f.Hours), tc.wantHours)
			}
			if tc.wantSrc != "" && f.Source != tc.wantSrc {
				t.Fatalf("source = %q, want %q", f.Source, tc.wantSrc)
			}
			if tc.want != StatusLive && f.Error == "" {
				t.Fatal("a degraded forecast must explain why")
			}
		})
	}
}

// metNoBody is a trimmed MET Norway response: two hourly steps, then a
// 6-hourly step without per-hour data, which must be skipped.
const metNoBody = `{"properties":{"timeseries":[
  {"time":"2026-12-01T23:00:00Z","data":{"instant":{"details":{"air_temperature":-2.0}},
   "next_1_hours":{"summary":{"symbol_code":"lightsnow"},"details":{"precipitation_amount":0.8}}}},
  {"time":"2026-12-02T00:00:00Z","data":{"instant":{"details":{"air_temperature":-2.4}},
   "next_1_hours":{"summary":{"symbol_code":"cloudy"},"details":{"precipitation_amount":0.0}}}},
  {"time":"2026-12-02T06:00:00Z","data":{"instant":{"details":{"air_temperature":-3.0}}}}]}}`

func respond(status int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}
}

func slow(d time.Duration) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(d):
		case <-r.Context().Done():
		}
		respond(200, goodBody)(w, r)
	}
}

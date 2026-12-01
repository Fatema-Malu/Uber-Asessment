// Command fetchdata builds the committed seed files in ./data from public sources.
//
// It is NOT needed to run the app: the outputs (data/trips_hourly.csv.gz and
// data/weather_hourly.csv.gz) are committed so the server can seed Postgres offline.
// Re-run it only to refresh or extend the historical window.
//
//	go run ./cmd/fetchdata -from 2025-11-01 -to 2026-11-01
//
// Trips: Chicago "Transportation Network Providers - Trips (2025-)" (Socrata id 6dvr-xwnh).
// The raw table has tens of millions of rows, so we never download trips: we ask
// Socrata to aggregate per (pickup community area, day, hour) one week at a time.
//
// Weather: Open-Meteo historical archive for one central Chicago point, hourly,
// in America/Chicago local time (same clock as the trip timestamps).
package main

import (
	"compress/gzip"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	tripsEndpoint   = "https://data.cityofchicago.org/resource/6dvr-xwnh.json"
	archiveEndpoint = "https://archive-api.open-meteo.com/v1/archive"
	chicagoLat      = 41.8781
	chicagoLon      = -87.6298
	pageLimit       = 50000
)

func main() {
	from := flag.String("from", "2025-11-01", "inclusive start date (YYYY-MM-DD, Chicago local)")
	to := flag.String("to", "2026-11-01", "exclusive end date (YYYY-MM-DD, Chicago local)")
	out := flag.String("out", "data", "output directory")
	workers := flag.Int("workers", 4, "concurrent weekly trip queries")
	skipTrips := flag.Bool("skip-trips", false, "only refresh weather")
	cachedOnly := flag.Bool("cached-only", false, "build trips from cached weeks only; skip (and report) weeks that are not cached")
	flag.Parse()

	start, err := time.Parse("2006-01-02", *from)
	must(err)
	end, err := time.Parse("2006-01-02", *to)
	must(err)
	if !end.After(start) {
		log.Fatal("-to must be after -from")
	}
	must(os.MkdirAll(*out, 0o755))

	ctx := context.Background()
	client := &http.Client{Timeout: 3 * time.Minute}

	if !*skipTrips {
		cacheDir := filepath.Join(*out, ".cache")
		must(os.MkdirAll(cacheDir, 0o755))
		rows := fetchTrips(ctx, client, start, end, *workers, cacheDir, *cachedOnly)
		must(writeTrips(filepath.Join(*out, "trips_hourly.csv.gz"), rows))
		log.Printf("trips: wrote %d hourly area rows", len(rows))
	}

	w, err := fetchWeather(ctx, client, start, end.AddDate(0, 0, -1))
	must(err)
	must(writeWeather(filepath.Join(*out, "weather_hourly.csv.gz"), w))
	log.Printf("weather: wrote %d hourly rows", len(w))
}

// ---------- trips ----------

type tripRow struct {
	Area     int
	HourTS   string // "2006-01-02T15:00:00" Chicago local
	Trips    int
	AvgFare  float64
	AvgMiles float64
}

type window struct{ from, to time.Time }

// split cuts [start, end) into consecutive windows of at most `days` days.
func split(start, end time.Time, days int) []window {
	var out []window
	for d := start; d.Before(end); d = d.AddDate(0, 0, days) {
		out = append(out, window{d, minTime(d.AddDate(0, 0, days), end)})
	}
	return out
}

// fetchTrips downloads every week concurrently. Finished weeks are cached in
// cacheDir, so a re-run after a failure only fetches what is still missing.
func fetchTrips(ctx context.Context, c *http.Client, start, end time.Time, workers int, cacheDir string, cachedOnly bool) []tripRow {
	jobs := make(chan window)
	var mu sync.Mutex
	var all []tripRow
	var wg sync.WaitGroup
	var failed []string

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for wk := range jobs {
				label := wk.from.Format("2006-01-02")
				path := filepath.Join(cacheDir, "trips-"+label+".csv.gz")
				rows, err := readTrips(path)
				if err != nil && !cachedOnly {
					rows, err = fetchWeek(ctx, c, wk, path)
				}
				mu.Lock()
				if err != nil {
					failed = append(failed, label)
					log.Printf("week %s FAILED: %v", label, err)
				} else {
					all = append(all, rows...)
					log.Printf("week %s: %d rows", label, len(rows))
				}
				mu.Unlock()
			}
		}()
	}
	for _, wk := range split(start, end, 7) {
		jobs <- wk
	}
	close(jobs)
	wg.Wait()

	switch {
	case len(failed) > 0 && cachedOnly:
		// Safe to skip: the analytical SQL only counts hours the trip data covers.
		log.Printf("WARNING: %d weeks not cached and left out: %s", len(failed), strings.Join(failed, ","))
	case len(failed) > 0:
		log.Fatalf("%d weeks failed (%s); re-run to fetch only those, or use -cached-only to skip them", len(failed), strings.Join(failed, ","))
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].HourTS != all[j].HourTS {
			return all[i].HourTS < all[j].HourTS
		}
		return all[i].Area < all[j].Area
	})
	return all
}

// fetchWeek downloads one week and caches it at path. Socrata sometimes times
// out aggregating a busy week, so a failed week is retried as seven one-day queries.
func fetchWeek(ctx context.Context, c *http.Client, wk window, path string) ([]tripRow, error) {
	rows, err := withRetry(2, func() ([]tripRow, error) { return fetchTripWindow(ctx, c, wk.from, wk.to) })
	if err != nil {
		log.Printf("week %s: %v; retrying day by day", wk.from.Format("2006-01-02"), err)
		rows = nil
		for _, day := range split(wk.from, wk.to, 1) {
			dayRows, err := withRetry(3, func() ([]tripRow, error) { return fetchTripWindow(ctx, c, day.from, day.to) })
			if err != nil {
				return nil, err
			}
			rows = append(rows, dayRows...)
		}
	}
	return rows, writeTrips(path, rows)
}

func fetchTripWindow(ctx context.Context, c *http.Client, from, to time.Time) ([]tripRow, error) {
	q := url.Values{}
	q.Set("$select", "pickup_community_area, date_trunc_ymd(trip_start_timestamp) AS d, "+
		"date_extract_hh(trip_start_timestamp) AS h, count(*) AS trips, avg(fare) AS avg_fare, avg(trip_miles) AS avg_miles")
	q.Set("$where", fmt.Sprintf("trip_start_timestamp >= '%s' AND trip_start_timestamp < '%s' AND pickup_community_area IS NOT NULL",
		from.Format("2006-01-02T15:04:05"), to.Format("2006-01-02T15:04:05")))
	q.Set("$group", "pickup_community_area, d, h")
	q.Set("$limit", strconv.Itoa(pageLimit))

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, tripsEndpoint+"?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	if tok := os.Getenv("SOCRATA_APP_TOKEN"); tok != "" {
		req.Header.Set("X-App-Token", tok)
	}
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 500))
		return nil, fmt.Errorf("socrata %d: %s", resp.StatusCode, b)
	}
	var raw []struct {
		Area     string `json:"pickup_community_area"`
		D        string `json:"d"`
		H        string `json:"h"`
		Trips    string `json:"trips"`
		AvgFare  string `json:"avg_fare"`
		AvgMiles string `json:"avg_miles"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, fmt.Errorf("decode: %w", err)
	}
	if len(raw) >= pageLimit {
		return nil, fmt.Errorf("hit page limit %d; shrink the window", pageLimit)
	}
	rows := make([]tripRow, 0, len(raw))
	for _, r := range raw {
		area, err1 := strconv.Atoi(r.Area)
		h, err2 := strconv.Atoi(r.H)
		n, err3 := strconv.Atoi(r.Trips)
		if err := errors.Join(err1, err2, err3); err != nil || len(r.D) < 10 {
			return nil, fmt.Errorf("bad row %+v: %v", r, err)
		}
		fare, _ := strconv.ParseFloat(r.AvgFare, 64)
		miles, _ := strconv.ParseFloat(r.AvgMiles, 64)
		rows = append(rows, tripRow{
			Area: area, HourTS: fmt.Sprintf("%sT%02d:00:00", r.D[:10], h),
			Trips: n, AvgFare: fare, AvgMiles: miles,
		})
	}
	return rows, nil
}

func writeTrips(path string, rows []tripRow) error {
	return writeGzCSV(path, []string{"community_area", "hour_ts", "trips", "avg_fare", "avg_miles"}, func(w *csv.Writer) error {
		for _, r := range rows {
			if err := w.Write([]string{strconv.Itoa(r.Area), r.HourTS, strconv.Itoa(r.Trips),
				strconv.FormatFloat(r.AvgFare, 'f', 2, 64), strconv.FormatFloat(r.AvgMiles, 'f', 2, 64)}); err != nil {
				return err
			}
		}
		return nil
	})
}

func readTrips(path string) ([]tripRow, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	recs, err := csv.NewReader(gz).ReadAll()
	if err != nil || len(recs) == 0 {
		return nil, fmt.Errorf("read %s: %v", path, err)
	}
	rows := make([]tripRow, 0, len(recs)-1)
	for _, r := range recs[1:] {
		area, err1 := strconv.Atoi(r[0])
		n, err2 := strconv.Atoi(r[2])
		fare, err3 := strconv.ParseFloat(r[3], 64)
		miles, err4 := strconv.ParseFloat(r[4], 64)
		if err := errors.Join(err1, err2, err3, err4); err != nil {
			return nil, fmt.Errorf("read %s: %w", path, err)
		}
		rows = append(rows, tripRow{Area: area, HourTS: r[1], Trips: n, AvgFare: fare, AvgMiles: miles})
	}
	return rows, nil
}

// ---------- weather ----------

type weatherRow struct {
	HourTS   string
	TempC    float64
	PrecipMM float64
	SnowCM   float64
	WindKmh  float64
	Code     int
}

func fetchWeather(ctx context.Context, c *http.Client, start, endIncl time.Time) ([]weatherRow, error) {
	q := url.Values{}
	q.Set("latitude", fmt.Sprint(chicagoLat))
	q.Set("longitude", fmt.Sprint(chicagoLon))
	q.Set("start_date", start.Format("2006-01-02"))
	q.Set("end_date", endIncl.Format("2006-01-02"))
	q.Set("hourly", "temperature_2m,precipitation,snowfall,wind_speed_10m,weather_code")
	q.Set("timezone", "America/Chicago")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, archiveEndpoint+"?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 500))
		return nil, fmt.Errorf("open-meteo archive %d: %s", resp.StatusCode, b)
	}
	var body struct {
		Hourly struct {
			Time   []string   `json:"time"`
			Temp   []*float64 `json:"temperature_2m"`
			Precip []*float64 `json:"precipitation"`
			Snow   []*float64 `json:"snowfall"`
			Wind   []*float64 `json:"wind_speed_10m"`
			Code   []*float64 `json:"weather_code"`
		} `json:"hourly"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, err
	}
	h := body.Hourly
	out := make([]weatherRow, 0, len(h.Time))
	seen := map[string]bool{}
	for i, t := range h.Time {
		if i >= len(h.Temp) || i >= len(h.Precip) || h.Temp[i] == nil || h.Precip[i] == nil {
			continue // archive gaps: skip rather than invent values
		}
		ts := t + ":00" // "2025-11-01T00:00" -> seconds
		if seen[ts] {
			continue // DST fall-back produces a repeated local hour; keep the first
		}
		seen[ts] = true
		out = append(out, weatherRow{
			HourTS: ts, TempC: *h.Temp[i], PrecipMM: *h.Precip[i],
			SnowCM: deref(h.Snow, i), WindKmh: deref(h.Wind, i), Code: int(deref(h.Code, i)),
		})
	}
	if len(out) == 0 {
		return nil, errors.New("open-meteo archive returned no hourly rows")
	}
	return out, nil
}

func writeWeather(path string, rows []weatherRow) error {
	return writeGzCSV(path, []string{"hour_ts", "temp_c", "precip_mm", "snow_cm", "wind_kmh", "weather_code"}, func(w *csv.Writer) error {
		for _, r := range rows {
			if err := w.Write([]string{r.HourTS, f1(r.TempC), f1(r.PrecipMM), f1(r.SnowCM), f1(r.WindKmh), strconv.Itoa(r.Code)}); err != nil {
				return err
			}
		}
		return nil
	})
}

// ---------- helpers ----------

func writeGzCSV(path string, header []string, body func(*csv.Writer) error) error {
	tmp := path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	gz := gzip.NewWriter(f)
	w := csv.NewWriter(gz)
	if err := w.Write(header); err != nil {
		f.Close()
		return err
	}
	if err := body(w); err != nil {
		f.Close()
		return err
	}
	w.Flush()
	if err := errors.Join(w.Error(), gz.Close(), f.Close()); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func withRetry[T any](attempts int, fn func() (T, error)) (T, error) {
	var zero T
	var err error
	for i := 0; i < attempts; i++ {
		var v T
		if v, err = fn(); err == nil {
			return v, nil
		}
		time.Sleep(time.Duration(5*(i+1)) * time.Second)
	}
	return zero, err
}

func deref(s []*float64, i int) float64 {
	if i < len(s) && s[i] != nil {
		return *s[i]
	}
	return 0
}

func f1(v float64) string { return strconv.FormatFloat(v, 'f', 1, 64) }

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

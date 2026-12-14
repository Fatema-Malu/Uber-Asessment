package weather

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// fetchMetNo reads the MET Norway "locationforecast" compact feed.
// Its times are UTC, it gives rain/snow as one amount plus a symbol such as
// "lightsnow", and it has no precipitation probability (reported as -1, unknown).
func (c *Client) fetchMetNo(ctx context.Context) ([]Hour, error) {
	q := url.Values{}
	q.Set("lat", fmt.Sprintf("%.4f", c.Lat))
	q.Set("lon", fmt.Sprintf("%.4f", c.Lon))

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BackupURL+"?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", c.UserAgent)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("met norway request: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		return nil, fmt.Errorf("met norway status %d: %s", resp.StatusCode, b)
	}
	return parseMetNo(io.LimitReader(resp.Body, 2<<20), c.Loc, c.Hours)
}

func parseMetNo(r io.Reader, loc *time.Location, hours int) ([]Hour, error) {
	var body struct {
		Properties struct {
			Timeseries []struct {
				Time time.Time `json:"time"`
				Data struct {
					Instant struct {
						Details struct {
							Temp *float64 `json:"air_temperature"`
						} `json:"details"`
					} `json:"instant"`
					Next1h *struct {
						Summary struct {
							Symbol string `json:"symbol_code"`
						} `json:"summary"`
						Details struct {
							Precip *float64 `json:"precipitation_amount"`
						} `json:"details"`
					} `json:"next_1_hours"`
				} `json:"data"`
			} `json:"timeseries"`
		} `json:"properties"`
	}
	if err := json.NewDecoder(r).Decode(&body); err != nil {
		return nil, fmt.Errorf("met norway decode: %w", err)
	}

	var out []Hour
	for _, ts := range body.Properties.Timeseries {
		d := ts.Data
		if d.Next1h == nil || d.Instant.Details.Temp == nil || d.Next1h.Details.Precip == nil {
			continue // later steps are 6-hourly, without per-hour data
		}
		h := Hour{
			Time:          ts.Time.In(loc),
			TempC:         *d.Instant.Details.Temp,
			PrecipMM:      *d.Next1h.Details.Precip,
			PrecipProbPct: -1,
			WeatherCode:   -1,
		}
		if s := d.Next1h.Summary.Symbol; strings.Contains(s, "snow") || strings.Contains(s, "sleet") {
			h.SnowCM = h.PrecipMM // roughly 1 mm of melted water ≈ 1 cm of snow
		}
		if h.PrecipMM < 0 || h.TempC < -60 || h.TempC > 60 {
			return nil, fmt.Errorf("met norway: implausible values at %s", ts.Time)
		}
		out = append(out, h)
		if len(out) == hours {
			break
		}
	}
	if len(out) == 0 {
		return nil, errors.New("met norway: no hourly data")
	}
	return out, nil
}

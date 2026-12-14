package engine

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/Fatema-Malu/Uber-Asessment/internal/store"
	"github.com/Fatema-Malu/Uber-Asessment/internal/weather"
)

// Data is the storage the service needs (implemented by *store.Store).
type Data interface {
	RankAreas(ctx context.Context, p store.RankParams) ([]store.AreaScore, error)
	AreaProfile(ctx context.Context, area, isoDow int) ([]store.HourProfile, error)
	History(ctx context.Context) (store.HistoryInfo, error)
	LogRecommendation(ctx context.Context, e store.LogEntry) error
}

// Service gathers inputs (forecast + SQL rankings), calls Decide, and logs the result.
type Service struct {
	data    Data
	weather weather.Provider
	loc     *time.Location
	cfg     Config
	log     *slog.Logger
	now     func() time.Time

	ranks    memo[store.RankParams, []store.AreaScore]
	profiles memo[[2]int, []store.HourProfile]
	history  memo[struct{}, store.HistoryInfo]
}

func NewService(d Data, w weather.Provider, loc *time.Location, cfg Config, log *slog.Logger) *Service {
	return &Service{data: d, weather: w, loc: loc, cfg: cfg, log: log, now: time.Now}
}

// Recommend produces the current recommendation. scenario is "" for live
// weather, or dry|rain|snow|cold to simulate clearly labelled conditions.
func (s *Service) Recommend(ctx context.Context, scenario string) (Recommendation, error) {
	now := s.now().In(s.loc)
	fc, err := s.forecast(ctx, scenario, now)
	if err != nil {
		return Recommendation{}, err
	}
	hist, err := s.history.get(struct{}{}, func() (store.HistoryInfo, error) { return s.loadHistory(ctx) })
	if err != nil {
		return Recommendation{}, err
	}
	window, nextWet, err := s.outlook(ctx, fc, now.Truncate(time.Hour))
	if err != nil {
		return Recommendation{}, err
	}

	rec := Decide(Input{Now: now, Weather: fc, Window: window, NextWet: nextWet, History: hist, Config: s.cfg})
	s.attachProfile(ctx, &rec, window)
	s.audit(ctx, rec)
	return rec, nil
}

func (s *Service) loadHistory(ctx context.Context) (store.HistoryInfo, error) {
	h, err := s.data.History(ctx)
	// TIMESTAMP columns hold Chicago wall-clock time; give them the right zone.
	h.From, h.To = wallClock(h.From, s.loc), wallClock(h.To, s.loc)
	return h, err
}

func wallClock(t time.Time, loc *time.Location) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), 0, loc)
}

func (s *Service) forecast(ctx context.Context, scenario string, now time.Time) (weather.Forecast, error) {
	if scenario == "" {
		fc := s.weather.Forecast(ctx)
		if fc.Status != weather.StatusLive {
			s.log.Warn("live forecast not available", "status", fc.Status, "err", fc.Error)
		}
		return fc, nil
	}
	fc, ok := Simulate(scenario, now, 24)
	if !ok {
		return fc, fmt.Errorf("%w %q (use dry, rain, snow or cold)", ErrUnknownScenario, scenario)
	}
	return fc, nil
}

// outlook scores each hour of the look-ahead window, plus the first non-dry hour
// after it. Without a forecast the window is scored as "dry" so the operator
// still sees the normal pattern; Decide will refuse to recommend on it.
func (s *Service) outlook(ctx context.Context, fc weather.Forecast, start time.Time) ([]HourOutlook, *HourOutlook, error) {
	byHour := make(map[time.Time]weather.Hour, len(fc.Hours))
	for _, h := range fc.Hours {
		byHour[h.Time.In(s.loc).Truncate(time.Hour)] = h
	}
	available := fc.Status != weather.StatusUnavailable

	var window []HourOutlook
	for i := 1; i <= s.cfg.WindowHours; i++ {
		t := start.Add(time.Duration(i) * time.Hour)
		h, ok := byHour[t]
		if !available {
			h, ok = weather.Hour{Time: t, PrecipProbPct: -1}, true
		}
		if !ok {
			continue
		}
		o, err := s.score(ctx, t, h)
		if err != nil {
			return nil, nil, err
		}
		window = append(window, o)
	}

	if !available {
		return window, nil, nil
	}
	windowEnd := start.Add(time.Duration(s.cfg.WindowHours) * time.Hour)
	for _, h := range fc.Hours {
		t := h.Time.In(s.loc).Truncate(time.Hour)
		if t.After(windowEnd) && Classify(h) != CondDry {
			o, err := s.score(ctx, t, h)
			return window, &o, err
		}
	}
	return window, nil, nil
}

func (s *Service) score(ctx context.Context, t time.Time, h weather.Hour) (HourOutlook, error) {
	p := store.RankParams{
		ISODow: isoDow(t), Hour: t.Hour(), Condition: Classify(h),
		MinTypical: s.cfg.MinTypicalTrips, Shrinkage: s.cfg.Shrinkage, HourBand: s.cfg.HourBand,
	}
	scores, err := s.ranks.get(p, func() ([]store.AreaScore, error) {
		begin := time.Now()
		v, err := s.data.RankAreas(ctx, p)
		s.log.Info("ranked areas", "dow", p.ISODow, "hour", p.Hour, "cond", p.Condition, "took", time.Since(begin).Round(time.Millisecond))
		return v, err
	})
	return HourOutlook{Time: t, Forecast: h, Condition: p.Condition, Scores: scores}, err
}

// attachProfile adds the 24-hour demand curve of the recommended area (or the
// top candidate) and its expected demand in the window, for the chart.
// Best-effort: the recommendation stands without it.
func (s *Service) attachProfile(ctx context.Context, rec *Recommendation, window []HourOutlook) {
	if len(rec.Evidence.Candidates) == 0 || len(rec.Evidence.Window) == 0 {
		return
	}
	area, day := rec.Evidence.Candidates[0].Area, rec.Evidence.Window[0].Time
	if rec.Area != nil {
		area, day = *rec.Area, *rec.TargetHour
	}
	key := [2]int{area.ID, isoDow(day)}
	prof, err := s.profiles.get(key, func() ([]store.HourProfile, error) { return s.data.AreaProfile(ctx, key[0], key[1]) })
	if err != nil {
		s.log.Warn("area profile failed", "err", err)
		return
	}
	rec.Evidence.Profile = prof
	rec.Evidence.ProfileTitle = area.Name + " on a typical " + day.Format("Monday")
	rec.Evidence.ProfileExpected = expectedFor(area.ID, window)
}

// expectedFor pulls one area's expected demand out of each window hour's ranking.
func expectedFor(area int, window []HourOutlook) []ExpectedPoint {
	var out []ExpectedPoint
	for _, h := range window {
		for _, sc := range h.Scores {
			if sc.Area == area {
				out = append(out, ExpectedPoint{Time: h.Time, Hour: h.Time.Hour(), Trips: sc.ExpectedTrips})
				break
			}
		}
	}
	return out
}

// audit records what was recommended. Never fails the request.
func (s *Service) audit(ctx context.Context, rec Recommendation) {
	e := store.LogEntry{Action: rec.Action, Confidence: strings.ToLower(rec.Confidence.Level), WeatherStatus: string(rec.Evidence.WeatherStatus), Payload: rec}
	if len(rec.Evidence.Window) > 0 {
		e.TargetHour = rec.Evidence.Window[0].Time
	}
	if rec.Action == ActionReposition {
		e.TargetHour, e.Area = *rec.TargetHour, &rec.Area.ID
		e.ExpectedTrips, e.TypicalTrips = &rec.Metrics.ExpectedTrips, &rec.Metrics.TypicalTrips
	}
	if err := s.data.LogRecommendation(ctx, e); err != nil {
		s.log.Warn("could not log recommendation", "err", err)
	}
}

// isoDow converts Go's Sunday=0 weekday to ISO 1=Mon … 7=Sun (Postgres ISODOW).
func isoDow(t time.Time) int {
	if wd := int(t.Weekday()); wd != 0 {
		return wd
	}
	return 7
}

// Package engine turns ranked area outlooks and the live forecast into exactly
// one recommendation, with reasons, confidence and what could make it wrong.
//
// Decide is pure (no I/O, no clock) so the business rules are easy to test and
// explain; Service gathers its inputs.
package engine

import (
	"fmt"
	"math"

	"github.com/Fatema-Malu/Uber-Asessment/internal/store"
	"github.com/Fatema-Malu/Uber-Asessment/internal/weather"
)

const hourFmt = "3 PM"

// Decide picks the one action to take now.
func Decide(in Input) Recommendation {
	rec := Recommendation{
		GeneratedAt: in.Now,
		Config:      in.Config,
		Risks:       structuralRisks(in.History),
		Evidence: Evidence{
			WeatherStatus: in.Weather.Status,
			WeatherError:  in.Weather.Error,
			FetchedAt:     in.Weather.FetchedAt,
			History:       in.History,
			Window:        windowHours(in.Window),
		},
	}
	if len(in.Window) > 0 {
		rec.Evidence.Candidates = candidates(in.Window[0].Scores)
	}

	if in.Weather.Status == weather.StatusUnavailable || len(in.Window) == 0 {
		return insufficient(rec, "live weather is unavailable",
			"The forecast service could not be reached and there is no recent cached forecast. Without current conditions we can't tell whether demand will depart from normal. Use the normal pattern below and check another weather source.",
			"No live or recent weather forecast.")
	}

	best, top, act := pick(in.Config, in.Window)
	if top == nil {
		return insufficient(rec, "not enough history for the coming hours",
			fmt.Sprintf("No community area reaches the noise floor of %d typical trips/hour at this time of week.", in.Config.MinTypicalTrips),
			"No baseline data for the window.")
	}

	rec.Evidence.Candidates = candidates(best.Scores)
	rec.Metrics = metricsFor(best.Condition, top)
	rec.Confidence = confidence(in, best, top)
	rec.Risks = append(situationalRisks(in, best, top), rec.Risks...)

	if act {
		return reposition(rec, in, best, top)
	}
	return hold(rec, in, best, top)
}

// pick returns the largest expected gap (hour and area) that clears both action
// thresholds, with act=true. If none does, it returns the largest gap overall,
// with act=false, so a hold can explain what came closest.
func pick(cfg Config, window []HourOutlook) (*HourOutlook, *store.AreaScore, bool) {
	var actHour, gapHour *HourOutlook
	var actScore, gapScore *store.AreaScore
	for i := range window {
		h := &window[i]
		for j := range h.Scores {
			s := &h.Scores[j]
			if gapScore == nil || s.ExcessTrips > gapScore.ExcessTrips {
				gapHour, gapScore = h, s
			}
			if shouldAct(cfg, h, s) && (actScore == nil || s.ExcessTrips > actScore.ExcessTrips) {
				actHour, actScore = h, s
			}
		}
	}
	if actScore != nil {
		return actHour, actScore, true
	}
	return gapHour, gapScore, false
}

func shouldAct(cfg Config, h *HourOutlook, s *store.AreaScore) bool {
	return h.Condition != CondDry && s.ExcessTrips >= cfg.MinExcessTrips && liftPct(s.Lift) >= cfg.MinLiftPct
}

func insufficient(rec Recommendation, why, summary, reason string) Recommendation {
	rec.Action = ActionInsufficientData
	rec.Headline = "No confident recommendation: " + why
	rec.Summary = summary
	rec.Why = []string{summary}
	rec.Confidence = Confidence{Level: "low", Reasons: []string{reason}}
	return rec
}

func reposition(rec Recommendation, in Input, h *HourOutlook, s *store.AreaScore) Recommendation {
	area := areaRef(s.Area)
	at := h.Time.Format(hourFmt)
	lift := liftPct(s.Lift)

	rec.Action = ActionReposition
	rec.Area = &area
	rec.TargetHour = &h.Time
	rec.LeadMinutes = int(math.Round(h.Time.Sub(in.Now).Minutes()))
	rec.ExtraDrivers = int(math.Ceil(s.ExcessTrips / in.Config.TripsPerDriverHour))
	rec.Headline = fmt.Sprintf("Move ~%d extra drivers into %s before %s", rec.ExtraDrivers, area.Name, at)
	rec.Summary = fmt.Sprintf("%s is forecast at %s. In past %s hours %s ran %+.0f%% above normal, so we expect about %.0f trips versus a typical %.0f: roughly %.0f extra trips with no extra supply planned.",
		capitalize(ConditionLabel(h.Condition)), at, h.Condition, area.Name, lift, s.ExpectedTrips, s.TypicalTrips, s.ExcessTrips)
	rec.Why = []string{
		fmt.Sprintf("Forecast for %s: %s (%.1f mm precipitation, %s chance).", at, ConditionLabel(h.Condition), h.Forecast.PrecipMM, probText(h.Forecast.PrecipProbPct)),
		fmt.Sprintf("Normal for a %s at this hour: %.0f trips (most weeks %.0f–%.0f, %d dry weeks observed).", h.Time.Format("Monday"), s.TypicalTrips, s.P10Trips, s.P90Trips, s.BaselineN),
		fmt.Sprintf("Learned %s effect for %s: %+.0f%% from %d past hours near this time (city-wide %+.0f%%).", h.Condition, area.Name, lift, s.LiftSamples, liftPct(s.CityLift)),
		fmt.Sprintf("Largest gap in the next %d hours among areas clearing both bars (≥ %.0f extra trips and ≥ %.0f%%), ranked by extra trips so small areas don't crowd out busy ones.", in.Config.WindowHours, in.Config.MinExcessTrips, in.Config.MinLiftPct),
		fmt.Sprintf("At ~%.0f trips per driver-hour, covering the gap needs about %d drivers.", in.Config.TripsPerDriverHour, rec.ExtraDrivers),
	}
	rec.StandDown = fmt.Sprintf("the %s drops out of the forecast for %s on the next refresh, or live supply in %s is already above normal.", h.Condition, at, area.Name)
	return rec
}

func hold(rec Recommendation, in Input, h *HourOutlook, s *store.AreaScore) Recommendation {
	rec.Action = ActionHold
	rec.NextWatch = nextWatch(in.NextWet)

	if allDry(in.Window) {
		busiest := busiestTypical(in.Window[0].Scores)
		rec.Headline = fmt.Sprintf("No intervention needed: normal conditions through %s", in.Window[len(in.Window)-1].Time.Format(hourFmt))
		rec.Summary = fmt.Sprintf("The forecast is dry and mild for the next %d hours, so demand should follow its usual %s pattern, which standard supply planning already covers. Incentives now would spend money without a demand shock to absorb.",
			in.Config.WindowHours, in.Now.Format("Monday"))
		rec.Why = []string{
			"No rain, snow or extreme cold in the look-ahead window.",
			fmt.Sprintf("Busiest area next hour is %s at a normal %.0f trips (usual range %.0f–%.0f).", AreaName(busiest.Area), busiest.TypicalTrips, busiest.P10Trips, busiest.P90Trips),
			"An intervention only pays off when conditions push demand away from its weekly pattern.",
		}
		return rec
	}

	rec.Headline = fmt.Sprintf("Hold: %s expected, but the demand effect is too small to act on", ConditionLabel(h.Condition))
	rec.Summary = fmt.Sprintf("The biggest expected gap is %s at %s: %+.0f trips (%+.0f%%) against a normal of %.0f. That is below the action threshold of %.0f extra trips and %.0f%%, so existing supply should absorb it.",
		AreaName(s.Area), h.Time.Format(hourFmt), s.ExcessTrips, liftPct(s.Lift), s.TypicalTrips, in.Config.MinExcessTrips, in.Config.MinLiftPct)
	rec.Why = []string{
		fmt.Sprintf("Forecast for %s: %s.", h.Time.Format(hourFmt), ConditionLabel(h.Condition)),
		fmt.Sprintf("Historically this moves %s demand by %+.0f%% at this time (%d samples).", AreaName(s.Area), liftPct(s.Lift), s.LiftSamples),
		"Below threshold: an incentive would likely cost more than the extra trips it serves.",
	}
	return rec
}

func nextWatch(h *HourOutlook) *Watch {
	if h == nil || len(h.Scores) == 0 {
		return nil
	}
	s := h.Scores[0]
	return &Watch{Time: h.Time, Condition: h.Condition, Area: areaRef(s.Area), ExcessTrips: s.ExcessTrips}
}

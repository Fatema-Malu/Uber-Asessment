// Package engine turns ranked area outlooks and the live forecast into exactly
// one recommendation, with reasons, confidence and what could make it wrong.
//
// Decide is pure (no I/O, no clock) so the business rules are easy to test and
// explain; Service gathers its inputs.
package engine

import (
	"fmt"
	"math"
	"time"

	"github.com/Fatema-Malu/Uber-Asessment/internal/store"
	"github.com/Fatema-Malu/Uber-Asessment/internal/weather"
)

const hourFmt = "3 PM"

// Decide picks the one action to take now.
func Decide(in Input) Recommendation {
	rec := Recommendation{
		GeneratedAt: in.Now,
		Why:         []string{},
		Confidence:  Confidence{Reasons: []string{}},
		Notice:      notice(in.Weather),
		Risks:       structuralRisks(),
		Sources:     sources(in.History, in.Weather),
		Rules:       rules(in.Config),
		Scenarios:   scenarios,
		Evidence: Evidence{
			WeatherStatus: in.Weather.Status,
			WeatherError:  in.Weather.Error,
			FetchedAt:     in.Weather.FetchedAt,
			Window:        windowHours(in.Window, in.Weather.Status != weather.StatusUnavailable),
			Candidates:    []Candidate{},
		},
	}

	if in.Weather.Status == weather.StatusUnavailable || len(in.Window) == 0 {
		return insufficient(rec, in, "No recommendation without live weather",
			"The forecast service is unreachable, so we can't tell whether demand will leave its normal pattern.")
	}
	best, top, act := pick(in.Config, in.Window)
	if top == nil {
		return insufficient(rec, in, "No recommendation for these hours",
			fmt.Sprintf("No area reaches %d typical trips an hour at this time of week.", in.Config.MinTypicalTrips))
	}

	selected := 0 // mark an area in the ranking only when it is the recommendation
	if act {
		selected = top.Area
	}
	rec.Evidence.Candidates = candidates(best.Scores, selected)
	rec.Metrics = &Metrics{TypicalTrips: top.TypicalTrips, ExpectedTrips: top.ExpectedTrips}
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

func insufficient(rec Recommendation, in Input, headline, summary string) Recommendation {
	rec.Action = ActionInsufficientData
	rec.Kicker = "No call"
	rec.Headline = headline
	rec.Summary = summary
	rec.Confidence.Level = "Low"
	rec.Figures = []Figure{{Label: "Confidence", Value: "Low"}}
	if len(in.Window) > 0 {
		rec.Evidence.Candidates = candidates(in.Window[0].Scores, 0)
	}
	return rec
}

func reposition(rec Recommendation, in Input, h *HourOutlook, s *store.AreaScore) Recommendation {
	area := areaRef(s.Area)
	at := h.Time.Format(hourFmt)
	lift := liftPct(s.Lift)
	drivers := int(math.Ceil(s.ExcessTrips / in.Config.TripsPerDriverHour))

	rec.Action = ActionReposition
	rec.Area, rec.TargetHour, rec.ExtraDrivers = &area, &h.Time, drivers
	rec.Kicker = "Act before " + at
	rec.Headline = fmt.Sprintf("Move %d drivers into %s", drivers, area.Name)
	rec.Summary = fmt.Sprintf("%s at %s usually lifts demand here by %.0f%%: about %s trips against a normal %s.",
		capitalize(ConditionLabel(h.Condition)), at, lift, num(s.ExpectedTrips), num(s.TypicalTrips))
	rec.Figures = []Figure{
		{Label: "Drivers", Value: fmt.Sprint(drivers), Note: fmt.Sprintf("at %.0f trips per driver-hour", in.Config.TripsPerDriverHour)},
		{Label: "Deadline", Value: at, Note: "in " + duration(h.Time.Sub(in.Now))},
		{Label: "Expected", Value: num(s.ExpectedTrips), Note: "normal " + num(s.TypicalTrips)},
		{Label: "Weather effect", Value: signedPct(lift), Note: fmt.Sprintf("%d similar hours", s.LiftSamples)},
		{Label: "Confidence", Value: rec.Confidence.Level},
	}
	forecast := fmt.Sprintf("Forecast for %s: %s", at, ConditionLabel(h.Condition))
	if isWet(h.Condition) { // precipitation chance means nothing for extreme cold
		forecast += fmt.Sprintf(", %s chance", probText(h.Forecast.PrecipProbPct))
	}
	rec.Why = []string{
		forecast + ".",
		fmt.Sprintf("A normal %s at %s sees %s trips (%s–%s over %d weeks).", h.Time.Format("Monday"), at, num(s.TypicalTrips), num(s.P10Trips), num(s.P90Trips), s.BaselineN),
		fmt.Sprintf("%s has lifted %s by %.0f%% across %d similar hours (city-wide %s).", capitalize(ConditionLabel(h.Condition)), area.Name, lift, s.LiftSamples, signedPct(liftPct(s.CityLift))),
		fmt.Sprintf("Largest gap that clears both bars: %.0f+ extra trips and %.0f%%+.", in.Config.MinExcessTrips, in.Config.MinLiftPct),
	}
	rec.StandDown = fmt.Sprintf("Stand down if the %s drops out of the %s forecast, or %s already has extra drivers.", ConditionLabel(h.Condition), at, area.Name)
	return rec
}

func hold(rec Recommendation, in Input, h *HourOutlook, s *store.AreaScore) Recommendation {
	rec.Action = ActionHold
	rec.Kicker = "No action"
	rec.Watch = watch(in.NextWet)
	last := in.Window[len(in.Window)-1].Time

	if allDry(in.Window) {
		busy := busiestTypical(in.Window[0].Scores)
		rec.Headline = "Hold. Conditions are normal through " + last.Format(hourFmt)
		rec.Summary = fmt.Sprintf("Dry, mild weather for the next %d hours. Demand should follow its usual %s pattern.", in.Config.WindowHours, in.Now.Format("Monday"))
		rec.Figures = []Figure{
			{Label: "Busiest area", Value: AreaName(busy.Area), Note: num(busy.TypicalTrips) + " trips next hour"},
			{Label: "Usual range", Value: num(busy.P10Trips) + "–" + num(busy.P90Trips), Note: "trips, same hour"},
			{Label: "Confidence", Value: rec.Confidence.Level},
		}
		rec.Why = []string{
			"No rain, snow or extreme cold forecast before " + last.Add(time.Hour).Format(hourFmt) + ".",
			fmt.Sprintf("Busiest area next hour is %s, within its usual range.", AreaName(busy.Area)),
		}
		return rec
	}

	what := "the " + ConditionLabel(h.Condition)
	if h.Condition == CondDry {
		what = "the forecast"
	}
	rec.Headline = fmt.Sprintf("Hold. %s won't move demand enough", capitalize(what))
	rec.Summary = fmt.Sprintf("Largest gap is %s at %s: %s trips (%s), under the %.0f-trip and %.0f%% bars.",
		AreaName(s.Area), h.Time.Format(hourFmt), signedNum(s.ExcessTrips), signedPct(liftPct(s.Lift)), in.Config.MinExcessTrips, in.Config.MinLiftPct)
	rec.Figures = []Figure{
		{Label: "Largest gap", Value: signedNum(s.ExcessTrips), Note: AreaName(s.Area) + ", " + h.Time.Format(hourFmt)},
		{Label: "Weather effect", Value: signedPct(liftPct(s.Lift)), Note: fmt.Sprintf("%d similar hours", s.LiftSamples)},
		{Label: "Confidence", Value: rec.Confidence.Level},
	}
	rec.Why = []string{
		fmt.Sprintf("Forecast for %s: %s.", h.Time.Format(hourFmt), ConditionLabel(h.Condition)),
		fmt.Sprintf("Historically this moves %s by %s at this time.", AreaName(s.Area), signedPct(liftPct(s.Lift))),
		"Existing supply should absorb a gap this size.",
	}
	return rec
}

func watch(h *HourOutlook) string {
	if h == nil || len(h.Scores) == 0 {
		return ""
	}
	s := h.Scores[0]
	return fmt.Sprintf("Watch %s: %s forecast; %s would see %s trips.",
		h.Time.Format("Mon 3 PM"), ConditionLabel(h.Condition), AreaName(s.Area), signedNum(s.ExcessTrips))
}

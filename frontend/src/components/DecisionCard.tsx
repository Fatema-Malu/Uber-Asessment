import type { Recommendation } from "../lib/api";
import { conditionLabel, formatDayHour, signedPct, signedTrips, trips } from "../lib/format";
import { ConfidenceBadge } from "./ui/ConfidenceBadge";
import { Stat } from "./ui/Stat";

const eyebrow: Record<Recommendation["action"], string> = {
  reposition: "Recommended action",
  hold: "No intervention needed",
  insufficient_data: "No confident recommendation",
};

/** The hero: the single action, the headline numbers and the confidence. */
export function DecisionCard({ rec }: { rec: Recommendation }) {
  const m = rec.metrics;
  return (
    <section className={`decision decision-${rec.action}`} aria-live="polite">
      <div className="decision-top">
        <span className="eyebrow">{eyebrow[rec.action]}</span>
        <ConfidenceBadge level={rec.confidence.level} />
      </div>
      <h2 className="headline">{rec.headline}</h2>
      <p className="summary">{rec.summary}</p>

      {rec.action === "reposition" && m && (
        <div className="stats">
          <Stat label="Extra drivers" value={`~${rec.extra_drivers}`} hint={`at ${rec.config.trips_per_driver_hour} trips/driver-hour`} />
          <Stat label="Lead time" value={`${rec.lead_minutes} min`} hint="until the target hour" />
          <Stat label="Expected trips" value={trips(m.expected_trips)} hint={`normal ${trips(m.typical_trips)} (${trips(m.p10_trips)}–${trips(m.p90_trips)})`} />
          <Stat label={`${conditionLabel[m.condition]} effect`} value={signedPct(m.lift_pct)} hint={`${signedTrips(m.excess_trips)} trips · ${m.lift_samples} past hours`} />
        </div>
      )}

      {rec.stand_down && <p className="callout"><strong>Stand down if:</strong> {rec.stand_down}</p>}
      {rec.next_watch && (
        <p className="callout">
          <strong>Watch next:</strong> {conditionLabel[rec.next_watch.condition].toLowerCase()} forecast {formatDayHour(rec.next_watch.time)}.
          {" "}{rec.next_watch.area.name} would be the area to watch ({signedTrips(rec.next_watch.excess_trips)} trips vs normal).
        </p>
      )}
    </section>
  );
}

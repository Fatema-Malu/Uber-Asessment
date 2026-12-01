import type { Recommendation } from "../lib/api";
import { formatDate, trips } from "../lib/format";

/** Data provenance and the decision rules, so nothing about the call is hidden. */
export function Footer({ rec }: { rec: Recommendation }) {
  const { history } = rec.evidence;
  const c = rec.config;
  return (
    <footer className="footer muted">
      <p>
        History: City of Chicago TNP trips, {formatDate(history.from)} – {formatDate(history.to)},{" "}
        {trips(history.total_trips)} trips across {history.areas} community areas. Live weather: Open-Meteo.
      </p>
      <p>
        Rules: act when an area expects ≥ {c.min_excess_trips} extra trips/hour and ≥ {c.min_lift_pct}% above normal within the next{" "}
        {c.window_hours} hours; areas under {c.min_typical_trips} typical trips/hour are ignored.
      </p>
    </footer>
  );
}

import type { Evidence } from "../lib/api";
import { formatClock } from "../lib/format";

/** Explains, prominently, when the weather behind the recommendation is not live. */
export function StatusBanner({ evidence }: { evidence: Evidence }) {
  const { weather_status: status, weather_error: error, weather_fetched_at: fetchedAt } = evidence;
  if (status === "live") return null;

  const message = {
    simulated: "Simulated weather — a what-if view. Do not act on this recommendation.",
    cached: `Live weather refresh failed; using the forecast from ${formatClock(fetchedAt)}. Confidence is reduced.`,
    unavailable: "Live weather is unavailable, so no intervention is recommended. Normal demand is shown for reference.",
  }[status];

  return (
    <div className={`banner banner-${status}`} role="status">
      <strong>{message}</strong>
      {error && <span className="muted"> ({error})</span>}
    </div>
  );
}

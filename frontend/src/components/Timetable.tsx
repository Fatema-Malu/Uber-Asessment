import type { WindowHour } from "../lib/api";
import { formatHour } from "../lib/format";

/** The look-ahead hours the decision was made on, as a departure-board style list. */
export function Timetable({ hours }: { hours: WindowHour[] }) {
  return (
    <ol className="timetable">
      {hours.map((h) => (
        <li key={h.time}>
          <span className="tt-time">{formatHour(h.time)}</span>
          {h.known ? (
            <>
              <span className="tt-label">{h.label}</span>
              <span className="tt-data">
                {h.precip_mm.toFixed(1)} mm{h.precip_prob_pct >= 0 && ` · ${h.precip_prob_pct}%`}
              </span>
              <span className="tt-data">{Math.round(h.temp_c)}°C</span>
            </>
          ) : (
            <span className="tt-label muted">No forecast</span>
          )}
        </li>
      ))}
    </ol>
  );
}

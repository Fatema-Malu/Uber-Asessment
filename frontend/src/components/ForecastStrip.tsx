import type { WindowHour } from "../lib/api";
import { conditionLabel, formatHour } from "../lib/format";
import { Panel } from "./ui/Panel";

/** The look-ahead hours the decision was made on, as the forecast reported them. */
export function ForecastStrip({ hours, live }: { hours: WindowHour[]; live: boolean }) {
  return (
    <Panel title="Next hours" subtitle={live ? "Open-Meteo forecast, central Chicago" : "No usable forecast"}>
      <ol className="forecast">
        {hours.map((h) => (
          <li key={h.time} className={`forecast-hour cond-${h.condition}`}>
            <span className="forecast-time">{formatHour(h.time)}</span>
            <strong>{live ? conditionLabel[h.condition] : "—"}</strong>
            {live && (
              <span className="muted">
                {h.temp_c.toFixed(0)}°C · {h.precip_mm.toFixed(1)} mm
                {h.precip_prob_pct >= 0 && ` · ${h.precip_prob_pct}%`}
              </span>
            )}
          </li>
        ))}
      </ol>
    </Panel>
  );
}

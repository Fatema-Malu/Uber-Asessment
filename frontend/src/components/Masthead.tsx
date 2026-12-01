import type { Recommendation } from "../lib/api";
import { formatStamp } from "../lib/format";

interface Props {
  rec?: Recommendation;
  scenario: string;
  onScenario: (value: string) => void;
}

export function Masthead({ rec, scenario, onScenario }: Props) {
  return (
    <header className="masthead">
      <div className="wordmark">
        <span className="wordmark-name">Control Room</span>
        <span className="wordmark-city">Chicago</span>
      </div>
      {rec && (
        <div className="masthead-meta">
          <span>{formatStamp(rec.generated_at)} CT</span>
          <select aria-label="Weather source" value={scenario} onChange={(e) => onScenario(e.target.value)}>
            {rec.scenarios.map((s) => (
              <option key={s.value} value={s.value}>{s.label}</option>
            ))}
          </select>
        </div>
      )}
    </header>
  );
}

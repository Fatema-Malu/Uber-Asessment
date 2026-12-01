import type { Scenario, WeatherStatus } from "../lib/api";
import { formatClock, weatherTone } from "../lib/format";
import { Badge } from "./ui/Badge";

const scenarios: { value: Scenario; label: string }[] = [
  { value: "", label: "Live weather" },
  { value: "rain", label: "Simulate rain" },
  { value: "snow", label: "Simulate snow" },
  { value: "cold", label: "Simulate extreme cold" },
  { value: "dry", label: "Simulate dry" },
];

interface Props {
  scenario: Scenario;
  onScenario: (s: Scenario) => void;
  onRefresh: () => void;
  loading: boolean;
  status?: WeatherStatus;
  generatedAt?: string;
}

export function Header({ scenario, onScenario, onRefresh, loading, status, generatedAt }: Props) {
  return (
    <header className="topbar">
      <div>
        <h1 className="brand">Operations Control Room</h1>
        <p className="muted">Chicago ride-hail · the one action to take now</p>
      </div>
      <div className="topbar-actions">
        {status && <Badge tone={weatherTone[status]}>Weather: {status}</Badge>}
        {generatedAt && <span className="muted">Updated {formatClock(generatedAt)} CT</span>}
        <label className="visually-hidden" htmlFor="scenario">Weather source</label>
        <select id="scenario" value={scenario} onChange={(e) => onScenario(e.target.value as Scenario)}>
          {scenarios.map((s) => (
            <option key={s.value} value={s.value}>{s.label}</option>
          ))}
        </select>
        <button type="button" onClick={onRefresh} disabled={loading}>
          {loading ? "Refreshing…" : "Refresh"}
        </button>
      </div>
    </header>
  );
}

// Types mirror the Go JSON in internal/engine/types.go.

export type Action = "reposition" | "hold" | "insufficient_data";
export type Level = "high" | "medium" | "low";
export type WeatherStatus = "live" | "cached" | "unavailable" | "simulated";
export type Condition = "dry" | "rain" | "snow" | "cold";
export type Scenario = "" | Condition;

export interface AreaRef {
  id: number;
  name: string;
}

export interface Metrics {
  condition: Condition;
  typical_trips: number;
  p10_trips: number;
  p90_trips: number;
  expected_trips: number;
  excess_trips: number;
  lift_pct: number;
  lift_p25_pct: number;
  lift_p75_pct: number;
  city_lift_pct: number;
  lift_samples: number;
  baseline_samples: number;
}

export interface Risk {
  severity: Level;
  title: string;
  detail: string;
}

export interface Candidate {
  area: AreaRef;
  typical_trips: number;
  expected_trips: number;
  excess_trips: number;
  lift_pct: number;
  lift_samples: number;
}

export interface WindowHour {
  time: string;
  condition: Condition;
  precip_mm: number;
  precip_prob_pct: number;
  snow_cm: number;
  temp_c: number;
}

export interface HourProfile {
  hour: number;
  samples: number;
  p10: number;
  p50: number;
  p90: number;
}

export interface ExpectedPoint {
  time: string;
  hour: number;
  trips: number;
  condition: Condition;
}

export interface Evidence {
  weather_status: WeatherStatus;
  weather_error?: string;
  weather_fetched_at: string;
  window: WindowHour[];
  candidates: Candidate[];
  profile?: HourProfile[];
  profile_area?: AreaRef;
  profile_day?: string;
  profile_expected?: ExpectedPoint[];
  history: { from: string; to: string; area_hours: number; total_trips: number; areas: number };
}

export interface Config {
  window_hours: number;
  min_excess_trips: number;
  min_lift_pct: number;
  trips_per_driver_hour: number;
  min_typical_trips: number;
}

export interface Recommendation {
  generated_at: string;
  action: Action;
  headline: string;
  summary: string;
  area?: AreaRef;
  target_hour?: string;
  lead_minutes?: number;
  extra_drivers?: number;
  metrics?: Metrics;
  why: string[];
  confidence: { level: Level; reasons: string[] };
  risks: Risk[];
  stand_down?: string;
  next_watch?: { time: string; condition: Condition; area: AreaRef; excess_trips: number };
  evidence: Evidence;
  config: Config;
}

export async function fetchRecommendation(scenario: Scenario, signal?: AbortSignal): Promise<Recommendation> {
  const query = scenario ? `?simulate=${scenario}` : "";
  const res = await fetch(`/api/recommendation${query}`, { signal });
  const body = await res.json().catch(() => null);
  if (!res.ok) throw new Error(body?.error ?? `Request failed (${res.status})`);
  return body as Recommendation;
}

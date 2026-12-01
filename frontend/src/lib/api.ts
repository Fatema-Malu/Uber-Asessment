// Types mirror the Go JSON in internal/engine/types.go. The backend owns every
// displayed string; the frontend only lays it out.

export type Action = "reposition" | "hold" | "insufficient_data";
export type WeatherStatus = "live" | "cached" | "unavailable" | "simulated";

export interface Figure {
  label: string;
  value: string;
  note?: string;
}

export interface Option {
  value: string;
  label: string;
}

export interface Risk {
  title: string;
  detail: string;
}

export interface Candidate {
  area: { id: number; name: string };
  typical_trips: number;
  expected_trips: number;
  excess_trips: number;
  lift_pct: number;
  selected: boolean;
}

export interface WindowHour {
  time: string;
  label: string;
  precip_mm: number;
  precip_prob_pct: number;
  temp_c: number;
  known: boolean;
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
}

export interface Recommendation {
  generated_at: string;
  action: Action;
  kicker: string;
  headline: string;
  summary: string;
  notice?: string;
  figures: Figure[];
  why: string[];
  confidence: { level: string; reasons: string[] };
  risks: Risk[];
  stand_down?: string;
  watch?: string;
  sources: string;
  rules: string;
  scenarios: Option[];
  evidence: {
    weather_status: WeatherStatus;
    weather_fetched_at: string;
    window: WindowHour[];
    candidates: Candidate[];
    profile?: HourProfile[];
    profile_title?: string;
    profile_expected?: ExpectedPoint[];
  };
}

export async function fetchRecommendation(scenario: string, signal?: AbortSignal): Promise<Recommendation> {
  const query = scenario ? `?simulate=${encodeURIComponent(scenario)}` : "";
  const res = await fetch(`/api/recommendation${query}`, { signal });
  const body = await res.json().catch(() => null);
  if (!res.ok) throw new Error(body?.error ?? `Request failed (${res.status})`);
  return body as Recommendation;
}

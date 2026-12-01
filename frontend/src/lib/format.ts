import type { Condition, Level, WeatherStatus } from "./api";

// The marketplace runs on Chicago time, whatever the viewer's own time zone is.
const TZ = "America/Chicago";

const hourFmt = new Intl.DateTimeFormat("en-US", { hour: "numeric", timeZone: TZ });
const clockFmt = new Intl.DateTimeFormat("en-US", { hour: "numeric", minute: "2-digit", timeZone: TZ });
const dayFmt = new Intl.DateTimeFormat("en-US", { weekday: "short", hour: "numeric", timeZone: TZ });
const dateFmt = new Intl.DateTimeFormat("en-US", { month: "short", day: "numeric", year: "numeric", timeZone: TZ });

export const formatHour = (iso: string) => hourFmt.format(new Date(iso));
export const formatClock = (iso: string) => clockFmt.format(new Date(iso));
export const formatDayHour = (iso: string) => dayFmt.format(new Date(iso));
export const formatDate = (iso: string) => dateFmt.format(new Date(iso));

export const hourLabel = (h: number) => `${h % 12 || 12}${h < 12 ? "a" : "p"}`;

export const trips = (n: number) => Math.round(n).toLocaleString("en-US");
export const signedTrips = (n: number) => `${n >= 0 ? "+" : "−"}${trips(Math.abs(n))}`;
export const signedPct = (n: number) => `${n >= 0 ? "+" : "−"}${Math.abs(Math.round(n))}%`;

export const conditionLabel: Record<Condition, string> = {
  dry: "Dry",
  rain: "Rain",
  snow: "Snow",
  cold: "Extreme cold",
};

// One mapping from domain states to the visual tones used by <Badge>.
export type Tone = "good" | "warn" | "bad" | "info" | "neutral";

export const levelTone: Record<Level, Tone> = { high: "good", medium: "warn", low: "bad" };
export const severityTone: Record<Level, Tone> = { high: "bad", medium: "warn", low: "neutral" };
export const weatherTone: Record<WeatherStatus, Tone> = {
  live: "good",
  cached: "warn",
  unavailable: "bad",
  simulated: "info",
};

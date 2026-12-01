// The marketplace runs on Chicago time, whatever the viewer's own time zone is.
const TZ = "America/Chicago";

const hourFmt = new Intl.DateTimeFormat("en-US", { hour: "numeric", timeZone: TZ });
const stampFmt = new Intl.DateTimeFormat("en-US", { weekday: "short", hour: "numeric", minute: "2-digit", timeZone: TZ });

export const formatHour = (iso: string) => hourFmt.format(new Date(iso));
export const formatStamp = (iso: string) => stampFmt.format(new Date(iso));
export const hourLabel = (h: number) => `${h % 12 || 12}${h < 12 ? "a" : "p"}`;

export const trips = (n: number) => Math.round(n).toLocaleString("en-US");
export const signed = (n: number, suffix = "") =>
  `${Math.round(n) >= 0 ? "+" : "−"}${Math.abs(Math.round(n)).toLocaleString("en-US")}${suffix}`;

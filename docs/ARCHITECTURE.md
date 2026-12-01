# Architecture

```
            ┌──────────────── Go binary (cmd/server) ─────────────────┐
 Browser ──►│ httpapi  GET /api/recommendation[?simulate=rain]         │
 (React,    │          GET /healthz        GET / (embedded web/dist)   │
  embedded) │    │                                                     │
            │    ▼                                                     │
            │ engine.Service ── gathers inputs, memoises SQL results   │
            │    │        │                                            │
            │    │        └──► weather.Client ──► Open-Meteo forecast  │
            │    │             (timeout, retry, last-good cache)       │
            │    ▼                                                     │
            │ store ── rank_areas.sql / profile / history / audit log  │
            │    │                                                     │
            │ engine.Decide ── pure rules → one Recommendation         │
            └────┼─────────────────────────────────────────────────────┘
                 ▼
             Postgres (Neon or local): trips_hourly, weather_hourly, recommendation_log
                 ▲
     cmd/fetchdata (offline, one-off): Chicago TNP via Socrata + Open-Meteo archive
                 → data/*.csv.gz (committed) → seeded on first server start
```

## Packages

| Package | Responsibility |
|---|---|
| `cmd/server` | Wiring: config, migrations, seeding, HTTP server, graceful shutdown. |
| `cmd/fetchdata` | Rebuilds the committed seed CSVs from the public sources. Not needed to run the app. |
| `internal/db` | Connection, embedded migrations, `COPY`-based seeding from CSV. |
| `internal/store` | Every SQL statement. Takes a small `DB` interface so tests can pass a transaction. |
| `internal/weather` | Open-Meteo client: validation, timeouts, retry, and the live → cached → unavailable states. |
| `internal/engine` | `Decide` (pure business rules), `Service` (I/O orchestration), confidence and risk explanations. |
| `internal/httpapi` | JSON endpoints and the SPA file server. |
| `web` | `go:embed` of the built frontend. |
| `frontend` | React + TypeScript (Vite). Small presentational components over one data hook; it renders only what the API sends (headline, figures, notices, options, sources and rules). |

## Request flow

1. `GET /api/recommendation` → `Service.Recommend`.
2. Forecast: live from Open-Meteo, reused for 10 minutes. If a call fails, the
   last good forecast is served as `cached` for up to 3 hours, else
   `unavailable`. `?simulate=rain|snow|cold|dry` swaps in a clearly labelled
   scenario for demos and what-ifs.
3. For each of the next 3 hours, classify the forecast and run `rank_areas`
   for that weekday, hour and condition (memoised), plus the first non-dry hour
   later in the day for the "watch next" hint.
4. `Decide` picks the largest expected gap that clears the thresholds (falling
   back to the largest gap overall, to explain a hold):
   - `reposition`: non-dry weather, ≥ 40 extra trips and ≥ 10 % above normal.
     Headline gives the area, the number of drivers (gap ÷ 2 trips per
     driver-hour) and the deadline.
   - `hold`: nothing crosses the bar. Says why, shows the evidence, and points
     to the next weather change to watch.
   - `insufficient_data`: no usable forecast. Refuses to guess but still shows
     the normal pattern.
5. Confidence (High/Medium/Low) is penalty-based; each penalty is a short
   sentence the operator can read, and none are listed when there are none.
   Risks combine situational ones (local showers, holidays) with structural
   ones (no supply data, unmet demand, events). A simulated or stale forecast
   is flagged in a one-line `notice` above the headline.
6. The response is written to `recommendation_log` (best effort) and returned.

## Design choices

- **One endpoint, one answer.** The UI cannot drift into a dashboard because
  the API only exposes the decision and its evidence.
- **Pure decision core.** `Decide` takes plain structs and returns a struct,
  which makes the rules unit-testable and easy to change during review.
- **SQL for data, Go for policy.** Aggregation, percentiles, densification,
  lift and ranking live in SQL; thresholds and wording live in Go.
- **Fail visibly.** Every degraded state shows up in a banner, the confidence
  level and the risk list. Nothing silently falls back.
- **Single binary.** The frontend is embedded, so `go run ./cmd/server` serves
  everything on one port, with no Node needed to run it.

## Deployment

Render builds the `Dockerfile` (see `render.yaml`) and runs the binary; the
database is Neon Postgres. `DATABASE_URL` is set in the Render dashboard. On
first start the server seeds empty tables from `data/`; afterwards it starts
in about a second. The free tier sleeps when idle, so the first visit after a
pause is slow.

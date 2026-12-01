# Operations Control Room

A small web app that tells a Chicago ride-hail marketplace operator **the single
most important action to take right now**: why it matters, the evidence, and
what could make it wrong.

**The decision:** *should we pre-position extra drivers somewhere in the next
three hours, and if so, where and how many?*

- **History** (City of Chicago Transportation Network Providers trips, Nov 2025 to
  Oct 2026) sets what *normal* demand is for every community area, weekday and
  hour, and how much each area's demand moved in past rain, snow and extreme cold.
- **Live context** (Open-Meteo forecast) says what the next hours will look like.
- The two combine into an expected demand per area. If one area is forecast to
  run well above normal, the app says *move ~N drivers into X before 5 PM*.
  Otherwise it says *hold* and explains why, still with evidence.

![Recommendation in simulated rain](docs/screenshots/reposition.png)

| Hold (live, dry day) | Weather API down |
|---|---|
| ![Hold](docs/screenshots/hold.png) | ![Unavailable](docs/screenshots/unavailable.png) |

## Run it

**Option A, Docker (bundled Postgres, one command):**

```bash
docker compose up --build
```

Open http://localhost:8080. The first start seeds about 640k rows from `data/`,
which takes a few seconds.

**Option B, Go plus any Postgres** (Go ≥ 1.25):

```bash
cp .env.example .env        # then set DATABASE_URL to your Postgres
go run ./cmd/server
```

The server applies migrations, seeds empty tables from the committed
`data/*.csv.gz`, and serves the API and the prebuilt UI on
http://localhost:8080. Node is **not** required to run it.

Try `?simulate=rain`, or use the "Simulate" picker in the header, to see the
reposition flow on a dry day. Simulated views are clearly labelled.

### Development

```bash
go run ./cmd/server                 # API on :8080
cd frontend && npm install && npm run dev   # UI on :5173, proxies /api
cd frontend && npm run build        # rebuilds web/dist (embedded in the Go binary)
```

### Tests

```bash
go test ./...                                   # engine + weather tests
TEST_DATABASE_URL=postgres://... go test ./internal/store   # SQL test (rolled-back schema; safe on any DB)
```

| Test | What it protects |
|---|---|
| `engine/decide_test.go` | Business rules: rank by absolute gap, act/hold thresholds, low confidence on thin evidence, refusing to recommend without weather. |
| `store/rank_areas_test.go` | The core SQL against a hand-computed fixture: medians, zero-filling missing hours, raw and shrunk lift, ranking, noise floor. |
| `weather/client_test.go` | External API failure handling: 500, malformed JSON, misaligned arrays, timeout, recent vs too-old cache. |

### Refreshing the data (optional)

```bash
go run ./cmd/fetchdata -from 2025-11-01 -to 2026-11-01
```

This pulls hourly aggregates week by week from Socrata (about 15 minutes) and the
matching hourly weather from the Open-Meteo archive.

## Docs

- [Architecture](docs/ARCHITECTURE.md): packages, request flow, design choices
- [Database and SQL](docs/DATABASE.md): schema, the ranking query step by step
- [AI use](docs/AI_USE.md)

## How the recommendation works

1. **Normal** for each area, weekday and hour = median trips over the dry weeks in
   the history (10th to 90th percentile shown as the usual range).
2. **Weather effect** = median of *(trips ÷ that hour's normal)* over past hours
   with the same condition within ±2 h of the target hour, shrunk toward the
   city-wide effect when an area has few samples.
3. **Expected** = normal × effect. **Gap** = expected − normal, ranked in SQL by
   absolute trips.
4. **Act** if, within the next 3 hours, the weather is not dry and the top gap is
   ≥ 40 trips/hour and ≥ 10 % above normal. Drivers = gap ÷ 2 trips per
   driver-hour.
5. **Confidence** drops for thin or inconsistent weather history, an uncertain
   forecast, a cached forecast, volatile demand, holidays and stale data. Each
   reason is shown.

## Assumptions, trade-offs and known limitations

**What could make the recommendation wrong** (also shown in the app):

- **No supply data.** The public data has completed trips only. If drivers are
  already plentiful in the area, the action isn't needed. A real deployment
  would add live supply (open drivers, ETAs) and recommend on the *gap*.
- **Completed trips understate demand.** Unserved requests never become trips,
  so past weather spikes may have been capped by supply and the true effect
  could be larger than estimated.
- **One weather point for the city.** Showers are local; the forecast for the
  Loop can miss Hyde Park.
- **Events, holidays and closures are not modelled.** Holidays are detected and
  lower confidence; events are not.
- **Ratios are medians, not a model.** No confidence intervals beyond the
  interquartile range and sample counts; no seasonality inside a weekday/hour
  slot. With 12 months of history a winter Monday and a summer Monday share
  one normal.
- **Fixed thresholds** (40 trips, 10 %, 2 trips/driver-hour) are reasonable
  guesses, not calibrated against incentive cost. They are in one `Config`
  struct and returned in the API for transparency.
- **Data quality:** the City rounds times to 15 minutes, hides some pickup
  areas for privacy (excluded), and publishes with a lag. The history ends
  2026-10-31.

**Trade-offs made deliberately:**

- Pre-aggregated hourly data instead of raw trips: small, fast, offline-seedable,
  but can't be re-sliced by fare or drop-off.
- Memoised SQL instead of materialised views: simplest thing that makes
  repeated requests instant; history is static while the server runs.
- A heuristic everyone can read instead of an ML model: the operator, and the
  interviewer, can verify every number.
- Recommendations are logged but not yet evaluated against what actually
  happened. That is the natural next step for calibrating the thresholds.

## Database credentials

`.env` is git-ignored. Only `.env.example` (placeholders) is committed. The
SQL test never writes persistent data.

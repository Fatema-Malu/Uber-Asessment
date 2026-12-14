# Operations Control Room

**Live:** https://uber-asessment.onrender.com (free tier; the first visit after
idle takes about 30–50 s to wake).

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
  run well above normal, the app says *move N drivers into X* and gives the
  deadline. Otherwise it says *hold* and explains why, still with evidence.

**Data sources.** Mobility: [Chicago TNP Trips (2025–)](https://data.cityofchicago.org/d/6dvr-xwnh),
aggregated per community area and hour and committed in `data/`. Live API:
[Open-Meteo forecast](https://open-meteo.com/en/docs), called on every
recommendation. Open-Meteo's free tier limits requests per IP address, and
shared cloud hosts such as Render can exceed it through other apps' traffic
(it answers `429 Daily API request limit exceeded`), so the server
automatically falls back to the [MET Norway](https://api.met.no/) forecast,
which is limited per app instead. The page footer names the service that
answered. The Open-Meteo *archive* is used only offline by
`cmd/fetchdata` to build the historical weather seed; it is not called at
runtime.

| Act (simulated snow) | Hold (live weather, dry afternoon) |
|---|---|
| ![Reposition recommendation](docs/screenshots/reposition.jpg) | ![Hold recommendation](docs/screenshots/hold.jpg) |

### What the data says

Learned from 74.5M trips (Nov 2025 to Oct 2026) joined to hourly weather, for a
weekday afternoon:

| Condition | Effect on demand vs a dry week, busiest areas | Usually triggers action? |
|---|---|---|
| Rain (≥ 0.5 mm/h) | +3 to +8 % | No: too small for the 10 % bar |
| Snow | +5 to +23 % (largest in Hyde Park and Lake View) | Sometimes, in neighbourhoods |
| Extreme cold (≤ −10 °C) | +12 to +28 % | Yes, downtown and the near north side |

So on most days the honest answer is *hold*. The app is built to say that
clearly instead of inventing urgency.

## Run it

**Option A, Docker (bundled Postgres, one command):**

```bash
docker compose up --build
```

Open http://localhost:8080. The first start seeds 608k rows from `data/`,
which takes about 10 seconds.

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
| `engine/decide_test.go` | Business rules: rank by absolute gap, act/hold thresholds, picking a runner-up that clears both bars when the leader doesn't, low confidence on thin evidence, refusing to recommend without weather. |
| `store/rank_areas_test.go` | The core SQL against a hand-computed fixture: medians, zero-filling missing hours, ignoring weeks the data doesn't cover, raw and shrunk lift, ranking, noise floor. |
| `weather/client_test.go` | External API failure handling: 500, malformed JSON, misaligned arrays, timeout, recent vs too-old cache. |

### Refreshing the data (optional)

```bash
go run ./cmd/fetchdata -from 2025-11-01 -to 2026-11-01
go run ./cmd/fetchdata -cached-only    # build the seed from whatever weeks are cached
```

This pulls hourly aggregates week by week from Socrata and the matching hourly
weather from the Open-Meteo archive. It took 15 to 60 minutes depending on how
loaded Socrata was. Finished weeks are cached in `data/.cache`, so it can be
re-run. A week that times out is retried day by day.

## Architecture at a glance

One Go binary (`net/http`, `pgx`) serves the JSON API and the embedded React +
TypeScript build. `GET /api/recommendation` fetches the Open-Meteo forecast,
runs the ranking SQL for each of the next 3 hours (memoised), passes the
results to a pure `Decide` function that returns exactly one recommendation,
logs it, and returns it. The frontend renders only what the API sends.
Postgres runs on Neon in production and in Docker locally. Details:
[docs/ARCHITECTURE.md](docs/ARCHITECTURE.md).

## Database at a glance

Three tables: `trips_hourly` (demand per community area × hour),
`weather_hourly` (historical weather per hour), and `recommendation_log`
(audit trail), plus a `weather_condition()` SQL function. The core query,
[`rank_areas.sql`](internal/store/rank_areas.sql), uses CTEs to densify the
hourly calendar, `percentile_cont` for dry-weather baselines, learns each
area's weather lift with shrinkage toward the city average, and ranks areas
with `RANK() OVER` by expected extra trips. Schema in
[`internal/db/migrations`](internal/db/migrations); walkthrough in
[docs/DATABASE.md](docs/DATABASE.md).

## Docs

- [Architecture](docs/ARCHITECTURE.md): packages, request flow, design choices, deployment
- [Database and SQL](docs/DATABASE.md): schema, the ranking query step by step
- [AI use](docs/AI_USE.md): tools, accepted and rejected suggestions, validation, challenges

## How the recommendation works

1. **Normal** for each area, weekday and hour = median trips over the dry weeks in
   the history (10th to 90th percentile shown as the usual range).
2. **Weather effect** = median of *(trips ÷ that hour's normal)* over past hours
   with the same condition within ±2 h of the target hour, shrunk toward the
   city-wide effect when an area has few samples.
3. **Expected** = normal × effect. **Gap** = expected − normal, ranked in SQL by
   absolute trips.
4. **Act** on the biggest gap in the next 3 hours that clears both bars:
   non-dry weather, ≥ 40 extra trips/hour and ≥ 10 % above normal.
   Drivers = gap ÷ 2 trips per driver-hour.
5. **Confidence** drops for thin or inconsistent weather history, an uncertain
   forecast, a cached forecast, volatile demand, holidays and stale data. Each
   reason is shown.

## Assumptions, trade-offs and known limitations

**What could make the recommendation incorrect, incomplete or misleading**
(the key ones are also shown in the app, under "Could be wrong if"):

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
  guesses, not calibrated against incentive cost. They live in one `Config`
  struct (`internal/engine/types.go`) and are shown in the app's footer, as the
  API's `rules` line.
- **Data quality:** the City rounds times to 15 minutes, hides some pickup
  areas for privacy (excluded), and publishes with a lag. The history ends
  2026-10-31.
- **Five weeks are missing** (starting Mar 28, Aug 29, Sep 5, Sep 12 and Oct 10,
  2026): Socrata timed out on them even for 6-hour queries. The SQL only counts
  hours the data covers, so they reduce the sample size rather than bias it,
  but late-summer baselines rest on fewer weeks.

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

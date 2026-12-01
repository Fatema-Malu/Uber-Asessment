# Database design and SQL

Postgres, three tables, one SQL function. Schema lives in
[`internal/db/migrations`](../internal/db/migrations) and is applied on every
server start (all statements are idempotent).

All `TIMESTAMP` columns are **Chicago wall-clock time without a zone**, because
that is how the City publishes trip times. Weather is fetched with
`timezone=America/Chicago` so both sides join on the same clock.

## Tables

| Table | Grain | Rows (seed) | Purpose |
|---|---|---|---|
| `trips_hourly` | community area × hour | 608,222 (74.5M trips) | Historical demand. PK `(community_area, hour_ts)`, index on `hour_ts`. |
| `weather_hourly` | hour | 8,760 | Historical weather for central Chicago. Together with `trips_hourly` it defines the **calendar**: an hour counts if any area has trips in it. |
| `recommendation_log` | one per served recommendation | grows | Audit trail: action, area, confidence, weather status, full JSON payload. |

Why pre-aggregate trips? The raw TNP table has tens of millions of rows a year.
The product only ever asks hourly questions per area, so the seed stores that
grain (built with Socrata's own `GROUP BY`, see `cmd/fetchdata`). This keeps the
repo small and every query fast, at the cost of not being able to slice by
fare, distance or drop-off later.

`weather_condition(precip_mm, snow_cm, temp_c)` is an `IMMUTABLE` SQL function
that buckets an hour into `snow | rain | cold | dry`. History is classified
with it; the live forecast is classified by `engine.Classify` in Go using the
same thresholds (the two are kept side by side and documented as a pair).

## The core query: `rank_areas.sql`

[`internal/store/rank_areas.sql`](../internal/store/rank_areas.sql) answers:

> For weekday *D* at hour *H*, if the weather is *C*, which areas will be most
> above their normal, by how many trips, and how much evidence is there?

It is a chain of CTEs:

1. **`slots`**: every historical hour the trip data covers (any area has a
   row; Chicago never has a city-wide zero), with its weather condition. Five
   weeks Socrata wouldn't return are therefore skipped, not read as zero
   demand.
2. **`dense`**: `slots CROSS JOIN areas LEFT JOIN trips_hourly`, with
   `COALESCE(trips, 0)`. An hour where an area had no trips has *no row* in
   `trips_hourly`; without densifying, those zeros would vanish and quiet
   areas' baselines would be inflated. (The SQL test checks exactly this.)
3. **`norm`**: per area × ISO weekday × hour, using **dry hours only**:
   `percentile_cont` 10th/50th/90th. Median rather than mean, so a stray event
   night doesn't move "normal". Dry only, so normal isn't contaminated by the
   weather effect we are about to measure.
4. **`ratios`**: every historical hour with condition *C*, within ±2 hours
   of *H* (circular, so 23:00 and 01:00 are neighbours), as
   `trips / normal for that area, weekday and hour`. Each wet hour is compared
   with its own normal, which removes the weekday and time-of-day pattern.
5. **`area_lift` and `city_lift`**: median ratio per area, and city-wide,
   plus the interquartile range per area.
6. **`scored`**: shrink each area's lift toward the city lift:
   `(n·area_lift + k·city_lift) / (n + k)`, with `k = 20`. An area with three
   rainy samples mostly gets the city effect; one with 200 gets its own. Then
   `expected = typical × lift` and `excess = expected − typical`.
7. **`RANK() OVER (ORDER BY excess DESC)`**: ranks by **absolute extra trips**.
   Percent lift would let a tiny area going from 4 to 8 trips outrank
   downtown going from 900 to 1,050.

Go then walks the ranking and picks the biggest gap that clears both action
thresholds (≥ 40 extra trips and ≥ 10 %), and builds the explanation. SQL does
the aggregation, comparison and ranking; Go does the policy.

### Other queries (`internal/store/store.go`)

- **`areaProfile`**: 24-hour p10/p50/p90 curve for one area and weekday
  (dry hours, zero-filled). Drives the chart.
- **`History`**: min/max timestamp, row and trip counts. Shown in the footer
  and used for the staleness warning.
- **`LogRecommendation`**: insert into the audit log.

### Performance

`rank_areas` densifies about 8k covered hours × 77 areas (~620k rows) and runs
in 1.3 to 2.1 seconds on Neon's smallest compute. A cold request runs it for
three hours (about 6 to 9 seconds). History doesn't change while the server
runs, so results are memoised per `(weekday, hour, condition)`; a warm request
takes about 0.3 seconds. With more history, the next step would be a
materialised view of `norm`, refreshed on load.

## Testing

`internal/store/rank_areas_test.go` creates a throwaway schema inside a
transaction that is always rolled back, loads a small hand-computed fixture,
and asserts the medians, zero-filling, that an uncovered week is ignored, raw
and shrunk lift, ranking, dry-weather behaviour and the noise floor. Run with `TEST_DATABASE_URL` set.

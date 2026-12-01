-- rank_areas.sql — the core analytical query.
--
-- Question: "For weekday $1 at hour $2, if the weather is $3, which community
-- areas will have the most demand above their normal, and how sure are we?"
--
-- Parameters
--   $1 ISO weekday (1=Mon … 7=Sun)      $4 minimum typical trips/hour (noise floor)
--   $2 hour of day 0-23 (Chicago local) $5 shrinkage strength (pseudo-observations)
--   $3 condition: dry|rain|snow|cold    $6 hour band (± hours) used to learn weather lift
--
-- Steps
--   1. slots    – every historical hour the trip data covers, with its weather condition.
--                 An hour counts as covered if any area has trips in it (Chicago never has
--                 a city-wide zero), so weeks missing from the seed are left out rather
--                 than read as zero demand.
--   2. dense    – slots × areas, LEFT JOIN trips, COALESCE 0. Without this, hours where
--                 an area had zero trips would be missing and baselines would be inflated.
--   3. norm     – typical (median) trips per area × weekday × hour, using DRY hours only,
--                 so "normal" isn't contaminated by the weather we want to measure.
--   4. ratios   – for each historical hour with condition $3 near hour $2, how busy was
--                 the area relative to its own normal for that weekday+hour?
--   5. area_lift / city_lift – median ratio per area and city-wide.
--   6. scored   – shrink each area's lift toward the city lift in proportion to how few
--                 samples it has (a simple empirical-Bayes style blend), then
--                 expected = typical × lift and excess = expected − typical.
--   7. RANK() areas by excess trips. Absolute trips, not %, so a quiet area going
--      from 4→8 trips doesn't outrank downtown going from 900→1,050.
WITH slots AS (
    SELECT w.hour_ts,
           EXTRACT(ISODOW FROM w.hour_ts)::int AS dow,
           EXTRACT(HOUR   FROM w.hour_ts)::int AS hr,
           weather_condition(w.precip_mm, w.snow_cm, w.temp_c) AS cond
    FROM weather_hourly w
    WHERE EXISTS (SELECT 1 FROM trips_hourly t WHERE t.hour_ts = w.hour_ts)
),
areas AS (
    SELECT DISTINCT community_area FROM trips_hourly
),
dense AS (
    SELECT a.community_area, s.hour_ts, s.dow, s.hr, s.cond, COALESCE(t.trips, 0) AS trips
    FROM slots s
    CROSS JOIN areas a
    LEFT JOIN trips_hourly t
           ON t.community_area = a.community_area AND t.hour_ts = s.hour_ts
),
norm AS (
    SELECT community_area, dow, hr,
           count(*)                                              AS n,
           percentile_cont(0.50) WITHIN GROUP (ORDER BY trips)   AS p50,
           percentile_cont(0.10) WITHIN GROUP (ORDER BY trips)   AS p10,
           percentile_cont(0.90) WITHIN GROUP (ORDER BY trips)   AS p90
    FROM dense
    WHERE cond = 'dry'
    GROUP BY community_area, dow, hr
),
ratios AS (
    SELECT d.community_area, d.trips / n.p50 AS ratio
    FROM dense d
    JOIN norm n USING (community_area, dow, hr)
    WHERE $3::text <> 'dry'
      AND d.cond = $3::text
      AND n.p50 >= 5                                             -- ratios on tiny bases are noise
      AND LEAST(abs(d.hr - $2::int), 24 - abs(d.hr - $2::int)) <= $6::int  -- similar time of day (wraps midnight)
),
area_lift AS (
    SELECT community_area,
           count(*)                                              AS n,
           percentile_cont(0.50) WITHIN GROUP (ORDER BY ratio)   AS lift,
           percentile_cont(0.25) WITHIN GROUP (ORDER BY ratio)   AS p25,
           percentile_cont(0.75) WITHIN GROUP (ORDER BY ratio)   AS p75
    FROM ratios
    GROUP BY community_area
),
city_lift AS (
    SELECT COALESCE(percentile_cont(0.50) WITHIN GROUP (ORDER BY ratio), 1.0) AS lift
    FROM ratios
),
scored AS (
    SELECT n.community_area,
           n.n::int                              AS baseline_n,
           n.p50, n.p10, n.p90,
           COALESCE(al.n, 0)::int                AS lift_n,
           COALESCE(al.lift, c.lift)             AS area_lift_raw,
           COALESCE(al.p25, c.lift)              AS lift_p25,
           COALESCE(al.p75, c.lift)              AS lift_p75,
           c.lift                                AS city_lift,
           CASE WHEN $3::text = 'dry' THEN 1.0
                ELSE (COALESCE(al.n, 0) * COALESCE(al.lift, c.lift) + $5::int * c.lift)
                     / (COALESCE(al.n, 0) + $5::int)
           END                                   AS lift
    FROM norm n
    CROSS JOIN city_lift c
    LEFT JOIN area_lift al USING (community_area)
    WHERE n.dow = $1::int AND n.hr = $2::int
      AND n.p50 >= $4::int
)
SELECT community_area::int,
       baseline_n,
       p50::float8, p10::float8, p90::float8,
       lift_n,
       area_lift_raw::float8, lift_p25::float8, lift_p75::float8, city_lift::float8,
       lift::float8,
       (p50 * lift)::float8                                      AS expected_trips,
       (p50 * lift - p50)::float8                                AS excess_trips,
       RANK() OVER (ORDER BY p50 * lift - p50 DESC, p50 DESC)::int AS rank
FROM scored
ORDER BY rank, community_area;

-- 002_weather_condition.sql — one definition of "what kind of weather hour was this".
-- Used by the analytical queries so history is bucketed exactly one way.
-- Priority: snow > rain > extreme cold > dry. Thresholds mirror engine.Classify in Go
-- (internal/engine/condition.go); change both together.
CREATE OR REPLACE FUNCTION weather_condition(precip_mm REAL, snow_cm REAL, temp_c REAL)
RETURNS TEXT
LANGUAGE SQL IMMUTABLE PARALLEL SAFE
AS $$
    SELECT CASE
        WHEN snow_cm   >= 0.1 THEN 'snow'
        WHEN precip_mm >= 0.5 THEN 'rain'
        WHEN temp_c    <= -10 THEN 'cold'
        ELSE 'dry'
    END
$$;

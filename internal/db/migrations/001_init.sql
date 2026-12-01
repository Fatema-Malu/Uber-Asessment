-- 001_init.sql — schema for the Operations Control Room.
-- Idempotent: safe to run on every start.
-- All timestamps without time zone are America/Chicago local wall-clock time,
-- which is how the City of Chicago publishes trip timestamps.

-- 1) Historical demand, pre-aggregated per pickup community area and hour.
--    Built from the Chicago TNP trips dataset (6dvr-xwnh) via Socrata aggregation.
CREATE TABLE IF NOT EXISTS trips_hourly (
    community_area SMALLINT     NOT NULL CHECK (community_area BETWEEN 1 AND 77),
    hour_ts        TIMESTAMP    NOT NULL,
    trips          INTEGER      NOT NULL CHECK (trips >= 0),
    avg_fare       NUMERIC(8,2),
    avg_miles      NUMERIC(8,2),
    PRIMARY KEY (community_area, hour_ts)
);
-- Joins to weather and "same weekday + hour" filters go through hour_ts.
CREATE INDEX IF NOT EXISTS trips_hourly_hour_idx ON trips_hourly (hour_ts);

-- 2) Historical hourly weather for central Chicago (Open-Meteo archive).
--    Lets SQL learn how each area's demand reacts to rain / snow / extreme cold.
CREATE TABLE IF NOT EXISTS weather_hourly (
    hour_ts      TIMESTAMP PRIMARY KEY,
    temp_c       REAL     NOT NULL,
    precip_mm    REAL     NOT NULL CHECK (precip_mm >= 0),
    snow_cm      REAL     NOT NULL DEFAULT 0 CHECK (snow_cm >= 0),
    wind_kmh     REAL,
    weather_code SMALLINT
);

-- 3) Audit trail of every recommendation served: what we said, with which inputs.
--    Lets an operator (or reviewer) see whether recommendations were stable and
--    whether they were made on live, cached, or missing weather.
CREATE TABLE IF NOT EXISTS recommendation_log (
    id               BIGSERIAL   PRIMARY KEY,
    generated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    target_hour      TIMESTAMP   NOT NULL,
    action           TEXT        NOT NULL CHECK (action IN ('reposition', 'hold', 'insufficient_data')),
    community_area   SMALLINT,
    expected_trips   NUMERIC(10,1),
    typical_trips    NUMERIC(10,1),
    confidence       TEXT        NOT NULL CHECK (confidence IN ('high', 'medium', 'low')),
    weather_status   TEXT        NOT NULL CHECK (weather_status IN ('live', 'cached', 'unavailable', 'simulated')),
    payload          JSONB       NOT NULL
);
CREATE INDEX IF NOT EXISTS recommendation_log_generated_idx ON recommendation_log (generated_at DESC);

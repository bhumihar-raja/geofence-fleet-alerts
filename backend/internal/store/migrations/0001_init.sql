-- Schema for the geofencing and vehicle tracking service.
-- Applied automatically at boot; every statement is idempotent so a restart
-- against an existing database is a no-op.

CREATE EXTENSION IF NOT EXISTS postgis;

-- ---------------------------------------------------------------------------
-- Geofences
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS geofences (
    id          TEXT PRIMARY KEY,
    name        TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    category    TEXT NOT NULL
                CHECK (category IN ('delivery_zone', 'restricted_zone', 'toll_zone', 'customer_area')),
    status      TEXT NOT NULL DEFAULT 'active'
                CHECK (status IN ('active', 'inactive')),
    -- geography(POLYGON) keeps containment tests on the spheroid, so a zone
    -- behaves the same near the poles as it does at the equator.
    geom        geography(POLYGON, 4326) NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- The index that makes containment a lookup rather than a scan of every zone.
CREATE INDEX IF NOT EXISTS geofences_geom_gix ON geofences USING GIST (geom);
CREATE INDEX IF NOT EXISTS geofences_category_idx ON geofences (category);

-- ---------------------------------------------------------------------------
-- Vehicles
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS vehicles (
    id             TEXT PRIMARY KEY,
    vehicle_number TEXT NOT NULL UNIQUE,
    driver_name    TEXT NOT NULL,
    vehicle_type   TEXT NOT NULL,
    phone          TEXT NOT NULL,
    status         TEXT NOT NULL DEFAULT 'active'
                   CHECK (status IN ('active', 'inactive')),
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ---------------------------------------------------------------------------
-- Location history
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS vehicle_locations (
    id          BIGSERIAL PRIMARY KEY,
    vehicle_id  TEXT NOT NULL REFERENCES vehicles (id) ON DELETE CASCADE,
    geom        geography(POINT, 4326) NOT NULL,
    latitude    DOUBLE PRECISION NOT NULL,
    longitude   DOUBLE PRECISION NOT NULL,
    recorded_at TIMESTAMPTZ NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- "Newest fix for this vehicle" is the hottest read in the system.
CREATE INDEX IF NOT EXISTS vehicle_locations_vehicle_time_idx
    ON vehicle_locations (vehicle_id, recorded_at DESC);
CREATE INDEX IF NOT EXISTS vehicle_locations_geom_gix
    ON vehicle_locations USING GIST (geom);

-- ---------------------------------------------------------------------------
-- Current occupancy
--
-- Entry and exit are transitions, so detecting them needs the previous state.
-- Keeping that state in its own small table means a location update compares
-- against one indexed read instead of replaying location history.
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS vehicle_geofence_state (
    vehicle_id  TEXT NOT NULL REFERENCES vehicles (id) ON DELETE CASCADE,
    geofence_id TEXT NOT NULL REFERENCES geofences (id) ON DELETE CASCADE,
    entered_at  TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (vehicle_id, geofence_id)
);

-- ---------------------------------------------------------------------------
-- Alert rules
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS alert_rules (
    id          TEXT PRIMARY KEY,
    geofence_id TEXT NOT NULL REFERENCES geofences (id) ON DELETE CASCADE,
    -- NULL means "every vehicle", including ones registered later.
    vehicle_id  TEXT REFERENCES vehicles (id) ON DELETE CASCADE,
    event_type  TEXT NOT NULL CHECK (event_type IN ('entry', 'exit', 'both')),
    status      TEXT NOT NULL DEFAULT 'active'
                CHECK (status IN ('active', 'paused')),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS alert_rules_geofence_idx ON alert_rules (geofence_id);
CREATE INDEX IF NOT EXISTS alert_rules_vehicle_idx ON alert_rules (vehicle_id);

-- One rule per (geofence, vehicle, event) combination. The partial index is
-- needed because NULL vehicle_id values do not collide in a plain UNIQUE.
CREATE UNIQUE INDEX IF NOT EXISTS alert_rules_unique_vehicle_idx
    ON alert_rules (geofence_id, vehicle_id, event_type) WHERE vehicle_id IS NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS alert_rules_unique_all_vehicles_idx
    ON alert_rules (geofence_id, event_type) WHERE vehicle_id IS NULL;

-- ---------------------------------------------------------------------------
-- Violations: every entry and exit, whether or not a rule was listening
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS violations (
    id          TEXT PRIMARY KEY,
    vehicle_id  TEXT NOT NULL REFERENCES vehicles (id) ON DELETE CASCADE,
    geofence_id TEXT NOT NULL REFERENCES geofences (id) ON DELETE CASCADE,
    event_type  TEXT NOT NULL CHECK (event_type IN ('entry', 'exit')),
    latitude    DOUBLE PRECISION NOT NULL,
    longitude   DOUBLE PRECISION NOT NULL,
    occurred_at TIMESTAMPTZ NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS violations_time_idx ON violations (occurred_at DESC);
CREATE INDEX IF NOT EXISTS violations_vehicle_time_idx
    ON violations (vehicle_id, occurred_at DESC);
CREATE INDEX IF NOT EXISTS violations_geofence_time_idx
    ON violations (geofence_id, occurred_at DESC);

-- ---------------------------------------------------------------------------
-- Alert events: the subset of violations that matched a rule and were pushed
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS alert_events (
    id            TEXT PRIMARY KEY,
    alert_rule_id TEXT REFERENCES alert_rules (id) ON DELETE SET NULL,
    violation_id  TEXT REFERENCES violations (id) ON DELETE CASCADE,
    vehicle_id    TEXT NOT NULL,
    geofence_id   TEXT NOT NULL,
    event_type    TEXT NOT NULL CHECK (event_type IN ('entry', 'exit')),
    payload       JSONB NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS alert_events_time_idx ON alert_events (created_at DESC);

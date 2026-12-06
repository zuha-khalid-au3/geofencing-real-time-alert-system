CREATE EXTENSION IF NOT EXISTS postgis;

CREATE TABLE IF NOT EXISTS geofences (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  description TEXT NOT NULL DEFAULT '',
  category TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'active',
  coordinates JSONB NOT NULL,
  geom geography(Polygon, 4326) NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS vehicles (
  id TEXT PRIMARY KEY,
  vehicle_number TEXT NOT NULL UNIQUE,
  driver_name TEXT NOT NULL,
  vehicle_type TEXT NOT NULL,
  phone TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'active',
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  current_lat DOUBLE PRECISION,
  current_lng DOUBLE PRECISION,
  current_ts TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS alert_rules (
  alert_id TEXT PRIMARY KEY,
  geofence_id TEXT NOT NULL REFERENCES geofences(id),
  vehicle_id TEXT NOT NULL DEFAULT '',
  event_type TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'active',
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS violations (
  id TEXT PRIMARY KEY,
  vehicle_id TEXT NOT NULL,
  vehicle_number TEXT NOT NULL,
  geofence_id TEXT NOT NULL,
  geofence_name TEXT NOT NULL,
  event_type TEXT NOT NULL,
  latitude DOUBLE PRECISION NOT NULL,
  longitude DOUBLE PRECISION NOT NULL,
  ts TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS vehicle_zone_state (
  vehicle_id TEXT NOT NULL,
  geofence_id TEXT NOT NULL REFERENCES geofences(id) ON DELETE CASCADE,
  inside BOOLEAN NOT NULL DEFAULT FALSE,
  PRIMARY KEY (vehicle_id, geofence_id)
);

CREATE INDEX IF NOT EXISTS geofences_geom_gix ON geofences USING GIST (geom);
CREATE INDEX IF NOT EXISTS geofences_category_idx ON geofences (category);
CREATE INDEX IF NOT EXISTS violations_ts_idx ON violations (ts DESC);
CREATE INDEX IF NOT EXISTS violations_vehicle_idx ON violations (vehicle_id);
CREATE INDEX IF NOT EXISTS violations_geofence_idx ON violations (geofence_id);
CREATE INDEX IF NOT EXISTS alert_rules_geofence_idx ON alert_rules (geofence_id);
CREATE INDEX IF NOT EXISTS alert_rules_vehicle_idx ON alert_rules (vehicle_id);

package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

type Coordinate [2]float64
type Geofence struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	Description string       `json:"description"`
	Coordinates []Coordinate `json:"coordinates"`
	Category    string       `json:"category"`
	Status      string       `json:"status"`
	CreatedAt   time.Time    `json:"created_at"`
}
type Vehicle struct {
	ID              string    `json:"id"`
	VehicleNumber   string    `json:"vehicle_number"`
	DriverName      string    `json:"driver_name"`
	VehicleType     string    `json:"vehicle_type"`
	Phone           string    `json:"phone"`
	Status          string    `json:"status"`
	CreatedAt       time.Time `json:"created_at"`
	CurrentLocation *Location `json:"current_location,omitempty"`
}
type Location struct {
	Latitude  float64   `json:"latitude"`
	Longitude float64   `json:"longitude"`
	Timestamp time.Time `json:"timestamp"`
}
type AlertRule struct {
	AlertID    string    `json:"alert_id"`
	GeofenceID string    `json:"geofence_id"`
	VehicleID  string    `json:"vehicle_id"`
	EventType  string    `json:"event_type"`
	Status     string    `json:"status"`
	CreatedAt  time.Time `json:"created_at"`
}
type Violation struct {
	ID            string    `json:"id"`
	VehicleID     string    `json:"vehicle_id"`
	VehicleNumber string    `json:"vehicle_number"`
	GeofenceID    string    `json:"geofence_id"`
	GeofenceName  string    `json:"geofence_name"`
	EventType     string    `json:"event_type"`
	Latitude      float64   `json:"latitude"`
	Longitude     float64   `json:"longitude"`
	Timestamp     time.Time `json:"timestamp"`
}

type Store struct {
	db          *sql.DB
	mu          sync.Mutex
	subscribers map[chan []byte]struct{}
	limiter     *rateLimiter
}

type rateLimiter struct {
	mu   sync.Mutex
	hits map[string][]time.Time
}

func newRateLimiter() *rateLimiter {
	return &rateLimiter{hits: map[string][]time.Time{}}
}

func (rl *rateLimiter) allow(key string, max int, window time.Duration) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	now := time.Now()
	cut := now.Add(-window)
	prev := rl.hits[key]
	kept := make([]time.Time, 0, len(prev)+1)
	for _, t := range prev {
		if t.After(cut) {
			kept = append(kept, t)
		}
	}
	if len(kept) >= max {
		rl.hits[key] = kept
		return false
	}
	rl.hits[key] = append(kept, now)
	return true
}

func pageParams(r *http.Request, defaultLimit int) (limit, offset int) {
	limit = defaultLimit
	if n, e := strconv.Atoi(r.URL.Query().Get("limit")); e == nil && n > 0 {
		limit = n
		if limit > 500 {
			limit = 500
		}
	}
	if n, e := strconv.Atoi(r.URL.Query().Get("offset")); e == nil && n > 0 {
		offset = n
	}
	return
}

func slicePage[T any](in []T, limit, offset int) []T {
	if offset >= len(in) {
		return []T{}
	}
	end := offset + limit
	if end > len(in) {
		end = len(in)
	}
	return in[offset:end]
}

const schemaSQL = `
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
`

func openDB(url string) (*sql.DB, error) {
	db, err := sql.Open("pgx", url)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(time.Hour)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for i := 0; i < 30; i++ {
		if err = db.PingContext(ctx); err == nil {
			break
		}
		time.Sleep(time.Second)
	}
	if err != nil {
		return nil, fmt.Errorf("database ping: %w", err)
	}
	if _, err = db.ExecContext(ctx, schemaSQL); err != nil {
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return db, nil
}

func NewStore(db *sql.DB) *Store {
	return &Store{db: db, subscribers: map[chan []byte]struct{}{}, limiter: newRateLimiter()}
}

func (s *Store) next(prefix string) string {
	return fmt.Sprintf("%s_%d", prefix, time.Now().UnixNano())
}

// polygonWKT builds WKT POLYGON((lng lat, ...)) from assignment [lat,lng] rings.
func polygonWKT(coords []Coordinate) (string, error) {
	if err := validatePolygon(coords); err != nil {
		return "", err
	}
	parts := make([]string, 0, len(coords))
	for _, c := range coords {
		parts = append(parts, fmt.Sprintf("%f %f", c[1], c[0])) // lng lat
	}
	return "POLYGON((" + strings.Join(parts, ",") + "))", nil
}

func jsonResponse(w http.ResponseWriter, status int, start time.Time, payload map[string]any) {
	payload["time_ns"] = strconv.FormatInt(time.Since(start).Nanoseconds(), 10)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
func decode(r *http.Request, v any) error {
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	return d.Decode(v)
}
func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", os.Getenv("FRONTEND_URL"))
		if w.Header().Get("Access-Control-Allow-Origin") == "" {
			w.Header().Set("Access-Control-Allow-Origin", "*")
		}
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-API-Key")
		w.Header().Set("Access-Control-Allow-Methods", "GET,POST,OPTIONS")
		if r.Method == "OPTIONS" {
			w.WriteHeader(204)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func apiKeyAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := os.Getenv("API_KEY")
		if key == "" || r.URL.Path == "/health" || r.URL.Path == "/ws/alerts" || r.Method == "OPTIONS" {
			next.ServeHTTP(w, r)
			return
		}
		got := r.Header.Get("X-API-Key")
		if got == "" {
			got = r.URL.Query().Get("api_key")
		}
		if got != key {
			jsonResponse(w, 401, time.Now(), map[string]any{"error": "invalid or missing API key"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func validatePolygon(c []Coordinate) error {
	if len(c) < 4 || c[0] != c[len(c)-1] {
		return errors.New("coordinates must contain at least 4 points and be closed (first equals last)")
	}
	for _, p := range c {
		if p[0] < -90 || p[0] > 90 || p[1] < -180 || p[1] > 180 {
			return errors.New("latitude or longitude is out of range")
		}
	}
	return nil
}

// pointInPolygon kept for unit tests / fallback; runtime detection uses PostGIS ST_Covers.
func pointInPolygon(lat, lon float64, poly []Coordinate) bool {
	inside := false
	for i, j := 0, len(poly)-1; i < len(poly); j, i = i, i+1 {
		yi, xi := poly[i][0], poly[i][1]
		yj, xj := poly[j][0], poly[j][1]
		intersect := ((yi > lat) != (yj > lat)) && (lon < (xj-xi)*(lat-yi)/(yj-yi)+xi)
		if intersect {
			inside = !inside
		}
	}
	return inside
}

func (s *Store) broadcast(v Violation, veh Vehicle, geo Geofence) {
	msg, _ := json.Marshal(map[string]any{
		"event_id": v.ID, "event_type": v.EventType, "timestamp": v.Timestamp,
		"vehicle":  map[string]string{"vehicle_id": veh.ID, "vehicle_number": veh.VehicleNumber, "driver_name": veh.DriverName},
		"geofence": map[string]string{"geofence_id": geo.ID, "geofence_name": geo.Name, "category": geo.Category},
		"location": map[string]float64{"latitude": v.Latitude, "longitude": v.Longitude},
	})
	s.mu.Lock()
	defer s.mu.Unlock()
	for ch := range s.subscribers {
		select {
		case ch <- msg:
		default:
		}
	}
}

func scanGeofence(row interface{ Scan(dest ...any) error }) (Geofence, error) {
	var g Geofence
	var raw []byte
	err := row.Scan(&g.ID, &g.Name, &g.Description, &g.Category, &g.Status, &raw, &g.CreatedAt)
	if err != nil {
		return g, err
	}
	_ = json.Unmarshal(raw, &g.Coordinates)
	return g, nil
}

func (s *Store) geofences(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	category := r.URL.Query().Get("category")
	q := `SELECT id, name, description, category, status, coordinates, created_at FROM geofences`
	args := []any{}
	if category != "" {
		q += ` WHERE category = $1`
		args = append(args, category)
	}
	q += ` ORDER BY created_at ASC`
	rows, err := s.db.Query(q, args...)
	if err != nil {
		jsonResponse(w, 500, start, map[string]any{"error": err.Error()})
		return
	}
	defer rows.Close()
	out := []Geofence{}
	for rows.Next() {
		g, err := scanGeofence(rows)
		if err != nil {
			jsonResponse(w, 500, start, map[string]any{"error": err.Error()})
			return
		}
		out = append(out, g)
	}
	limit, offset := pageParams(r, 100)
	jsonResponse(w, 200, start, map[string]any{"geofences": slicePage(out, limit, offset), "total_count": len(out)})
}

func (s *Store) createGeofence(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	var in struct {
		Name        string       `json:"name"`
		Description string       `json:"description"`
		Coordinates []Coordinate `json:"coordinates"`
		Category    string       `json:"category"`
	}
	if decode(r, &in) != nil || strings.TrimSpace(in.Name) == "" || strings.TrimSpace(in.Category) == "" {
		jsonResponse(w, 400, start, map[string]any{"error": "name, category and coordinates are required"})
		return
	}
	wkt, err := polygonWKT(in.Coordinates)
	if err != nil {
		jsonResponse(w, 400, start, map[string]any{"error": err.Error()})
		return
	}
	coordsJSON, _ := json.Marshal(in.Coordinates)
	id := s.next("geo")
	_, err = s.db.Exec(`
		INSERT INTO geofences (id, name, description, category, status, coordinates, geom, created_at)
		VALUES ($1,$2,$3,$4,'active',$5::jsonb, ST_GeogFromText('SRID=4326;' || $6), NOW())`,
		id, in.Name, in.Description, in.Category, string(coordsJSON), wkt)
	if err != nil {
		jsonResponse(w, 500, start, map[string]any{"error": err.Error()})
		return
	}
	jsonResponse(w, 201, start, map[string]any{"id": id, "name": in.Name, "status": "active"})
}

func (s *Store) vehicles(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	rows, err := s.db.Query(`
		SELECT id, vehicle_number, driver_name, vehicle_type, phone, status, created_at,
		       current_lat, current_lng, current_ts
		FROM vehicles ORDER BY created_at ASC`)
	if err != nil {
		jsonResponse(w, 500, start, map[string]any{"error": err.Error()})
		return
	}
	defer rows.Close()
	out := []Vehicle{}
	for rows.Next() {
		var v Vehicle
		var lat, lng sql.NullFloat64
		var ts sql.NullTime
		if err := rows.Scan(&v.ID, &v.VehicleNumber, &v.DriverName, &v.VehicleType, &v.Phone, &v.Status, &v.CreatedAt, &lat, &lng, &ts); err != nil {
			jsonResponse(w, 500, start, map[string]any{"error": err.Error()})
			return
		}
		if lat.Valid && lng.Valid && ts.Valid {
			v.CurrentLocation = &Location{Latitude: lat.Float64, Longitude: lng.Float64, Timestamp: ts.Time}
		}
		out = append(out, v)
	}
	limit, offset := pageParams(r, 100)
	jsonResponse(w, 200, start, map[string]any{"vehicles": slicePage(out, limit, offset), "total_count": len(out)})
}

func (s *Store) createVehicle(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	var in struct {
		VehicleNumber string `json:"vehicle_number"`
		DriverName    string `json:"driver_name"`
		VehicleType   string `json:"vehicle_type"`
		Phone         string `json:"phone"`
	}
	if decode(r, &in) != nil || in.VehicleNumber == "" || in.DriverName == "" || in.VehicleType == "" || in.Phone == "" {
		jsonResponse(w, 400, start, map[string]any{"error": "vehicle_number, driver_name, vehicle_type and phone are required"})
		return
	}
	id := s.next("veh")
	_, err := s.db.Exec(`
		INSERT INTO vehicles (id, vehicle_number, driver_name, vehicle_type, phone, status, created_at)
		VALUES ($1,$2,$3,$4,$5,'active',NOW())`,
		id, in.VehicleNumber, in.DriverName, in.VehicleType, in.Phone)
	if err != nil {
		if strings.Contains(err.Error(), "vehicles_vehicle_number_key") || strings.Contains(err.Error(), "duplicate") {
			jsonResponse(w, 409, start, map[string]any{"error": "vehicle number already exists"})
			return
		}
		jsonResponse(w, 500, start, map[string]any{"error": err.Error()})
		return
	}
	jsonResponse(w, 201, start, map[string]any{"id": id, "vehicle_number": in.VehicleNumber, "status": "active"})
}

func (s *Store) matches(ctx context.Context, vid, gid, event string) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(1) FROM alert_rules
		WHERE status = 'active' AND geofence_id = $1
		  AND (vehicle_id = '' OR vehicle_id = $2)
		  AND (event_type = $3 OR event_type = 'both')`, gid, vid, event).Scan(&n)
	return n > 0, err
}

func (s *Store) location(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	var in struct {
		VehicleID string    `json:"vehicle_id"`
		Latitude  float64   `json:"latitude"`
		Longitude float64   `json:"longitude"`
		Timestamp time.Time `json:"timestamp"`
	}
	if decode(r, &in) != nil || in.VehicleID == "" || in.Latitude < -90 || in.Latitude > 90 || in.Longitude < -180 || in.Longitude > 180 || in.Timestamp.IsZero() {
		jsonResponse(w, 400, start, map[string]any{"error": "vehicle_id, valid coordinates and ISO timestamp are required"})
		return
	}
	if !s.limiter.allow("loc:"+in.VehicleID, 30, time.Minute) {
		jsonResponse(w, 429, start, map[string]any{"error": "rate limit exceeded for location updates (30/min per vehicle)"})
		return
	}

	ctx := r.Context()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		jsonResponse(w, 500, start, map[string]any{"error": err.Error()})
		return
	}
	defer tx.Rollback()

	var veh Vehicle
	err = tx.QueryRowContext(ctx, `
		SELECT id, vehicle_number, driver_name, vehicle_type, phone, status, created_at
		FROM vehicles WHERE id = $1 FOR UPDATE`, in.VehicleID).
		Scan(&veh.ID, &veh.VehicleNumber, &veh.DriverName, &veh.VehicleType, &veh.Phone, &veh.Status, &veh.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		jsonResponse(w, 404, start, map[string]any{"error": "vehicle not found"})
		return
	}
	if err != nil {
		jsonResponse(w, 500, start, map[string]any{"error": err.Error()})
		return
	}

	// PostGIS: which geofences cover this point?
	rows, err := tx.QueryContext(ctx, `
		SELECT g.id, g.name, g.category, g.description, g.status, g.coordinates, g.created_at,
		       ST_Covers(g.geom, ST_SetSRID(ST_MakePoint($1, $2), 4326)::geography) AS inside,
		       COALESCE(s.inside, FALSE) AS was_inside
		FROM geofences g
		LEFT JOIN vehicle_zone_state s ON s.geofence_id = g.id AND s.vehicle_id = $3
		WHERE g.status = 'active'`, in.Longitude, in.Latitude, in.VehicleID)
	if err != nil {
		jsonResponse(w, 500, start, map[string]any{"error": err.Error()})
		return
	}
	defer rows.Close()

	current := []map[string]string{}
	type hit struct {
		g      Geofence
		inside bool
		was    bool
	}
	var hits []hit
	for rows.Next() {
		var g Geofence
		var raw []byte
		var inside, was bool
		if err := rows.Scan(&g.ID, &g.Name, &g.Category, &g.Description, &g.Status, &raw, &g.CreatedAt, &inside, &was); err != nil {
			jsonResponse(w, 500, start, map[string]any{"error": err.Error()})
			return
		}
		_ = json.Unmarshal(raw, &g.Coordinates)
		hits = append(hits, hit{g: g, inside: inside, was: was})
		if inside {
			current = append(current, map[string]string{"geofence_id": g.ID, "geofence_name": g.Name, "status": "inside"})
		}
	}
	rows.Close()

	type pendingAlert struct {
		v   Violation
		g   Geofence
	}
	var pending []pendingAlert
	for _, h := range hits {
		event := ""
		if h.inside && !h.was {
			event = "entry"
		}
		if !h.inside && h.was {
			event = "exit"
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO vehicle_zone_state (vehicle_id, geofence_id, inside)
			VALUES ($1,$2,$3)
			ON CONFLICT (vehicle_id, geofence_id) DO UPDATE SET inside = EXCLUDED.inside`,
			in.VehicleID, h.g.ID, h.inside); err != nil {
			jsonResponse(w, 500, start, map[string]any{"error": err.Error()})
			return
		}
		if event == "" {
			continue
		}
		ok, err := s.matches(ctx, veh.ID, h.g.ID, event)
		if err != nil {
			jsonResponse(w, 500, start, map[string]any{"error": err.Error()})
			return
		}
		if !ok {
			continue
		}
		v := Violation{
			ID: s.next("evt"), VehicleID: veh.ID, VehicleNumber: veh.VehicleNumber,
			GeofenceID: h.g.ID, GeofenceName: h.g.Name, EventType: event,
			Latitude: in.Latitude, Longitude: in.Longitude, Timestamp: in.Timestamp,
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO violations (id, vehicle_id, vehicle_number, geofence_id, geofence_name, event_type, latitude, longitude, ts)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
			v.ID, v.VehicleID, v.VehicleNumber, v.GeofenceID, v.GeofenceName, v.EventType, v.Latitude, v.Longitude, v.Timestamp); err != nil {
			jsonResponse(w, 500, start, map[string]any{"error": err.Error()})
			return
		}
		pending = append(pending, pendingAlert{v: v, g: h.g})
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE vehicles SET current_lat=$1, current_lng=$2, current_ts=$3 WHERE id=$4`,
		in.Latitude, in.Longitude, in.Timestamp, in.VehicleID); err != nil {
		jsonResponse(w, 500, start, map[string]any{"error": err.Error()})
		return
	}
	if err := tx.Commit(); err != nil {
		jsonResponse(w, 500, start, map[string]any{"error": err.Error()})
		return
	}
	for _, p := range pending {
		go s.broadcast(p.v, veh, p.g)
	}
	jsonResponse(w, 200, start, map[string]any{"vehicle_id": veh.ID, "location_updated": true, "current_geofences": current})
}

func (s *Store) vehicleLocation(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	id := strings.TrimPrefix(r.URL.Path, "/vehicles/location/")
	var v Vehicle
	var lat, lng sql.NullFloat64
	var ts sql.NullTime
	err := s.db.QueryRow(`
		SELECT id, vehicle_number, driver_name, vehicle_type, phone, status, created_at,
		       current_lat, current_lng, current_ts
		FROM vehicles WHERE id = $1`, id).
		Scan(&v.ID, &v.VehicleNumber, &v.DriverName, &v.VehicleType, &v.Phone, &v.Status, &v.CreatedAt, &lat, &lng, &ts)
	if errors.Is(err, sql.ErrNoRows) {
		jsonResponse(w, 404, start, map[string]any{"error": "vehicle not found"})
		return
	}
	if err != nil {
		jsonResponse(w, 500, start, map[string]any{"error": err.Error()})
		return
	}
	cur := map[string]any{}
	gs := []map[string]string{}
	if lat.Valid && lng.Valid && ts.Valid {
		cur = map[string]any{"latitude": lat.Float64, "longitude": lng.Float64, "timestamp": ts.Time}
		rows, err := s.db.Query(`
			SELECT id, name, category FROM geofences
			WHERE status = 'active'
			  AND ST_Covers(geom, ST_SetSRID(ST_MakePoint($1, $2), 4326)::geography)`, lng.Float64, lat.Float64)
		if err != nil {
			jsonResponse(w, 500, start, map[string]any{"error": err.Error()})
			return
		}
		defer rows.Close()
		for rows.Next() {
			var gid, name, cat string
			if err := rows.Scan(&gid, &name, &cat); err != nil {
				jsonResponse(w, 500, start, map[string]any{"error": err.Error()})
				return
			}
			gs = append(gs, map[string]string{"geofence_id": gid, "geofence_name": name, "category": cat})
		}
	}
	jsonResponse(w, 200, start, map[string]any{"vehicle_id": v.ID, "vehicle_number": v.VehicleNumber, "current_location": cur, "current_geofences": gs})
}

func (s *Store) configure(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	var a AlertRule
	if decode(r, &a) != nil || a.GeofenceID == "" || (a.EventType != "entry" && a.EventType != "exit" && a.EventType != "both") {
		jsonResponse(w, 400, start, map[string]any{"error": "geofence_id and event_type (entry, exit, or both) are required"})
		return
	}
	var exists bool
	if err := s.db.QueryRow(`SELECT EXISTS(SELECT 1 FROM geofences WHERE id=$1)`, a.GeofenceID).Scan(&exists); err != nil {
		jsonResponse(w, 500, start, map[string]any{"error": err.Error()})
		return
	}
	if !exists {
		jsonResponse(w, 404, start, map[string]any{"error": "geofence not found"})
		return
	}
	a.AlertID = s.next("alert")
	a.Status = "active"
	a.CreatedAt = time.Now().UTC()
	_, err := s.db.Exec(`
		INSERT INTO alert_rules (alert_id, geofence_id, vehicle_id, event_type, status, created_at)
		VALUES ($1,$2,$3,$4,'active',NOW())`, a.AlertID, a.GeofenceID, a.VehicleID, a.EventType)
	if err != nil {
		jsonResponse(w, 500, start, map[string]any{"error": err.Error()})
		return
	}
	jsonResponse(w, 201, start, map[string]any{"alert_id": a.AlertID, "geofence_id": a.GeofenceID, "vehicle_id": a.VehicleID, "event_type": a.EventType, "status": a.Status})
}

func (s *Store) alerts(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	rows, err := s.db.Query(`
		SELECT a.alert_id, a.geofence_id, a.vehicle_id, a.event_type, a.status, a.created_at,
		       g.name, COALESCE(v.vehicle_number, '')
		FROM alert_rules a
		JOIN geofences g ON g.id = a.geofence_id
		LEFT JOIN vehicles v ON v.id = a.vehicle_id
		ORDER BY a.created_at ASC`)
	if err != nil {
		jsonResponse(w, 500, start, map[string]any{"error": err.Error()})
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	gf := r.URL.Query().Get("geofence_id")
	vf := r.URL.Query().Get("vehicle_id")
	for rows.Next() {
		var a AlertRule
		var gname, vnum string
		if err := rows.Scan(&a.AlertID, &a.GeofenceID, &a.VehicleID, &a.EventType, &a.Status, &a.CreatedAt, &gname, &vnum); err != nil {
			jsonResponse(w, 500, start, map[string]any{"error": err.Error()})
			return
		}
		if gf != "" && gf != a.GeofenceID {
			continue
		}
		if vf != "" && vf != a.VehicleID {
			continue
		}
		m := map[string]any{
			"alert_id": a.AlertID, "geofence_id": a.GeofenceID, "vehicle_id": a.VehicleID,
			"event_type": a.EventType, "status": a.Status, "created_at": a.CreatedAt, "geofence_name": gname,
		}
		if vnum != "" {
			m["vehicle_number"] = vnum
		}
		out = append(out, m)
	}
	limit, offset := pageParams(r, 100)
	jsonResponse(w, 200, start, map[string]any{"alerts": slicePage(out, limit, offset), "total_count": len(out)})
}

func (s *Store) history(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	limit, offset := pageParams(r, 50)
	q := `SELECT id, vehicle_id, vehicle_number, geofence_id, geofence_name, event_type, latitude, longitude, ts FROM violations WHERE 1=1`
	args := []any{}
	n := 1
	if v := r.URL.Query().Get("vehicle_id"); v != "" {
		q += fmt.Sprintf(` AND vehicle_id = $%d`, n)
		args = append(args, v)
		n++
	}
	if v := r.URL.Query().Get("geofence_id"); v != "" {
		q += fmt.Sprintf(` AND geofence_id = $%d`, n)
		args = append(args, v)
		n++
	}
	if v := r.URL.Query().Get("start_date"); v != "" {
		if t, e := time.Parse(time.RFC3339, v); e == nil {
			q += fmt.Sprintf(` AND ts >= $%d`, n)
			args = append(args, t)
			n++
		}
	}
	if v := r.URL.Query().Get("end_date"); v != "" {
		if t, e := time.Parse(time.RFC3339, v); e == nil {
			q += fmt.Sprintf(` AND ts <= $%d`, n)
			args = append(args, t)
			n++
		}
	}
	countQ := "SELECT COUNT(1) FROM (" + q + ") c"
	var total int
	if err := s.db.QueryRow(countQ, args...).Scan(&total); err != nil {
		jsonResponse(w, 500, start, map[string]any{"error": err.Error()})
		return
	}
	q += fmt.Sprintf(` ORDER BY ts DESC LIMIT $%d OFFSET $%d`, n, n+1)
	args = append(args, limit, offset)
	rows, err := s.db.Query(q, args...)
	if err != nil {
		jsonResponse(w, 500, start, map[string]any{"error": err.Error()})
		return
	}
	defer rows.Close()
	out := []Violation{}
	for rows.Next() {
		var v Violation
		if err := rows.Scan(&v.ID, &v.VehicleID, &v.VehicleNumber, &v.GeofenceID, &v.GeofenceName, &v.EventType, &v.Latitude, &v.Longitude, &v.Timestamp); err != nil {
			jsonResponse(w, 500, start, map[string]any{"error": err.Error()})
			return
		}
		out = append(out, v)
	}
	jsonResponse(w, 200, start, map[string]any{"violations": out, "total_count": total})
}

func (s *Store) sse(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	f, ok := w.(http.Flusher)
	if !ok {
		return
	}
	ch := make(chan []byte, 8)
	s.mu.Lock()
	s.subscribers[ch] = struct{}{}
	s.mu.Unlock()
	defer func() { s.mu.Lock(); delete(s.subscribers, ch); close(ch); s.mu.Unlock() }()
	fmt.Fprint(w, ": connected\n\n")
	f.Flush()
	for {
		select {
		case msg := <-ch:
			fmt.Fprintf(w, "data: %s\n\n", msg)
			f.Flush()
		case <-r.Context().Done():
			return
		}
	}
}

func main() {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://geosentinel:geosentinel@localhost:5433/geosentinel?sslmode=disable"
	}
	db, err := openDB(dbURL)
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	defer db.Close()
	s := NewStore(db)
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		status := "ok"
		code := 200
		if err := db.Ping(); err != nil {
			status = "degraded"
			code = 503
		}
		jsonResponse(w, code, time.Now(), map[string]any{"status": status, "db": "postgis"})
	})
	mux.HandleFunc("/geofences", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			s.createGeofence(w, r)
		} else if r.Method == "GET" {
			s.geofences(w, r)
		} else {
			http.Error(w, "method not allowed", 405)
		}
	})
	mux.HandleFunc("/vehicles", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			s.createVehicle(w, r)
		} else if r.Method == "GET" {
			s.vehicles(w, r)
		} else {
			http.Error(w, "method not allowed", 405)
		}
	})
	mux.HandleFunc("/vehicles/location", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			s.location(w, r)
		} else {
			http.Error(w, "method not allowed", 405)
		}
	})
	mux.HandleFunc("/vehicles/location/", s.vehicleLocation)
	mux.HandleFunc("/alerts/configure", s.configure)
	mux.HandleFunc("/alerts", s.alerts)
	mux.HandleFunc("/violations/history", s.history)
	mux.HandleFunc("/ws/alerts", s.sse)
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	log.Printf("geofencing backend listening on :%s (PostGIS)", port)
	log.Fatal(http.ListenAndServe(":"+port, cors(apiKeyAuth(mux))))
}

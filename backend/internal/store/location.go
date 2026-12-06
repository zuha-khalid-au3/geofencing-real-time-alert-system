package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"geofencing-alert-system/internal/httpx"
	"geofencing-alert-system/internal/models"
)

func (s *Store) matches(ctx context.Context, vid, gid, event string) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(1) FROM alert_rules
		WHERE status = 'active' AND geofence_id = $1
		  AND (vehicle_id = '' OR vehicle_id = $2)
		  AND (event_type = $3 OR event_type = 'both')`, gid, vid, event).Scan(&n)
	return n > 0, err
}

func (s *Store) UpdateLocation(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	var in struct {
		VehicleID string    `json:"vehicle_id"`
		Latitude  float64   `json:"latitude"`
		Longitude float64   `json:"longitude"`
		Timestamp time.Time `json:"timestamp"`
	}
	if httpx.Decode(r, &in) != nil || in.VehicleID == "" || in.Latitude < -90 || in.Latitude > 90 || in.Longitude < -180 || in.Longitude > 180 || in.Timestamp.IsZero() {
		httpx.JSON(w, 400, start, map[string]any{"error": "vehicle_id, valid coordinates and ISO timestamp are required"})
		return
	}
	if !s.limiter.allow("loc:"+in.VehicleID, 30, time.Minute) {
		httpx.JSON(w, 429, start, map[string]any{"error": "rate limit exceeded for location updates (30/min per vehicle)"})
		return
	}

	ctx := r.Context()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		httpx.JSON(w, 500, start, map[string]any{"error": err.Error()})
		return
	}
	defer tx.Rollback()

	var veh models.Vehicle
	err = tx.QueryRowContext(ctx, `
		SELECT id, vehicle_number, driver_name, vehicle_type, phone, status, created_at
		FROM vehicles WHERE id = $1 FOR UPDATE`, in.VehicleID).
		Scan(&veh.ID, &veh.VehicleNumber, &veh.DriverName, &veh.VehicleType, &veh.Phone, &veh.Status, &veh.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		httpx.JSON(w, 404, start, map[string]any{"error": "vehicle not found"})
		return
	}
	if err != nil {
		httpx.JSON(w, 500, start, map[string]any{"error": err.Error()})
		return
	}

	rows, err := tx.QueryContext(ctx, `
		SELECT g.id, g.name, g.category, g.description, g.status, g.coordinates, g.created_at,
		       ST_Covers(g.geom, ST_SetSRID(ST_MakePoint($1, $2), 4326)::geography) AS inside,
		       COALESCE(s.inside, FALSE) AS was_inside
		FROM geofences g
		LEFT JOIN vehicle_zone_state s ON s.geofence_id = g.id AND s.vehicle_id = $3
		WHERE g.status = 'active'`, in.Longitude, in.Latitude, in.VehicleID)
	if err != nil {
		httpx.JSON(w, 500, start, map[string]any{"error": err.Error()})
		return
	}
	defer rows.Close()

	current := []map[string]string{}
	type hit struct {
		g      models.Geofence
		inside bool
		was    bool
	}
	var hits []hit
	for rows.Next() {
		var g models.Geofence
		var raw []byte
		var inside, was bool
		if err := rows.Scan(&g.ID, &g.Name, &g.Category, &g.Description, &g.Status, &raw, &g.CreatedAt, &inside, &was); err != nil {
			httpx.JSON(w, 500, start, map[string]any{"error": err.Error()})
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
		v models.Violation
		g models.Geofence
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
			httpx.JSON(w, 500, start, map[string]any{"error": err.Error()})
			return
		}
		if event == "" {
			continue
		}
		ok, err := s.matches(ctx, veh.ID, h.g.ID, event)
		if err != nil {
			httpx.JSON(w, 500, start, map[string]any{"error": err.Error()})
			return
		}
		if !ok {
			continue
		}
		v := models.Violation{
			ID: s.NextID("evt"), VehicleID: veh.ID, VehicleNumber: veh.VehicleNumber,
			GeofenceID: h.g.ID, GeofenceName: h.g.Name, EventType: event,
			Latitude: in.Latitude, Longitude: in.Longitude, Timestamp: in.Timestamp,
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO violations (id, vehicle_id, vehicle_number, geofence_id, geofence_name, event_type, latitude, longitude, ts)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
			v.ID, v.VehicleID, v.VehicleNumber, v.GeofenceID, v.GeofenceName, v.EventType, v.Latitude, v.Longitude, v.Timestamp); err != nil {
			httpx.JSON(w, 500, start, map[string]any{"error": err.Error()})
			return
		}
		pending = append(pending, pendingAlert{v: v, g: h.g})
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE vehicles SET current_lat=$1, current_lng=$2, current_ts=$3 WHERE id=$4`,
		in.Latitude, in.Longitude, in.Timestamp, in.VehicleID); err != nil {
		httpx.JSON(w, 500, start, map[string]any{"error": err.Error()})
		return
	}
	if err := tx.Commit(); err != nil {
		httpx.JSON(w, 500, start, map[string]any{"error": err.Error()})
		return
	}
	for _, p := range pending {
		go s.Broadcast(p.v, veh, p.g)
	}
	httpx.JSON(w, 200, start, map[string]any{"vehicle_id": veh.ID, "location_updated": true, "current_geofences": current})
}

package store

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"geofencing-alert-system/internal/httpx"
	"geofencing-alert-system/internal/models"
)

func (s *Store) ListVehicles(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	rows, err := s.db.Query(`
		SELECT id, vehicle_number, driver_name, vehicle_type, phone, status, created_at,
		       current_lat, current_lng, current_ts
		FROM vehicles ORDER BY created_at ASC`)
	if err != nil {
		httpx.JSON(w, 500, start, map[string]any{"error": err.Error()})
		return
	}
	defer rows.Close()
	out := []models.Vehicle{}
	for rows.Next() {
		var v models.Vehicle
		var lat, lng sql.NullFloat64
		var ts sql.NullTime
		if err := rows.Scan(&v.ID, &v.VehicleNumber, &v.DriverName, &v.VehicleType, &v.Phone, &v.Status, &v.CreatedAt, &lat, &lng, &ts); err != nil {
			httpx.JSON(w, 500, start, map[string]any{"error": err.Error()})
			return
		}
		if lat.Valid && lng.Valid && ts.Valid {
			v.CurrentLocation = &models.Location{Latitude: lat.Float64, Longitude: lng.Float64, Timestamp: ts.Time}
		}
		out = append(out, v)
	}
	limit, offset := httpx.PageParams(r, 100)
	httpx.JSON(w, 200, start, map[string]any{"vehicles": httpx.SlicePage(out, limit, offset), "total_count": len(out)})
}

func (s *Store) CreateVehicle(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	var in struct {
		VehicleNumber string `json:"vehicle_number"`
		DriverName    string `json:"driver_name"`
		VehicleType   string `json:"vehicle_type"`
		Phone         string `json:"phone"`
	}
	if httpx.Decode(r, &in) != nil || in.VehicleNumber == "" || in.DriverName == "" || in.VehicleType == "" || in.Phone == "" {
		httpx.JSON(w, 400, start, map[string]any{"error": "vehicle_number, driver_name, vehicle_type and phone are required"})
		return
	}
	id := s.NextID("veh")
	_, err := s.db.Exec(`
		INSERT INTO vehicles (id, vehicle_number, driver_name, vehicle_type, phone, status, created_at)
		VALUES ($1,$2,$3,$4,$5,'active',NOW())`,
		id, in.VehicleNumber, in.DriverName, in.VehicleType, in.Phone)
	if err != nil {
		if strings.Contains(err.Error(), "vehicles_vehicle_number_key") || strings.Contains(err.Error(), "duplicate") {
			httpx.JSON(w, 409, start, map[string]any{"error": "vehicle number already exists"})
			return
		}
		httpx.JSON(w, 500, start, map[string]any{"error": err.Error()})
		return
	}
	httpx.JSON(w, 201, start, map[string]any{"id": id, "vehicle_number": in.VehicleNumber, "status": "active"})
}

func (s *Store) GetVehicleLocation(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	id := strings.TrimPrefix(r.URL.Path, "/vehicles/location/")
	var v models.Vehicle
	var lat, lng sql.NullFloat64
	var ts sql.NullTime
	err := s.db.QueryRow(`
		SELECT id, vehicle_number, driver_name, vehicle_type, phone, status, created_at,
		       current_lat, current_lng, current_ts
		FROM vehicles WHERE id = $1`, id).
		Scan(&v.ID, &v.VehicleNumber, &v.DriverName, &v.VehicleType, &v.Phone, &v.Status, &v.CreatedAt, &lat, &lng, &ts)
	if errors.Is(err, sql.ErrNoRows) {
		httpx.JSON(w, 404, start, map[string]any{"error": "vehicle not found"})
		return
	}
	if err != nil {
		httpx.JSON(w, 500, start, map[string]any{"error": err.Error()})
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
			httpx.JSON(w, 500, start, map[string]any{"error": err.Error()})
			return
		}
		defer rows.Close()
		for rows.Next() {
			var gid, name, cat string
			if err := rows.Scan(&gid, &name, &cat); err != nil {
				httpx.JSON(w, 500, start, map[string]any{"error": err.Error()})
				return
			}
			gs = append(gs, map[string]string{"geofence_id": gid, "geofence_name": name, "category": cat})
		}
	}
	httpx.JSON(w, 200, start, map[string]any{"vehicle_id": v.ID, "vehicle_number": v.VehicleNumber, "current_location": cur, "current_geofences": gs})
}

package store

import (
	"net/http"
	"time"

	"geofencing-alert-system/internal/httpx"
	"geofencing-alert-system/internal/models"
)

func (s *Store) ConfigureAlert(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	var a models.AlertRule
	if httpx.Decode(r, &a) != nil || a.GeofenceID == "" || (a.EventType != "entry" && a.EventType != "exit" && a.EventType != "both") {
		httpx.JSON(w, 400, start, map[string]any{"error": "geofence_id and event_type (entry, exit, or both) are required"})
		return
	}
	var exists bool
	if err := s.db.QueryRow(`SELECT EXISTS(SELECT 1 FROM geofences WHERE id=$1)`, a.GeofenceID).Scan(&exists); err != nil {
		httpx.JSON(w, 500, start, map[string]any{"error": err.Error()})
		return
	}
	if !exists {
		httpx.JSON(w, 404, start, map[string]any{"error": "geofence not found"})
		return
	}
	a.AlertID = s.NextID("alert")
	a.Status = "active"
	a.CreatedAt = time.Now().UTC()
	_, err := s.db.Exec(`
		INSERT INTO alert_rules (alert_id, geofence_id, vehicle_id, event_type, status, created_at)
		VALUES ($1,$2,$3,$4,'active',NOW())`, a.AlertID, a.GeofenceID, a.VehicleID, a.EventType)
	if err != nil {
		httpx.JSON(w, 500, start, map[string]any{"error": err.Error()})
		return
	}
	httpx.JSON(w, 201, start, map[string]any{"alert_id": a.AlertID, "geofence_id": a.GeofenceID, "vehicle_id": a.VehicleID, "event_type": a.EventType, "status": a.Status})
}

func (s *Store) ListAlerts(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	rows, err := s.db.Query(`
		SELECT a.alert_id, a.geofence_id, a.vehicle_id, a.event_type, a.status, a.created_at,
		       g.name, COALESCE(v.vehicle_number, '')
		FROM alert_rules a
		JOIN geofences g ON g.id = a.geofence_id
		LEFT JOIN vehicles v ON v.id = a.vehicle_id
		ORDER BY a.created_at ASC`)
	if err != nil {
		httpx.JSON(w, 500, start, map[string]any{"error": err.Error()})
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	gf := r.URL.Query().Get("geofence_id")
	vf := r.URL.Query().Get("vehicle_id")
	for rows.Next() {
		var a models.AlertRule
		var gname, vnum string
		if err := rows.Scan(&a.AlertID, &a.GeofenceID, &a.VehicleID, &a.EventType, &a.Status, &a.CreatedAt, &gname, &vnum); err != nil {
			httpx.JSON(w, 500, start, map[string]any{"error": err.Error()})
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
	limit, offset := httpx.PageParams(r, 100)
	httpx.JSON(w, 200, start, map[string]any{"alerts": httpx.SlicePage(out, limit, offset), "total_count": len(out)})
}

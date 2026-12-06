package store

import (
	"fmt"
	"net/http"
	"time"

	"geofencing-alert-system/internal/httpx"
	"geofencing-alert-system/internal/models"
)

func (s *Store) History(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	limit, offset := httpx.PageParams(r, 50)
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
		httpx.JSON(w, 500, start, map[string]any{"error": err.Error()})
		return
	}
	q += fmt.Sprintf(` ORDER BY ts DESC LIMIT $%d OFFSET $%d`, n, n+1)
	args = append(args, limit, offset)
	rows, err := s.db.Query(q, args...)
	if err != nil {
		httpx.JSON(w, 500, start, map[string]any{"error": err.Error()})
		return
	}
	defer rows.Close()
	out := []models.Violation{}
	for rows.Next() {
		var v models.Violation
		if err := rows.Scan(&v.ID, &v.VehicleID, &v.VehicleNumber, &v.GeofenceID, &v.GeofenceName, &v.EventType, &v.Latitude, &v.Longitude, &v.Timestamp); err != nil {
			httpx.JSON(w, 500, start, map[string]any{"error": err.Error()})
			return
		}
		out = append(out, v)
	}
	httpx.JSON(w, 200, start, map[string]any{"violations": out, "total_count": total})
}

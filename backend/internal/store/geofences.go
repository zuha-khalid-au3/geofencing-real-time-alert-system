package store

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"geofencing-alert-system/internal/geo"
	"geofencing-alert-system/internal/httpx"
	"geofencing-alert-system/internal/models"
)

func scanGeofence(row interface{ Scan(dest ...any) error }) (models.Geofence, error) {
	var g models.Geofence
	var raw []byte
	err := row.Scan(&g.ID, &g.Name, &g.Description, &g.Category, &g.Status, &raw, &g.CreatedAt)
	if err != nil {
		return g, err
	}
	_ = json.Unmarshal(raw, &g.Coordinates)
	return g, nil
}

func (s *Store) ListGeofences(w http.ResponseWriter, r *http.Request) {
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
		httpx.JSON(w, 500, start, map[string]any{"error": err.Error()})
		return
	}
	defer rows.Close()
	out := []models.Geofence{}
	for rows.Next() {
		g, err := scanGeofence(rows)
		if err != nil {
			httpx.JSON(w, 500, start, map[string]any{"error": err.Error()})
			return
		}
		out = append(out, g)
	}
	limit, offset := httpx.PageParams(r, 100)
	httpx.JSON(w, 200, start, map[string]any{"geofences": httpx.SlicePage(out, limit, offset), "total_count": len(out)})
}

func (s *Store) CreateGeofence(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	var in struct {
		Name        string              `json:"name"`
		Description string              `json:"description"`
		Coordinates []models.Coordinate `json:"coordinates"`
		Category    string              `json:"category"`
	}
	if httpx.Decode(r, &in) != nil || strings.TrimSpace(in.Name) == "" || strings.TrimSpace(in.Category) == "" {
		httpx.JSON(w, 400, start, map[string]any{"error": "name, category and coordinates are required"})
		return
	}
	wkt, err := geo.PolygonWKT(in.Coordinates)
	if err != nil {
		httpx.JSON(w, 400, start, map[string]any{"error": err.Error()})
		return
	}
	coordsJSON, _ := json.Marshal(in.Coordinates)
	id := s.NextID("geo")
	_, err = s.db.Exec(`
		INSERT INTO geofences (id, name, description, category, status, coordinates, geom, created_at)
		VALUES ($1,$2,$3,$4,'active',$5::jsonb, ST_GeogFromText('SRID=4326;' || $6), NOW())`,
		id, in.Name, in.Description, in.Category, string(coordsJSON), wkt)
	if err != nil {
		httpx.JSON(w, 500, start, map[string]any{"error": err.Error()})
		return
	}
	httpx.JSON(w, 201, start, map[string]any{"id": id, "name": in.Name, "status": "active"})
}

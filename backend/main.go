package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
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
type StoreData struct {
	Geofences  []Geofence                 `json:"geofences"`
	Vehicles   []Vehicle                  `json:"vehicles"`
	Alerts     []AlertRule                `json:"alerts"`
	Violations []Violation                `json:"violations"`
	Inside     map[string]map[string]bool `json:"inside"`
}
type Store struct {
	mu          sync.RWMutex
	data        StoreData
	path        string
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

func NewStore(path string) *Store {
	s := &Store{path: path, subscribers: map[chan []byte]struct{}{}, limiter: newRateLimiter()}
	s.load()
	return s
}
func (s *Store) load() {
	s.data.Inside = map[string]map[string]bool{}
	b, e := os.ReadFile(s.path)
	if e == nil {
		_ = json.Unmarshal(b, &s.data)
		if s.data.Inside == nil {
			s.data.Inside = map[string]map[string]bool{}
		}
	}
}
func (s *Store) save() {
	_ = os.MkdirAll(filepath.Dir(s.path), 0755)
	b, _ := json.MarshalIndent(s.data, "", "  ")
	tmp := s.path + ".tmp"
	if os.WriteFile(tmp, b, 0644) == nil {
		_ = os.Rename(tmp, s.path)
	}
}
func (s *Store) next(prefix string) string {
	return fmt.Sprintf("%s_%d", prefix, time.Now().UnixNano())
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
func method(next http.Handler, m string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != m {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		next.ServeHTTP(w, r)
	})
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

// Optional API-key auth (bonus). Enabled only when API_KEY is set.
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
func (s *Store) matches(vid, gid, event string) bool {
	for _, a := range s.data.Alerts {
		if a.Status == "active" && a.GeofenceID == gid && (a.VehicleID == "" || a.VehicleID == vid) && (a.EventType == event || a.EventType == "both") {
			return true
		}
	}
	return false
}
func (s *Store) broadcast(v Violation, veh Vehicle, geo Geofence) {
	msg, _ := json.Marshal(map[string]any{"event_id": v.ID, "event_type": v.EventType, "timestamp": v.Timestamp, "vehicle": map[string]string{"vehicle_id": veh.ID, "vehicle_number": veh.VehicleNumber, "driver_name": veh.DriverName}, "geofence": map[string]string{"geofence_id": geo.ID, "geofence_name": geo.Name, "category": geo.Category}, "location": map[string]float64{"latitude": v.Latitude, "longitude": v.Longitude}})
	for ch := range s.subscribers {
		select {
		case ch <- msg:
		default:
		}
	}
}

func (s *Store) geofences(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	s.mu.RLock()
	defer s.mu.RUnlock()
	if r.Method == "POST" {
		return
	}
	category := r.URL.Query().Get("category")
	out := []Geofence{}
	for _, g := range s.data.Geofences {
		if category == "" || g.Category == category {
			out = append(out, g)
		}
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
	if err := validatePolygon(in.Coordinates); err != nil {
		jsonResponse(w, 400, start, map[string]any{"error": err.Error()})
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	g := Geofence{ID: s.next("geo"), Name: in.Name, Description: in.Description, Coordinates: in.Coordinates, Category: in.Category, Status: "active", CreatedAt: time.Now().UTC()}
	s.data.Geofences = append(s.data.Geofences, g)
	s.save()
	jsonResponse(w, 201, start, map[string]any{"id": g.ID, "name": g.Name, "status": g.Status})
}
func (s *Store) vehicles(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	s.mu.RLock()
	defer s.mu.RUnlock()
	limit, offset := pageParams(r, 100)
	jsonResponse(w, 200, start, map[string]any{"vehicles": slicePage(s.data.Vehicles, limit, offset), "total_count": len(s.data.Vehicles)})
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
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, v := range s.data.Vehicles {
		if v.VehicleNumber == in.VehicleNumber {
			jsonResponse(w, 409, start, map[string]any{"error": "vehicle number already exists"})
			return
		}
	}
	v := Vehicle{ID: s.next("veh"), VehicleNumber: in.VehicleNumber, DriverName: in.DriverName, VehicleType: in.VehicleType, Phone: in.Phone, Status: "active", CreatedAt: time.Now().UTC()}
	s.data.Vehicles = append(s.data.Vehicles, v)
	s.save()
	jsonResponse(w, 201, start, map[string]any{"id": v.ID, "vehicle_number": v.VehicleNumber, "status": v.Status})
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
	s.mu.Lock()
	defer s.mu.Unlock()
	var veh *Vehicle
	for i := range s.data.Vehicles {
		if s.data.Vehicles[i].ID == in.VehicleID {
			veh = &s.data.Vehicles[i]
			break
		}
	}
	if veh == nil {
		jsonResponse(w, 404, start, map[string]any{"error": "vehicle not found"})
		return
	}
	if s.data.Inside[in.VehicleID] == nil {
		s.data.Inside[in.VehicleID] = map[string]bool{}
	}
	current := []map[string]string{}
	for _, g := range s.data.Geofences {
		inside := pointInPolygon(in.Latitude, in.Longitude, g.Coordinates)
		if inside {
			current = append(current, map[string]string{"geofence_id": g.ID, "geofence_name": g.Name, "status": "inside"})
		}
		was := s.data.Inside[in.VehicleID][g.ID]
		event := ""
		if inside && !was {
			event = "entry"
		}
		if !inside && was {
			event = "exit"
		}
		if event != "" && s.matches(veh.ID, g.ID, event) {
			v := Violation{ID: s.next("evt"), VehicleID: veh.ID, VehicleNumber: veh.VehicleNumber, GeofenceID: g.ID, GeofenceName: g.Name, EventType: event, Latitude: in.Latitude, Longitude: in.Longitude, Timestamp: in.Timestamp}
			s.data.Violations = append(s.data.Violations, v)
			go s.broadcast(v, *veh, g)
		}
		s.data.Inside[in.VehicleID][g.ID] = inside
	}
	veh.CurrentLocation = &Location{in.Latitude, in.Longitude, in.Timestamp}
	s.save()
	jsonResponse(w, 200, start, map[string]any{"vehicle_id": veh.ID, "location_updated": true, "current_geofences": current})
}
func (s *Store) vehicleLocation(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	id := strings.TrimPrefix(r.URL.Path, "/vehicles/location/")
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, v := range s.data.Vehicles {
		if v.ID == id {
			cur := map[string]any{}
			if v.CurrentLocation != nil {
				cur = map[string]any{"latitude": v.CurrentLocation.Latitude, "longitude": v.CurrentLocation.Longitude, "timestamp": v.CurrentLocation.Timestamp}
			}
			gs := []map[string]string{}
			if v.CurrentLocation != nil {
				for _, g := range s.data.Geofences {
					if pointInPolygon(v.CurrentLocation.Latitude, v.CurrentLocation.Longitude, g.Coordinates) {
						gs = append(gs, map[string]string{"geofence_id": g.ID, "geofence_name": g.Name, "category": g.Category})
					}
				}
			}
			jsonResponse(w, 200, start, map[string]any{"vehicle_id": v.ID, "vehicle_number": v.VehicleNumber, "current_location": cur, "current_geofences": gs})
			return
		}
	}
	jsonResponse(w, 404, start, map[string]any{"error": "vehicle not found"})
}
func (s *Store) configure(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	var a AlertRule
	if decode(r, &a) != nil || a.GeofenceID == "" || (a.EventType != "entry" && a.EventType != "exit" && a.EventType != "both") {
		jsonResponse(w, 400, start, map[string]any{"error": "geofence_id and event_type (entry, exit, or both) are required"})
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	found := false
	for _, g := range s.data.Geofences {
		if g.ID == a.GeofenceID {
			found = true
		}
	}
	if !found {
		jsonResponse(w, 404, start, map[string]any{"error": "geofence not found"})
		return
	}
	a.AlertID = s.next("alert")
	a.Status = "active"
	a.CreatedAt = time.Now().UTC()
	s.data.Alerts = append(s.data.Alerts, a)
	s.save()
	jsonResponse(w, 201, start, map[string]any{"alert_id": a.AlertID, "geofence_id": a.GeofenceID, "vehicle_id": a.VehicleID, "event_type": a.EventType, "status": a.Status})
}
func (s *Store) alerts(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := []map[string]any{}
	for _, a := range s.data.Alerts {
		if q := r.URL.Query().Get("geofence_id"); q != "" && q != a.GeofenceID {
			continue
		}
		if q := r.URL.Query().Get("vehicle_id"); q != "" && q != a.VehicleID {
			continue
		}
		m := map[string]any{"alert_id": a.AlertID, "geofence_id": a.GeofenceID, "vehicle_id": a.VehicleID, "event_type": a.EventType, "status": a.Status, "created_at": a.CreatedAt}
		for _, g := range s.data.Geofences {
			if g.ID == a.GeofenceID {
				m["geofence_name"] = g.Name
			}
		}
		for _, v := range s.data.Vehicles {
			if v.ID == a.VehicleID {
				m["vehicle_number"] = v.VehicleNumber
			}
		}
		out = append(out, m)
	}
	limit, offset := pageParams(r, 100)
	jsonResponse(w, 200, start, map[string]any{"alerts": slicePage(out, limit, offset), "total_count": len(out)})
}
func (s *Store) history(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	s.mu.RLock()
	defer s.mu.RUnlock()
	limit, offset := pageParams(r, 50)
	filtered := []Violation{}
	for i := len(s.data.Violations) - 1; i >= 0; i-- {
		v := s.data.Violations[i]
		if q := r.URL.Query().Get("vehicle_id"); q != "" && q != v.VehicleID {
			continue
		}
		if q := r.URL.Query().Get("geofence_id"); q != "" && q != v.GeofenceID {
			continue
		}
		if q := r.URL.Query().Get("start_date"); q != "" {
			t, e := time.Parse(time.RFC3339, q)
			if e == nil && v.Timestamp.Before(t) {
				continue
			}
		}
		if q := r.URL.Query().Get("end_date"); q != "" {
			t, e := time.Parse(time.RFC3339, q)
			if e == nil && v.Timestamp.After(t) {
				continue
			}
		}
		filtered = append(filtered, v)
	}
	jsonResponse(w, 200, start, map[string]any{"violations": slicePage(filtered, limit, offset), "total_count": len(filtered)})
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
	dataPath := os.Getenv("DATA_FILE")
	if dataPath == "" {
		dataPath = "./data/store.json"
	}
	s := NewStore(dataPath)
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		jsonResponse(w, 200, time.Now(), map[string]any{"status": "ok"})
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
	log.Printf("geofencing backend listening on :%s", port)
	log.Fatal(http.ListenAndServe(":"+port, cors(apiKeyAuth(mux))))
}

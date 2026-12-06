package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"geofencing-alert-system/internal/models"
)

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

func New(db *sql.DB) *Store {
	return &Store{db: db, subscribers: map[chan []byte]struct{}{}, limiter: newRateLimiter()}
}

func (s *Store) NextID(prefix string) string {
	return fmt.Sprintf("%s_%d", prefix, time.Now().UnixNano())
}

func (s *Store) DB() *sql.DB { return s.db }

func (s *Store) Broadcast(v models.Violation, veh models.Vehicle, geo models.Geofence) {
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

func (s *Store) Subscribe() chan []byte {
	ch := make(chan []byte, 8)
	s.mu.Lock()
	s.subscribers[ch] = struct{}{}
	s.mu.Unlock()
	return ch
}

func (s *Store) Unsubscribe(ch chan []byte) {
	s.mu.Lock()
	delete(s.subscribers, ch)
	close(ch)
	s.mu.Unlock()
}

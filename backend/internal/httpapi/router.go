package httpapi

import (
	"database/sql"
	"net/http"
	"time"

	"geofencing-alert-system/internal/httpx"
	"geofencing-alert-system/internal/store"
)

func NewHandler(db *sql.DB, s *store.Store) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		status := "ok"
		code := 200
		if err := db.Ping(); err != nil {
			status = "degraded"
			code = 503
		}
		httpx.JSON(w, code, time.Now(), map[string]any{"status": status, "db": "postgis"})
	})
	mux.HandleFunc("/geofences", methodDispatch(map[string]http.HandlerFunc{
		http.MethodPost: s.CreateGeofence,
		http.MethodGet:  s.ListGeofences,
	}))
	mux.HandleFunc("/vehicles", methodDispatch(map[string]http.HandlerFunc{
		http.MethodPost: s.CreateVehicle,
		http.MethodGet:  s.ListVehicles,
	}))
	mux.HandleFunc("/vehicles/location", methodDispatch(map[string]http.HandlerFunc{
		http.MethodPost: s.UpdateLocation,
	}))
	mux.HandleFunc("/vehicles/location/", s.GetVehicleLocation)
	mux.HandleFunc("/alerts/configure", s.ConfigureAlert)
	mux.HandleFunc("/alerts", s.ListAlerts)
	mux.HandleFunc("/violations/history", s.History)
	mux.HandleFunc("/ws/alerts", s.SSE)
	return CORS(APIKeyAuth(mux))
}

func methodDispatch(m map[string]http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h, ok := m[r.Method]; ok {
			h(w, r)
			return
		}
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

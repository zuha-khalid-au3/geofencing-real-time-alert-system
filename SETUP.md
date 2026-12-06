# GeoSentinel — Setup & Submission Guide

## What this solution does

GeoSentinel is a full-stack geofencing and real-time vehicle alert system. The Go API accepts closed polygon geofences and registered vehicles, evaluates each location update with **PostGIS** (`ST_Covers` on geography polygons), detects entry/exit transitions, persists everything in PostgreSQL, and publishes matching events to connected clients through Server-Sent Events (SSE) at the required `/ws/alerts` path. The React + Leaflet dashboard lets you draw geofences on the map, click to place vehicles, configure alert rules, watch live notifications, and filter violation history.

SSE is used instead of WebSocket because the assignment explicitly allows alternative real-time delivery methods. The endpoint remains `/ws/alerts` for compatibility with the specification.

### Bonus knobs

- Location updates are rate-limited to **30 requests/minute per vehicle**
- Set `API_KEY` on the backend (and matching `VITE_API_KEY` on the frontend) to require `X-API-Key` on API calls; leave unset for open local demos
- List endpoints accept `limit` / `offset` pagination query params

## Prerequisites

- macOS with Docker Desktop (recommended), or Go 1.22+, Node.js 20+, and a local PostGIS instance
- Git

## Run locally on macOS without full Compose

```bash
git clone <your-private-repository-url>
cd Geofencing-Real-time-Alert-System

# Terminal 1 — PostGIS only
docker compose up -d db

# Terminal 2
cd backend
# default: postgres://geosentinel:geosentinel@localhost:5433/geosentinel?sslmode=disable
go run ./cmd/server

# Terminal 3
cd frontend
npm install
npm run dev
```

Open <http://localhost:5173>. The backend runs at <http://localhost:8080>. Schema is applied automatically on startup (`CREATE EXTENSION postgis` + tables). Override with `DATABASE_URL` if needed.

## Run with Docker Compose

```bash
docker compose up --build
```

Open <http://localhost:5173>. Stop with `docker compose down`; the named `postgis-data` volume keeps data between restarts. Remove it only when you want a clean demo: `docker compose down -v`.

## API quick test

```bash
# Create a restricted zone
curl -X POST http://localhost:8080/geofences \
  -H 'Content-Type: application/json' \
  -d '{"name":"Central Restricted Zone","description":"Demo zone","coordinates":[[28.610,-77.205],[28.610,-77.185],[28.625,-77.185],[28.625,-77.205],[28.610,-77.205]],"category":"restricted_zone"}'

# Register a vehicle
curl -X POST http://localhost:8080/vehicles \
  -H 'Content-Type: application/json' \
  -d '{"vehicle_number":"DL-01-AB-1234","driver_name":"Aarav Sharma","vehicle_type":"van","phone":"+91 9876543210"}'

# Browse all resources
curl http://localhost:8080/geofences
curl http://localhost:8080/vehicles
curl http://localhost:8080/violations/history
```

Every JSON API response includes `time_ns`, measured from the beginning of the handler through response construction. See the assignment README for the complete endpoint contract.

## Demo flow for the recording

1. Open the dashboard and create a restricted zone using the default closed polygon.
2. Register a vehicle.
3. Configure a `both` alert rule for the new zone and vehicle.
4. In the Vehicles tab, push a location inside the displayed zone. The alert should arrive in the Overview live feed immediately.
5. Push a location outside the zone. The exit alert should appear.
6. Open Violation History and filter by the vehicle or geofence.
7. Show the terminal running `docker compose up --build` and briefly walk through `backend/internal/store/location.go` / `db/schema.sql`, the PostGIS `ST_Covers` query, vehicle zone state, and the SSE broadcaster.

## Production deployment handoff

- **Backend:** deploy `backend/` on Fly.io (or similar). Set `PORT`, `FRONTEND_URL`, and `DATABASE_URL` pointing at a PostGIS-enabled Postgres (Fly Postgres has the `postgis` extension). Schema migrates on boot.
- **Frontend:** deploy the `frontend` directory on Cloudflare Pages (or Vercel/Netlify). Set `VITE_API_URL` to the deployed backend base URL, rebuild, and confirm that the backend CORS origin allows the frontend URL.
- **Repository:** keep the repository private. Do not commit `.env`, tokens, or DB passwords.
- **Submission form:** provide the private GitHub URL, Docker Hub image URL, deployed frontend URL, deployed backend URL, unlisted recording URL, and a ZIP generated from the repository excluding `.git`, `node_modules`, and runtime data.

## Create the code ZIP

```bash
zip -r geosentinel-solution.zip . \
  -x '.git/*' 'frontend/node_modules/*' 'frontend/dist/*' 'backend/data/*' '*.DS_Store'
```

# GeoSentinel — Setup & Submission Guide

## What this solution does

GeoSentinel is a full-stack geofencing and real-time vehicle alert system. The Go API accepts closed polygon geofences and registered vehicles, evaluates each location update with a point-in-polygon algorithm, detects entry/exit transitions, persists records to a JSON data file, and publishes matching events to connected clients through Server-Sent Events (SSE) at the required `/ws/alerts` path. The React + Leaflet dashboard lets you draw geofences on the map, click to place vehicles, configure alert rules, watch live notifications, and filter violation history.

SSE is used instead of WebSocket because the assignment explicitly allows alternative real-time delivery methods. The endpoint remains `/ws/alerts` for compatibility with the specification.

### Bonus knobs

- Location updates are rate-limited to **30 requests/minute per vehicle**
- Set `API_KEY` on the backend (and matching `VITE_API_KEY` on the frontend) to require `X-API-Key` on API calls; leave unset for open local demos
- List endpoints accept `limit` / `offset` pagination query params

## Prerequisites

- macOS with Docker Desktop, or Go 1.22 and Node.js 20+
- Git

## Run locally on macOS without Docker

```bash
git clone <your-private-repository-url>
cd Geofencing-Real-time-Alert-System

# Terminal 1
cd backend
go run .

# Terminal 2
cd frontend
npm install
npm run dev
```

Open <http://localhost:5173>. The backend runs at <http://localhost:8080>. Data is stored in `backend/data/store.json`, which is intentionally ignored from Git so local state is not committed.

## Run with Docker Compose

```bash
docker compose up --build
```

Open <http://localhost:5173>. Stop with `docker compose down`; the named `geofencing-data` volume keeps data between restarts. Remove it only when you want a clean demo: `docker compose down -v`.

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
7. Show the terminal running `docker compose up --build` and briefly walk through `backend/main.go`, the point-in-polygon function, the transition state, and the SSE broadcaster.

## Production deployment handoff

- **Backend:** build and push `backend/Dockerfile` to Docker Hub, then deploy the image on Render, Railway, Fly.io, or another Docker host. Set `PORT`, `DATA_FILE`, `FRONTEND_URL`, and attach persistent storage for `/app/data`.
- **Frontend:** deploy the `frontend` directory on Vercel, Netlify, or Cloudflare Pages. Set `VITE_API_URL` to the deployed backend base URL, rebuild, and confirm that the backend CORS origin allows the frontend URL.
- **Repository:** keep the repository private and add the assessment reviewers as collaborators. Do not commit `.env`, tokens, or local data.
- **Submission form:** provide the private GitHub URL, Docker Hub image URL, deployed frontend URL, deployed backend URL, unlisted recording URL, and a ZIP generated from the repository excluding `.git`, `node_modules`, and runtime data.

## Create the code ZIP

```bash
zip -r geosentinel-solution.zip . \
  -x '.git/*' 'frontend/node_modules/*' 'frontend/dist/*' 'backend/data/*' '*.DS_Store'
```

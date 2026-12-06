# GeoSentinel — Geofencing & Real-time Alert System

An original full-stack implementation of the MapUp geofencing assessment. GeoSentinel monitors vehicle positions against polygonal geofences, detects entry and exit transitions, and delivers matching events to the React dashboard in real time.

## Stack

- Go backend (`cmd/server` + `internal/{models,geo,db,store,httpapi}`) with **PostgreSQL + PostGIS** (`ST_Covers`)
- React + Vite frontend (`src/{api,components,features,map}`) with **Leaflet**
- Server-Sent Events for real-time alerts at `/ws/alerts`
- Docker Compose (PostGIS on host port `5433`)

## Project layout

```
backend/
  cmd/server/          # process entrypoint
  internal/
    models/            # domain types
    geo/               # polygon validation / WKT
    db/                # Postgres open + embedded schema.sql
    store/             # PostGIS queries, transitions, SSE
    httpapi/           # routes + middleware
    httpx/             # JSON helpers, pagination
frontend/src/
  api/                 # fetch client
  components/          # shared UI
  features/            # vehicles, alerts, history forms
  map/                 # Leaflet MapBoard
  App.jsx              # tabs + state
```

## Features

- Draw geofences on the map (click vertices) or use coordinate fallback
- Click the map to set vehicle locations; markers and polygons update live
- Category filter for geofences; PostGIS entry/exit tracking
- Vehicle-specific or global alert rules for entry, exit, or both
- Live alert feed with zone highlight on the map
- Violation history with vehicle, geofence, date range, and pagination
- `time_ns` on every JSON API response
- Bonus: location rate limiting (30/min/vehicle), optional `API_KEY` auth, list pagination, unit tests

## Start

```bash
docker compose up --build
```

Then open <http://localhost:5173>. For a no-Docker macOS workflow, API examples, deployment notes, and the recording walkthrough, read [SETUP.md](SETUP.md).

## API routes

`POST/GET /geofences`, `POST/GET /vehicles`, `POST /vehicles/location`, `GET /vehicles/location/{vehicle_id}`, `POST /alerts/configure`, `GET /alerts`, `GET /violations/history`, and `GET /ws/alerts` are implemented according to the assessment contract.

## Submission placeholders

- GitHub repository (private): https://github.com/zuha-khalid-au3/geofencing-real-time-alert-system
- Docker Hub image: https://hub.docker.com/r/zuhakk/geofencing-alert-backend (`docker pull zuhakk/geofencing-alert-backend:latest`)
- Frontend URL: https://geosentinel-7lu.pages.dev
- Backend URL: https://geosentinel-api.fly.dev
- Demo video: _add after recording_

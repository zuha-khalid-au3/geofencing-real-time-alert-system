# GeoSentinel — Geofencing & Real-time Alert System

An original full-stack implementation of the MapUp geofencing assessment. GeoSentinel monitors vehicle positions against polygonal geofences, detects entry and exit transitions, and delivers matching events to the React dashboard in real time.

## Stack

- Go 1.22 standard-library backend with persistent JSON storage
- React + Vite frontend
- Server-Sent Events for real-time alerts at `/ws/alerts`
- Docker and Docker Compose

## Features

- Create and filter geofences with validated closed polygons
- Register vehicles and push timestamped locations
- Point-in-polygon detection and entry/exit transition tracking
- Vehicle-specific or global alert rules for entry, exit, or both
- Live alert feed with vehicle, zone, event, location, and timestamp
- Violation history with vehicle and geofence filters
- `time_ns` on every JSON API response
- Responsive dashboard and reproducible local/Docker setup

## Start

```bash
docker compose up --build
```

Then open <http://localhost:5173>. For a no-Docker macOS workflow, API examples, deployment notes, and the recording walkthrough, read [SETUP.md](SETUP.md).

## API routes

`POST/GET /geofences`, `POST/GET /vehicles`, `POST /vehicles/location`, `GET /vehicles/location/{vehicle_id}`, `POST /alerts/configure`, `GET /alerts`, `GET /violations/history`, and `GET /ws/alerts` are implemented according to the assessment contract.

## Submission placeholders

- GitHub repository: _add after creating the private repository_
- Docker Hub image: _add after pushing the backend image_
- Frontend URL: _add after deployment_
- Backend URL: _add after deployment_
- Demo video: _add after recording_

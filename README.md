# GeoSentinel — Geofencing & Real-time Alert System

An original full-stack implementation of the MapUp geofencing assessment. GeoSentinel monitors vehicle positions against polygonal geofences, detects entry and exit transitions, and delivers matching events to the React dashboard in real time.

## Stack

- Go 1.22 standard-library backend with persistent JSON storage
- React + Vite frontend with **Leaflet** interactive map
- Server-Sent Events for real-time alerts at `/ws/alerts`
- Docker and Docker Compose

## Features

- Draw geofences on the map (click vertices) or use coordinate fallback
- Click the map to set vehicle locations; markers and polygons update live
- Category filter for geofences; point-in-polygon entry/exit tracking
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

## Submission

- GitHub repository (private): https://github.com/zuha-khalid-au3/geofencing-real-time-alert-system
- Docker Hub image: _add after `docker push` (needs Docker Hub login)_
- Frontend URL: _add after Vercel/Netlify/Cloudflare deploy_
- Backend URL: _add after Docker host deploy (Render/Railway/Fly)_
- Demo video: _add after recording (Loom/YouTube unlisted)_

### MapUp collaborators invited

Invites sent (Write access; free GitHub accounts cannot grant Read-only): `dewanshpatle`, `vedantp`, `ajayap`, `jyotis`, `tanishqs`, `naveenn`, `dewanshp`, `parask`.  
If any account is missing (`asijitp`, `karkuvelpandip`), invite them manually from GitHub → Settings → Collaborators using the emails in the assessment README.

# GeoSentinel — Demo Video Script (UI + Technical Deep Dive)

Use this as a **spoken narration guide**. Target length: **10–14 minutes**.  
Suggested screen layout: browser (dashboard) + IDE/terminal side-by-side when you hit code sections.

**Prep before record**
- Prefer **production** for polish: https://geosentinel-7lu.pages.dev  
  (or local `docker compose up --build` → http://localhost:5173)
- Clear old demo data if needed, or use fresh names (`Demo Zone`, `DL-DEMO-01`)
- Have IDE open on `backend/internal/store/location.go`, `backend/internal/db/schema.sql`, `docker-compose.yml`
- Optional second tab: https://geosentinel-api.fly.dev/health

---

## PART 0 — Intro (≈45s)

**Say:**

> Hi, I’m presenting **GeoSentinel**, my original solution for the MapUp geofencing and real-time alert assessment.
>
> The problem: track vehicles against polygonal geofences, detect **entry** and **exit** transitions, and deliver matching alerts to a dashboard **in real time**.
>
> Stack overview:
> - **Frontend:** React + Vite + Leaflet
> - **Backend:** Go standard library HTTP API
> - **Database:** PostgreSQL with **PostGIS** for spatial containment
> - **Realtime:** Server-Sent Events on the required path `/ws/alerts`
> - **Deploy:** Cloudflare Pages (frontend), Fly.io + PostGIS (backend), Docker Hub image, private GitHub, GitHub Actions auto-deploy

**Show:** README submission links (GitHub, Docker Hub, FE URL, BE URL).

---

## PART 1 — Architecture (≈90s)

**Say:**

> End-to-end flow:
>
> 1. The React dashboard creates geofences and vehicles via REST.
> 2. When a location update is posted, the Go API runs a **PostGIS** query: does this point fall inside each active polygon?
> 3. It compares that result to the vehicle’s **previous inside/outside state**.
> 4. On a transition, if an **alert rule** matches, it writes a **violation** and **broadcasts** an SSE event.
> 5. The browser’s `EventSource` receives it instantly — toast, live feed, map highlight.
>
> Why PostGIS instead of only in-memory point-in-polygon?
> - Persistence across restarts
> - Correct geography on Earth (`geography` type, SRID 4326)
> - Indexed spatial queries (`GIST` on `geom`) that scale beyond a toy demo
> - Still keep JSON coordinates for the map API so the frontend stays simple

**Show briefly:** `docker-compose.yml` — three services: `db` (postgis/postgis), `backend`, `frontend`.

**Say:**

> Locally, Compose starts PostGIS on host port **5433**, the API on **8080**, and the UI on **5173**. On boot the API applies schema SQL: `CREATE EXTENSION postgis` plus all tables.

---

## PART 2 — Data model / schema (≈2 min)

**Open:** `backend/internal/db/schema.sql` (mirrored at `backend/schema.sql`)

**Say (table by table):**

### `geofences`
> Each zone stores:
> - Business fields: name, description, category, status
> - `coordinates` as **JSONB** — the assignment’s `[lat, lng]` ring for the Leaflet map
> - `geom` as **`geography(Polygon, 4326)`** — PostGIS geometry for `ST_Covers`
>
> Categories: delivery_zone, restricted_zone, toll_zone, customer_area.
> Polygon must be **closed** (first point equals last) with at least 4 vertices.

### `vehicles`
> Fleet registry: vehicle number (unique), driver, type, phone.
> After location updates we also store `current_lat`, `current_lng`, `current_ts`.

### `alert_rules`
> Subscribes a geofence to events: `entry`, `exit`, or `both`.
> `vehicle_id` empty means **global** — any vehicle; otherwise vehicle-specific.

### `violations`
> Immutable event log for history UI and auditing: who, which fence, entry/exit, lat/lng, timestamp.

### `vehicle_zone_state`
> **Critical for transitions.** Primary key `(vehicle_id, geofence_id)` with boolean `inside`.
> Without this, every update “inside” a zone would look like a new entry. We only fire when state **changes**.

### Indexes
> GiST on `geom`, plus indexes on category, violation timestamps, and foreign keys for list filters.

---

## PART 3 — Backend deep dive (≈3–4 min)

**Open:** `backend/cmd/server/main.go`, then `internal/store/*.go` and `internal/httpapi/router.go`.

### Boot & middleware
> `main` reads `DATABASE_URL` (defaults to local Compose), opens Postgres via **pgx**, runs migrations, registers routes.
>
> Middleware stack:
> - **CORS** — `FRONTEND_URL` so Cloudflare Pages can call Fly
> - **Optional API key** — if `API_KEY` is set, require `X-API-Key` (health and SSE exempt for easy demos)

### Creating a geofence
> `POST /geofences` validates the closed ring, converts `[lat,lng]` → WKT `POLYGON((lng lat, ...))` because PostGIS expects longitude first, then `ST_GeogFromText` inserts into `geom`.

**Point at:** `polygonWKT` + `createGeofence` INSERT.

### Location update — the core algorithm
**Scroll to:** `internal/store/location.go` — `UpdateLocation` / `ST_Covers` query.

**Say slowly:**

> `POST /vehicles/location` is the heart of the system.
>
> Steps:
> 1. Validate vehicle_id, coordinates, ISO timestamp.
> 2. **Rate limit** — 30 requests per minute per vehicle (bonus) → HTTP 429.
> 3. Start a DB **transaction**, lock the vehicle row with `FOR UPDATE`.
> 4. For every **active** geofence, run:
>
>    `ST_Covers(geofence.geom, point::geography)` → current `inside`  
>    join `vehicle_zone_state` → previous `was_inside`
>
> 5. Classify:
>    - inside and was not → **entry**
>    - not inside and was → **exit**
>    - otherwise → no event
>
> 6. Upsert the new `inside` flag into `vehicle_zone_state`.
> 7. If there is an event, check `alert_rules`: active, same geofence, vehicle blank or matching, event_type equals this event or `both`.
> 8. Insert into `violations`, commit, then **broadcast** over SSE after commit so clients never see rolled-back events.
>
> Response includes `current_geofences` — which zones currently cover the point — plus required `time_ns` on every JSON body.

### Why SSE not WebSocket
> The assignment allows alternative realtime transports. SSE is unidirectional server→client, perfect for alerts, reconnects easily via `EventSource`, and we keep the path name **`/ws/alerts`** for contract compatibility.

**Show:** `internal/store/sse.go` — `text/event-stream`, subscriber map, `data: {...}\n\n`.

### Other endpoints (quick)
> - `GET/POST /vehicles`, `GET /vehicles/location/{id}` (also uses `ST_Covers` for current zones)
> - `POST /alerts/configure`, `GET /alerts`
> - `GET /violations/history` with vehicle, geofence, date range, `limit`/`offset`
> - `GET /health` → `{ status, db: "postgis" }`

### Tests
**Show:** `cd backend && go test ./...`

> Unit tests cover polygon validation, WKT lng/lat ordering, ray-casting helper, rate limiter, and pagination helpers (`internal/geo`, `internal/httpx`, `internal/store`).

---

## PART 4 — Frontend deep dive (≈2 min)

**Open:** `frontend/src/App.jsx` and `frontend/src/map/MapBoard.jsx`.

**Say:**

> Single-page React app. `VITE_API_URL` points at the Go API.
>
> On load it fetches geofences, vehicles, alerts, and history in parallel.
> It opens **`EventSource(API + '/ws/alerts')`**. On message: parse JSON, toast, live feed, highlight geofence on the map, refresh lists.
>
> Tabs:
> - Overview — stats + live alerts
> - Geofences — draw vertices on the map or use forms; category filter
> - Vehicles — register; click map to set lat/lng; push location (or dedicated entry/exit helper buttons)
> - Alert rules — wire zone + vehicle + event type
> - History — filters and pagination
>
> **Leaflet map:** polygons colored by category. In draw/locate modes polygons are non-interactive so map clicks aren’t stolen by the zone layer. Selecting a vehicle focuses related geofences from its alert rules.

---

## PART 5 — Live product demo (≈3–4 min)

Do this on the **deployed** or local dashboard. Speak while clicking.

### 5.1 Health check (optional)
Open API `/health` → show `"db":"postgis","status":"ok"`.

### 5.2 Create geofence
1. Geofences tab → Start drawing → click 3+ map points → name it → category **restricted_zone** → Save.  
2. **Say:** “That hit `POST /geofences`; PostGIS now has a geography polygon.”

### 5.3 Register vehicle
Vehicles tab → number / driver / type / phone → Create.  
**Say:** “`POST /vehicles` — unique vehicle_number enforced in Postgres.”

### 5.4 Configure alert
Alert rules → select geofence + this vehicle → event **both** → Save.  
**Say:** “Without a matching rule, transitions are tracked in zone state but **no** violation or SSE alert is emitted.”

### 5.5 Entry
Vehicles tab → select vehicle → click **inside** the polygon (or use send-inside) → Push location.  
**Expect:** toast ENTRY, Overview live feed, map highlight, history row.  
**Say:** “Previously outside, now `ST_Covers` true → entry → rule matches → violation + SSE.”

### 5.6 Exit
Click **outside** the polygon → Push again.  
**Expect:** EXIT alert.  
**Say:** “State flipped from inside to outside → exit event.”

### 5.7 History
History tab → filter by vehicle/geofence → show both events and pagination.

### 5.8 Bonus mention (10s)
> Also implemented: 30/min location rate limit, optional API key auth, list pagination, and `time_ns` timing on every response.

---

## PART 6 — Deployment & DevOps (≈90s)

**Show:** `.github/workflows/deploy-backend.yml` / `deploy-frontend.yml`, `backend/Dockerfile`, `backend/fly.toml`.

**Say:**

> **Docker:** multi-stage Go build → distroless static image; published to Docker Hub as `zuhakk/geofencing-alert-backend`.
>
> **Backend:** Fly.io app `geosentinel-api`, secrets `DATABASE_URL` and `FRONTEND_URL`, attached Fly Postgres with PostGIS enabled.
>
> **Frontend:** Cloudflare Pages build with `VITE_API_URL` pointing at the Fly API.
>
> **CI:** push to `main` auto-deploys backend and frontend via GitHub Actions.
>
> **Repo:** private GitHub for the assessment submission.

---

## PART 7 — Closing (≈30s)

**Say:**

> To summarize: GeoSentinel is a full-stack geofencing system — React and Leaflet on the front, Go REST plus SSE on the back, PostgreSQL/PostGIS for durable spatial detection and transition state.
>
> Demo showed creating a zone, registering a vehicle, configuring rules, and receiving live entry and exit alerts.
>
> Links again: private GitHub, Docker Hub image, frontend Pages URL, backend Fly URL.
>
> Thank you.

---

## Quick cut checklist (if time is short)

| Must show | Optional if overtime |
|-----------|----------------------|
| Architecture + PostGIS reason | Full middleware walk |
| Schema: geom + vehicle_zone_state | Every index |
| ST_Covers + entry/exit logic | Unit test run |
| SSE path | Dockerfile layers |
| Live entry + exit on UI | Rate limit demo |
| Deployed URLs | CI YAML detail |

---

## Common Q&A (if judges ask / you want voiceover inserts)

**Q: Why SSE not WebSocket?**  
A: Spec allows alternatives; SSE fits server-push alerts; path kept as `/ws/alerts`.

**Q: Why store both JSON and geography?**  
A: JSON matches API/map contract (`[lat,lng]`); geography is for correct spatial ops.

**Q: What if no alert rule?**  
A: Zone state still updates; no violation row and no SSE.

**Q: Boundary points?**  
A: `ST_Covers` treats boundary as inside (covers), which is appropriate for “entered the zone.”

**Q: Scaling?**  
A: GiST spatial index; transactional updates; rate limit protects the location endpoint; DB is the source of truth (not only process memory).

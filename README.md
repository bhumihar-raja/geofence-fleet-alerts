# Geofence & Fleet Alert System

A geofencing and vehicle tracking system: define zones, track vehicles
against them, and push an alert the moment a vehicle crosses a boundary.

- **Backend** — Go 1.23, `net/http`, PostGIS, WebSocket (`gorilla/websocket`)
- **Frontend** — React 18, TypeScript, Vite, Leaflet
- **Infrastructure** — Docker, Docker Compose

```bash
docker compose up --build
# dashboard  http://localhost:5173
# api        http://localhost:8080
```

Full instructions, API examples and the architecture write-up are in
**[SETUP.md](./SETUP.md)**.

---

## Submission links

| | |
|---|---|
| **Deployed dashboard** | https://geofence-web-871k.onrender.com |
| **Deployed API** | https://geofence-api-871k.onrender.com — try [`/health`](https://geofence-api-871k.onrender.com/health) |
| Alert stream | `wss://geofence-api-871k.onrender.com/ws/alerts` |
| Walkthrough video | *(add the unlisted YouTube / Loom link here)* |
| **Docker Hub image** | `abhijeet2806/geofence-alerts-api:1.0.0` — [hub.docker.com](https://hub.docker.com/r/abhijeet2806/geofence-alerts-api) |
| UI design canvas | *(private Claude artifact — share before sending)* |

Both services run on Render's free plans, deployed from
[`render.yaml`](./render.yaml). Two consequences for anyone reviewing this:
the API sleeps after 15 minutes idle and takes roughly 50 seconds to answer
the first request after that (the dashboard's transport pill shows it
reconnecting, then going live), and the free Postgres instance expires on
**27 December 2026**.

The deployment is seeded with the San Francisco scenario — four zones, one of
each category, five vehicles and two alert rules — so the dashboard shows a
working system on first load rather than an empty one.

---

## What is implemented

**All nine endpoints**, at the exact paths and methods specified, each
returning `time_ns`:

| Method | Path |
|---|---|
| `POST` | `/geofences` |
| `GET` | `/geofences` *(optional `category`)* |
| `POST` | `/vehicles` |
| `GET` | `/vehicles` |
| `POST` | `/vehicles/location` |
| `GET` | `/vehicles/location/{vehicle_id}` |
| `POST` | `/alerts/configure` |
| `GET` | `/alerts` *(optional `geofence_id`, `vehicle_id`)* |
| `GET` | `/violations/history` *(optional `vehicle_id`, `geofence_id`, `start_date`, `end_date`, `limit`)* |

Plus `GET /ws/alerts` for the real-time stream and `GET /health` for
container health checks.

Two additions beyond the specified set, each on its own path so none of the
above change shape or behaviour — the dashboard needs them to satisfy the
"view and manage existing alerts" requirement:

| Method | Path | Why |
|---|---|---|
| `PATCH` | `/alerts/{alert_id}` | pause or resume a rule without deleting it |
| `DELETE` | `/alerts/{alert_id}` | remove a rule; delivered alerts stay in history |

**Five dashboard screens** — live operations with the fleet map and alert
feed, geofence drawing and management, vehicle registration and location
updates, alert rule configuration, and violation history with filters and
pagination.

**Bonus items from the brief**, all four: per-vehicle rate limiting on
`POST /vehicles/location`, optional API-key authentication, pagination on
every list endpoint, and unit tests over the geospatial and
transition-detection logic.

---

## Design decisions worth a reviewer's attention

- **Entry and exit are transitions, not states.** `vehicle_geofence_state`
  records which zones each vehicle is currently inside; a location update
  diffs the new containment set against it inside one transaction that locks
  the vehicle row first. A burst of fixes for one vehicle therefore cannot
  race into a duplicate or a missing event.
- **Containment runs in PostGIS**, as `ST_Covers` against a
  `geography(POLYGON, 4326)` column with a GiST index — an index lookup on
  the spheroid, not a scan over every zone on a flat projection. The same
  test exists in Go so it can be unit-tested without a database.
- **The latitude/longitude swap happens in one place.** The API speaks
  `[lat, lng]`, PostGIS wants `(lng, lat)`, and exactly one function converts
  each way.
- **Alert delivery never blocks the HTTP response.** The transaction stores
  the violation and the alert; broadcasting only queues onto a channel, and a
  single hub goroutine fans out. A client that cannot keep up is dropped
  rather than allowed to stall every other client.
- **Every crossing is recorded even when no rule is listening**, so enabling
  a rule later does not leave a hole in history.
- **Colour is never the only signal in the UI.** Zone categories differ in
  lightness as well as hue, the restricted zone is dashed as well as red, and
  every zone and alert is labelled with its category in text.

Known limits and the scaling path are written up at the end of
[SETUP.md](./SETUP.md#known-limits-and-what-i-would-do-next).

---

## Repository layout

```
backend/
  cmd/server/            boot, signals, graceful shutdown
  internal/api/          routing, middleware, handlers, rate limiting
  internal/store/        SQL, the location transaction, embedded migrations
  internal/geo/          ring validation, axis order, point-in-polygon
  internal/realtime/     WebSocket hub
  internal/httpx/        the time_ns response envelope
  internal/models/       shared domain types
  Dockerfile
frontend/
  src/api/               typed client for every endpoint
  src/hooks/             the alert stream with backoff and polling fallback
  src/components/        shell, map, feed, toast, shared UI
  src/pages/             the five screens
  Dockerfile, nginx.conf
docker-compose.yml
SETUP.md
```

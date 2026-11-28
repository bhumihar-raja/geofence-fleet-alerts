# Setup

Geofencing and vehicle tracking service: a Go API backed by PostGIS, a
WebSocket alert stream, and a React dashboard.

- [Prerequisites](#prerequisites)
- [Run everything with Docker Compose](#run-everything-with-docker-compose)
- [Run the pieces locally](#run-the-pieces-locally)
- [Configuration](#configuration)
- [API testing guide](#api-testing-guide)
- [Watching the alert stream](#watching-the-alert-stream)
- [Frontend usage guide](#frontend-usage-guide)
- [Architecture overview](#architecture-overview)
- [Tests](#tests)
- [Deployment](#deployment)

---

## Prerequisites

| Tool | Version | Needed for |
|---|---|---|
| Docker + Compose v2 | 24+ | the one-command path |
| Go | 1.23+ | running the API outside Docker |
| Node.js | 20+ | running the dashboard outside Docker |
| PostgreSQL + PostGIS | 16 / 3.4 | only if you are not using Compose |

Nothing else is required. The Go module has two direct dependencies
(`pgx/v5`, `gorilla/websocket`); the frontend has four (React, React Router,
Leaflet, react-leaflet).

---

## Run everything with Docker Compose

```bash
git clone <this-repo>
cd mapup-assignment
docker compose up --build
```

That starts three containers:

| Service | URL | Notes |
|---|---|---|
| `db` | `localhost:5432` | `postgis/postgis:16-3.4` |
| `api` | http://localhost:8080 | migrations run at boot |
| `web` | http://localhost:5173 | nginx serving the built dashboard |

The schema is applied automatically on startup — there is no separate
migration step. `SEED_DEMO_DATA=true` is set in `docker-compose.yml`, so the
first boot also loads the San Francisco scenario: four zones (one of each
category), five vehicles, and two alert rules. It is skipped if any geofence
already exists, so restarting never duplicates data.

Check it is up:

```bash
curl -s http://localhost:8080/health
# {"status":"ok","ws_clients":0,"time_ns":"412930"}
```

To start from an empty system, set `SEED_DEMO_DATA: "false"` and reset the
volume:

```bash
docker compose down -v && docker compose up --build
```

---

## Run the pieces locally

### Database

```bash
docker run --rm -p 5432:5432 \
  -e POSTGRES_USER=geofence \
  -e POSTGRES_PASSWORD=geofence \
  -e POSTGRES_DB=geofence \
  postgis/postgis:16-3.4
```

### API

```bash
cd backend
go mod download      # go.sum is committed, so this is checksum-verified
export DATABASE_URL="postgres://geofence:geofence@localhost:5432/geofence?sslmode=disable"
export ALLOW_UNAUTHENTICATED=true   # or set API_KEY; the server refuses to start without one
export SEED_DEMO_DATA=true          # optional
go run ./cmd/server
```

### Dashboard

```bash
cd frontend
cp .env.example .env.local
npm install
npm run dev          # http://localhost:5173
```

---

## Configuration

All backend configuration is environment variables.

| Variable | Default | Meaning |
|---|---|---|
| `PORT` | `8080` | HTTP listen port |
| `DATABASE_URL` | *(required)* | Postgres DSN; the database must have PostGIS |
| `CORS_ALLOWED_ORIGINS` | `*` | Comma-separated origins, or `*` |
| `API_KEY` | *(empty)* | When set, every route except `/health` requires `X-API-Key` |
| `ALLOW_UNAUTHENTICATED` | *(unset)* | `true` to serve the API with no credential. **Required when `API_KEY` is unset — the server refuses to start otherwise** |
| `LOCATION_RATE_LIMIT_PER_MINUTE` | `120` | Per-vehicle cap on `POST /vehicles/location`; `0` disables |
| `SEED_DEMO_DATA` | *(unset)* | `true` loads the demo scenario on an empty database |

Frontend (build-time, since Vite inlines them):

| Variable | Default |
|---|---|
| `VITE_API_BASE_URL` | `http://localhost:8080` |
| `VITE_WS_URL` | `ws://localhost:8080/ws/alerts` |
| `VITE_API_KEY` | *(unset — only needed if the API runs with `API_KEY`)* |

---

### A note on authentication

The deployed demo is readable without a credential on purpose, so a reviewer
can exercise every endpoint with `curl`. That is a stated choice, not an
oversight: the server **refuses to boot** unless either `API_KEY` is set or
`ALLOW_UNAUTHENTICATED=true` is present, and it logs a warning naming exactly
what is exposed when it runs open. A deployment cannot drift into serving
driver names and live positions anonymously by forgetting a variable.

Setting `API_KEY` requires `X-API-Key` on every route except `/health`. The
key may also be passed as `?api_key=` on `/ws/alerts` alone, because browsers
cannot set headers on a WebSocket handshake; it is rejected in the query
string everywhere else, so a credential never ends up in browser history or a
proxy log for an ordinary request. Comparison is constant-time.

One limit worth stating plainly: a single shared key handed to a browser SPA
is obscurity rather than access control, because Vite inlines `VITE_API_KEY`
into the public bundle at build time. Real multi-user auth belongs behind a
session flow with the server holding the credential — out of scope here, and
noted rather than pretended away.

## API testing guide

Every response includes `time_ns`, the handler's execution time in
nanoseconds, measured around the whole handler including database work.

Status codes: `201 Created` for the three `POST` endpoints that create a
resource, `200 OK` for reads and for `POST /vehicles/location` (which records
rather than creates), `400` for validation failures, `404` for an unknown
vehicle or geofence, `409` for a duplicate `vehicle_number` or an identical
alert rule, `429` when the per-vehicle location rate limit is hit. Paths,
methods and field names are exactly as specified.

Errors share one envelope, and `details` lists every rule that failed rather
than only the first:

```json
{"error":{"code":"validation_error","message":"…","details":["…"]},"time_ns":"118400"}
```

### 1. Create a geofence

```bash
curl -s -X POST http://localhost:8080/geofences \
  -H 'Content-Type: application/json' \
  -d '{
    "name": "Downtown Delivery Zone",
    "description": "Main delivery area for downtown customers",
    "coordinates": [
      [37.7749, -122.4194],
      [37.7849, -122.4194],
      [37.7849, -122.4094],
      [37.7749, -122.4094],
      [37.7749, -122.4194]
    ],
    "category": "delivery_zone"
  }'
```

```json
{"id":"geo_4f2a91c3b8d7","name":"Downtown Delivery Zone","status":"active","time_ns":"3182400"}
```

Validation is reported in full rather than one rule at a time:

```bash
curl -s -X POST http://localhost:8080/geofences \
  -H 'Content-Type: application/json' \
  -d '{"name":"Broken","category":"delivery_zone",
       "coordinates":[[137.77,-122.41],[37.78,-122.41],[37.78,-122.40]]}'
```

```json
{
  "error": {
    "code": "validation_error",
    "message": "The coordinates are not a valid polygon.",
    "details": [
      "a polygon needs at least 4 points (3 unique plus the closing repeat), got 3",
      "point 1 latitude 137.77 is outside -90 to 90",
      "the ring is not closed: the last point [37.78, -122.4] must repeat the first [137.77, -122.41]"
    ]
  },
  "time_ns": "118400"
}
```

### 2. List geofences

```bash
curl -s "http://localhost:8080/geofences"
curl -s "http://localhost:8080/geofences?category=restricted_zone"
```

### 3. Register a vehicle

```bash
curl -s -X POST http://localhost:8080/vehicles \
  -H 'Content-Type: application/json' \
  -d '{
    "vehicle_number": "KA-01-AB-1234",
    "driver_name": "John Doe",
    "vehicle_type": "truck",
    "phone": "+14155550142"
  }'
```

```json
{"id":"veh_7b1d93e2a4c6","vehicle_number":"KA-01-AB-1234","status":"active","time_ns":"2104800"}
```

### 4. List vehicles

```bash
curl -s http://localhost:8080/vehicles
```

### 5. Configure an alert rule

Omit `vehicle_id` and the rule applies to every vehicle, including ones
registered later.

```bash
curl -s -X POST http://localhost:8080/alerts/configure \
  -H 'Content-Type: application/json' \
  -d '{"geofence_id":"geo_4f2a91c3b8d7","event_type":"both"}'
```

### 6. Move a vehicle and trigger an alert

Outside the zone first, then inside it. The second call is the one that
produces an `entry` event.

```bash
# outside
curl -s -X POST http://localhost:8080/vehicles/location \
  -H 'Content-Type: application/json' \
  -d '{"vehicle_id":"veh_7b1d93e2a4c6","latitude":37.7600,"longitude":-122.4500,
       "timestamp":"2026-01-15T10:30:00Z"}'

# inside -> entry event, pushed to every WebSocket client
curl -s -X POST http://localhost:8080/vehicles/location \
  -H 'Content-Type: application/json' \
  -d '{"vehicle_id":"veh_7b1d93e2a4c6","latitude":37.7800,"longitude":-122.4150,
       "timestamp":"2026-01-15T10:35:00Z"}'
```

```json
{
  "vehicle_id": "veh_7b1d93e2a4c6",
  "location_updated": true,
  "current_geofences": [
    {"geofence_id":"geo_4f2a91c3b8d7","geofence_name":"Downtown Delivery Zone","status":"inside"}
  ],
  "time_ns": "4210300"
}
```

### 7. Current location and zone status

```bash
curl -s http://localhost:8080/vehicles/location/veh_7b1d93e2a4c6
```

### 8. List alert rules

```bash
curl -s "http://localhost:8080/alerts"
curl -s "http://localhost:8080/alerts?geofence_id=geo_4f2a91c3b8d7"
curl -s "http://localhost:8080/alerts?vehicle_id=veh_7b1d93e2a4c6"
```

### 8b. Pause, resume or delete a rule

Not part of the specified endpoint set — added on separate paths so the nine
above are untouched. Pausing stops a rule matching immediately while keeping
it configured; deleting it leaves the alerts it already delivered in history.

```bash
# pause
curl -s -X PATCH http://localhost:8080/alerts/alert_789 \
  -H 'Content-Type: application/json' -d '{"status":"paused"}'

# resume
curl -s -X PATCH http://localhost:8080/alerts/alert_789 \
  -H 'Content-Type: application/json' -d '{"status":"active"}'

# delete
curl -s -X DELETE http://localhost:8080/alerts/alert_789
# {"alert_id":"alert_789","status":"deleted","time_ns":"412300"}
```

### 9. Violation history

```bash
curl -s "http://localhost:8080/violations/history?vehicle_id=veh_7b1d93e2a4c6&limit=100"
curl -s "http://localhost:8080/violations/history?start_date=2026-01-01T00:00:00Z&end_date=2026-02-01T00:00:00Z"
```

`total_count` is the number of rows matching the filter before `limit` is
applied, so it drives pagination. `limit` defaults to 50 and is capped at
500; `offset` is also accepted.

---

## Watching the alert stream

With [`websocat`](https://github.com/vi/websocat):

```bash
websocat ws://localhost:8080/ws/alerts
```

On connect the server replays its 25 most recent alerts oldest-first, so a
client that reconnects after a drop closes its own gap. Each frame:

```json
{
  "event_id": "evt_9f21c4a8b3d1",
  "event_type": "entry",
  "timestamp": "2026-01-15T10:35:00Z",
  "vehicle": {
    "vehicle_id": "veh_7b1d93e2a4c6",
    "vehicle_number": "KA-01-AB-1234",
    "driver_name": "John Doe"
  },
  "geofence": {
    "geofence_id": "geo_4f2a91c3b8d7",
    "geofence_name": "Downtown Delivery Zone",
    "category": "delivery_zone"
  },
  "location": {"latitude": 37.78, "longitude": -122.415}
}
```

Run the `websocat` command in one terminal and step 6 in another to watch the
alert land as the location update returns.

---

## Frontend usage guide

Five screens, reachable from the left rail.

**Live operations** — the fleet map with every zone and every reporting
vehicle, four KPI tiles, and the live alert feed. A restricted-zone entry
also raises a toast that stays until acknowledged; everything else lives in
the feed. The pill in the top right is the transport's health and is never
silent: `Connecting…`, `WebSocket live`, `Reconnecting · attempt n of 8`, or
`Polling every 5s`.

**Geofences** — click the map to place each corner of a new zone. The panel
on the right lists the coordinates as you go, adds the closing point for you,
and shows the four validation rules passing or failing before you submit. The
table below filters by category.

**Vehicles** — register a vehicle, see the fleet, and send a location update.
The table shows each vehicle's current position, how long ago it reported,
and which zones it is inside right now; it refreshes every 10 seconds, on
every incoming alert, and immediately after you send an update. Click the map
to fill latitude and longitude, or type them. After sending, the panel shows
the raw response: `location_updated`, the geofences the vehicle is now
inside, and `time_ns`.

**Alert rules** — build a rule from a geofence, an optional vehicle and an
event type, with a plain-English read-back of what it will do. Existing rules
can be paused, resumed or deleted from the table; deleting takes two clicks
rather than a browser dialog. The coverage card flags zones nobody is
listening to, and calls out restricted zones without a rule separately.

**Violation history** — filter by vehicle, geofence and date range, page
through results against `total_count`, and see the query's `time_ns` in the
footer.

---

## Architecture overview

```
┌──────────────┐   REST (JSON, time_ns)    ┌─────────────────────────────┐
│  React SPA   │ ────────────────────────► │  Go API (net/http, 1.23)    │
│  Vite        │ ◄──────────────────────── │                             │
│  Leaflet     │      WebSocket /ws/alerts │  api ─ store ─ realtime     │
└──────────────┘                           └──────────────┬──────────────┘
                                                          │ pgx
                                                   ┌──────▼──────┐
                                                   │  PostGIS    │
                                                   │  GiST index │
                                                   └─────────────┘
```

**Packages**

| Package | Responsibility |
|---|---|
| `cmd/server` | boot, signal handling, graceful shutdown |
| `internal/config` | environment configuration |
| `internal/api` | routing, middleware, handlers, rate limiting |
| `internal/store` | every SQL statement, the location transaction, migrations |
| `internal/geo` | ring validation, axis-order conversion, point-in-polygon |
| `internal/realtime` | WebSocket hub |
| `internal/httpx` | the `time_ns` response envelope |
| `internal/models` | domain types shared by store and API |

**Point-in-polygon.** Containment is `ST_Covers(geom, point)` against a
`geography(POLYGON, 4326)` column with a GiST index, so it is an index lookup
rather than a scan over every zone, and it is computed on the spheroid rather
than on a flat projection. The same test is implemented in Go
(`geo.Ring.Contains`, ray casting) so detection can be unit-tested without a
database and as a fallback.

**Axis order.** The API speaks `[latitude, longitude]`; PostGIS wants
`(longitude, latitude)`. The swap happens in exactly one function,
`geo.Ring.ToWKT`, and on the way back in `ringFromGeoJSON`, so it cannot
drift between call sites.

**Entry and exit are transitions**, so detecting them needs the previous
state. `vehicle_geofence_state` holds the zones each vehicle is currently
inside; a location update compares the new containment set against it. One
transaction does the whole thing and starts by locking the vehicle row, so a
burst of fixes for the same vehicle serialises and cannot produce a duplicate
or a missing event. Different vehicles do not contend.

**Alerts never block the response.** The transaction records the violation
and, when a rule matches, the alert event. Delivery happens after the commit:
`Hub.Broadcast` only queues onto a buffered channel, and a single hub
goroutine fans out to clients. A client whose buffer is full is disconnected
rather than allowed to stall the broadcast — it reconnects and backfills.

**Every crossing is recorded**, whether or not a rule was listening. Rules
decide what gets pushed, not what gets stored, so turning a rule on later
does not leave a hole in history.

### Known limits and what I would do next

- **The dashboard asks for one position per vehicle.** That is `N` requests
  on the Live Operations screen. Fine at demo scale; a `GET /fleet/positions`
  returning every current position is the first thing I would add.
- **`total_count` on history is a window function over the filtered set.**
  Beyond a few million rows that count gets expensive and should become an
  estimate or a keyset cursor.
- **The rate limiter and the hub are per-process.** Two replicas means two
  independent limiters and two client sets. Scaling out needs the limiter in
  Redis and the alert fan-out over Postgres `LISTEN/NOTIFY` or a broker, with
  each instance subscribing and serving its own sockets.
- **No authentication by default.** `API_KEY` is a shared secret, which is
  enough to keep a deployed demo private but is not per-user auth.
- **`docker compose up` has not been run against this code.** It was written
  on a machine without Docker; the Go and npm builds both pass natively, so
  the images are likely sound, but that is inference rather than evidence.

---

## Tests

```bash
cd backend
go test ./...
```

The suite covers the parts where a subtle mistake would be invisible in a
demo: coordinate validation and every rule it enforces, the latitude/longitude
swap in `ToWKT`, point-in-polygon on convex and concave shapes, and the
entry/exit diff (first fix, staying put, crossing straight from one zone to
another, overlapping zones).

---

## Deployment

**Backend** — the image is a two-stage build ending in Alpine with a
non-root user and a static binary:

```bash
cd backend
docker build -t <dockerhub-user>/geofence-alerts-api:1.0.0 .
docker push <dockerhub-user>/geofence-alerts-api:1.0.0
```

Deploy it anywhere that runs a container (Render, Fly.io, Railway, Cloud
Run). Set `DATABASE_URL` to a Postgres with PostGIS enabled, and
`CORS_ALLOWED_ORIGINS` to the dashboard's origin.

**Frontend** — a static Vite build. On Vercel, Netlify or Cloudflare Pages
set the root to `frontend/`, build with `npm run build`, publish `dist/`, and
set `VITE_API_BASE_URL` in the build environment. It is inlined at build
time, so changing it needs a rebuild, not a restart. The alert socket URL is
derived from it — including the upgrade to `wss://` when the API is on HTTPS,
which a browser requires of a page served over TLS — so `VITE_WS_URL` only
needs setting if the socket lives somewhere else entirely.

### Render, in one blueprint

`render.yaml` at the repo root describes the whole stack: a free Postgres
instance, the API built from `backend/Dockerfile`, and the dashboard as a
static site with the SPA rewrite already configured.

1. Render Dashboard → **New → Blueprint** → select this repository.
2. Render creates `geofence-db`, `geofence-api` and `geofence-web`, wiring
   `DATABASE_URL` automatically.
3. After the first deploy, copy the API's URL and set the static site's
   `VITE_API_BASE_URL` to it, then redeploy the static site. Vite inlines the
   value at build time, so Render cannot interpolate it for you.
4. Optionally narrow `CORS_ALLOWED_ORIGINS` on the API from `*` to the
   dashboard's origin.

Two things to know about the free plans used in the blueprint. A free web
service sleeps after 15 minutes idle and takes around 50 seconds to wake —
the dashboard's socket reconnects on its own once it does, and the transport
pill shows exactly that happening. A free Postgres instance expires after 30
days.

PostGIS is the one dependency worth checking first: the migration runs
`CREATE EXTENSION IF NOT EXISTS postgis` on boot, which needs the database
user to be allowed to create it. Render's managed Postgres supports PostGIS,
and the blueprint's database owner has the rights. If a deploy fails at that
line, connect with `psql` and run `CREATE EXTENSION postgis;` once by hand,
then redeploy.

### Running the published image

The backend is on Docker Hub as a multi-architecture image (linux/amd64 and
linux/arm64):

```bash
docker run --rm -p 8080:8080 \
  -e DATABASE_URL="postgres://user:pass@host:5432/geofence?sslmode=require" \
  -e ALLOW_UNAUTHENTICATED=true \
  abhijeet2806/geofence-alerts-api:1.0.0
```

The database must have PostGIS available; the schema is applied on boot.

A note on how it was built: this image is produced with
[`ko`](https://ko.build), which builds and pushes an OCI image without a
Docker daemon, on a machine that had none. It is the same `./cmd/server`
binary, on a distroless static base, running as a non-root user with CA
certificates included. `backend/Dockerfile` remains the canonical build and
is what Docker Compose and Render use; the two differ only in base image, not
in the program they run.

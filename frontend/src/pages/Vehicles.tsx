import { useCallback, useEffect, useMemo, useState } from "react";
import { ApiError, api, formatTimeNs } from "../api/client";
import type {
  GeofenceContext,
  GeofenceMembership,
  LatLng,
  VehicleLocation,
} from "../api/types";
import { AppShell } from "../components/AppShell";
import { MapLegend, MapView } from "../components/MapView";
import { SearchSelect } from "../components/SearchSelect";
import {
  Banner,
  Card,
  CategoryChip,
  EmptyState,
  Field,
  StreamPill,
  TableSkeleton,
} from "../components/ui";
import { useAppData } from "../state/AppData";

const VEHICLE_TYPES = ["truck", "van", "car", "motorcycle"];

function nowIso(): string {
  return new Date().toISOString().replace(/\.\d{3}Z$/, "Z");
}

/** The live position and zone membership shown against each vehicle. */
interface Snapshot {
  location: VehicleLocation | null;
  geofences: GeofenceContext[];
}

/** "2 m ago" style age, so a stale tracker is obvious at a glance. */
function age(iso: string): string {
  const seconds = Math.max(0, (Date.now() - new Date(iso).getTime()) / 1000);
  if (seconds < 60) return `${Math.floor(seconds)}s ago`;
  if (seconds < 3600) return `${Math.floor(seconds / 60)}m ago`;
  if (seconds < 86400) return `${Math.floor(seconds / 3600)}h ago`;
  return `${Math.floor(seconds / 86400)}d ago`;
}

export function VehiclesPage() {
  const { geofences, vehicles, categoryById, loading, error, reload, stream } =
    useAppData();

  // --- register -------------------------------------------------------------
  const [form, setForm] = useState({
    vehicle_number: "",
    driver_name: "",
    vehicle_type: "truck",
    phone: "",
  });
  const [registering, setRegistering] = useState(false);
  const [registerError, setRegisterError] = useState<ApiError | null>(null);
  const [registered, setRegistered] = useState<string | null>(null);

  // --- location update ------------------------------------------------------
  const [vehicleId, setVehicleId] = useState("");
  const [lat, setLat] = useState("");
  const [lng, setLng] = useState("");
  const [timestamp, setTimestamp] = useState(nowIso());
  const [sending, setSending] = useState(false);
  const [sendError, setSendError] = useState<ApiError | null>(null);
  const [result, setResult] = useState<{
    inside: GeofenceMembership[];
    entered: string[];
    exited: string[];
    timeNs: string;
  } | null>(null);

  useEffect(() => {
    if (!vehicleId && vehicles.length > 0) setVehicleId(vehicles[0].id);
  }, [vehicles, vehicleId]);

  const vehicleOptions = useMemo(
    () =>
      vehicles.map((v) => ({
        value: v.id,
        label: v.vehicle_number,
        hint: v.driver_name,
      })),
    [vehicles],
  );

  // Current position and zone membership per vehicle, for the fleet table.
  const [snapshots, setSnapshots] = useState<Record<string, Snapshot>>({});

  const loadSnapshots = useCallback(async () => {
    if (vehicles.length === 0) {
      setSnapshots({});
      return;
    }
    const results = await Promise.allSettled(
      vehicles.map((v) => api.getVehicleLocation(v.id)),
    );
    const next: Record<string, Snapshot> = {};
    results.forEach((result, index) => {
      if (result.status !== "fulfilled") return;
      next[vehicles[index].id] = {
        location: result.value.current_location,
        geofences: result.value.current_geofences,
      };
    });
    setSnapshots(next);
  }, [vehicles]);

  useEffect(() => {
    void loadSnapshots();
    const id = window.setInterval(() => void loadSnapshots(), 10_000);
    return () => window.clearInterval(id);
  }, [loadSnapshots]);

  // A crossing moves a vehicle, so refresh the table when one arrives.
  const newestAlertId = stream.items[0]?.id;
  useEffect(() => {
    if (newestAlertId) void loadSnapshots();
  }, [newestAlertId, loadSnapshots]);

  async function register(event: React.FormEvent) {
    event.preventDefault();
    if (registering) return;

    setRegistering(true);
    setRegisterError(null);
    setRegistered(null);

    try {
      const created = await api.createVehicle(form);
      setRegistered(
        `${created.vehicle_number} registered as ${created.id} in ${formatTimeNs(created.time_ns)}`,
      );
      setForm({ vehicle_number: "", driver_name: "", vehicle_type: "truck", phone: "" });
      await reload();
    } catch (cause) {
      setRegisterError(
        cause instanceof ApiError
          ? cause
          : new ApiError(0, "unknown", "The vehicle could not be registered.", []),
      );
    } finally {
      setRegistering(false);
    }
  }

  async function sendLocation(event: React.FormEvent) {
    event.preventDefault();
    if (sending) return;

    setSending(true);
    setSendError(null);
    setResult(null);

    try {
      // Read the authoritative "before" so the transition shown below is the
      // same comparison the server makes, not a stale cached snapshot.
      const previous = await api
        .getVehicleLocation(vehicleId)
        .then((r) => r.current_geofences.map((g) => g.geofence_id))
        .catch(() => [] as string[]);

      const response = await api.updateLocation({
        vehicle_id: vehicleId,
        latitude: Number(lat),
        longitude: Number(lng),
        timestamp: timestamp.trim() || nowIso(),
      });

      const now = response.current_geofences;
      const nowIds = now.map((z) => z.geofence_id);

      setResult({
        inside: now,
        entered: now.filter((z) => !previous.includes(z.geofence_id)).map((z) => z.geofence_name),
        exited: previous.filter((id) => !nowIds.includes(id)),
        timeNs: response.time_ns,
      });
      // The fleet table shows live position, so reflect the move at once.
      void loadSnapshots();
    } catch (cause) {
      setSendError(
        cause instanceof ApiError
          ? cause
          : new ApiError(0, "unknown", "The location could not be recorded.", []),
      );
    } finally {
      setSending(false);
    }
  }

  function placeOnMap(point: LatLng) {
    setLat(point[0].toFixed(5));
    setLng(point[1].toFixed(5));
    setTimestamp(nowIso());
  }

  const picked: LatLng | null =
    lat !== "" && lng !== "" && Number.isFinite(Number(lat)) && Number.isFinite(Number(lng))
      ? [Number(lat), Number(lng)]
      : null;

  return (
    <AppShell
      title="Vehicles"
      subtitle="POST /vehicles · GET /vehicles · POST /vehicles/location"
      actions={<StreamPill status={stream.status} attempt={stream.attempt} />}
    >
      {error && <Banner kind="error" title="Could not reach the API" details={[error]} />}

      <div className="row">
        <div className="col-main">
          <Card
            title="Pick a position"
            subtitle="Click the map to fill latitude and longitude"
            actions={<MapLegend />}
            bodyless
            footer={
              <span>
                {picked
                  ? `Selected ${picked[0].toFixed(5)}, ${picked[1].toFixed(5)}`
                  : "Nothing selected yet. You can also type coordinates on the right."}
              </span>
            }
          >
            <MapView
              geofences={geofences}
              height="short"
              onMapClick={placeOnMap}
              vehicles={
                picked
                  ? [
                      {
                        id: "picked",
                        label: "New position",
                        latitude: picked[0],
                        longitude: picked[1],
                      },
                    ]
                  : []
              }
            />
          </Card>

          <Card
            title="Registered vehicles"
            subtitle={`${vehicles.length} total`}
            bodyless
          >
            {loading ? (
              <TableSkeleton cols={6} />
            ) : vehicles.length === 0 ? (
              <EmptyState
                title="No vehicles yet"
                body="Register one on the right, then send it a location to start tracking."
              />
            ) : (
              <div className="table-scroll">
                <table>
                  <thead>
                    <tr>
                      <th>Vehicle</th>
                      <th>Driver</th>
                      <th>Type</th>
                      <th>Phone</th>
                      <th>Current location</th>
                      <th>Geofence status</th>
                    </tr>
                  </thead>
                  <tbody>
                    {vehicles.map((vehicle) => {
                      const snap = snapshots[vehicle.id];
                      return (
                        <tr key={vehicle.id}>
                          <td>
                            <strong>{vehicle.vehicle_number}</strong>
                            <br />
                            <span className="mono muted">{vehicle.id}</span>
                          </td>
                          <td>{vehicle.driver_name}</td>
                          <td>{vehicle.vehicle_type}</td>
                          <td>{vehicle.phone}</td>
                          <td>
                            {snap?.location ? (
                              <>
                                <span className="mono">
                                  {snap.location.latitude.toFixed(5)},{" "}
                                  {snap.location.longitude.toFixed(5)}
                                </span>
                                <br />
                                <span className="muted">
                                  {age(snap.location.timestamp)}
                                </span>
                              </>
                            ) : (
                              <span className="muted">Never reported</span>
                            )}
                          </td>
                          <td>
                            {!snap ? (
                              <span className="skeleton" style={{ width: 120 }} />
                            ) : snap.geofences.length === 0 ? (
                              <span className="muted">Outside all zones</span>
                            ) : (
                              <div style={{ display: "flex", flexWrap: "wrap", gap: 4 }}>
                                {snap.geofences.map((g) => (
                                  <span key={g.geofence_id} title={g.geofence_name}>
                                    <CategoryChip category={g.category} />
                                  </span>
                                ))}
                                <span style={{ fontSize: 11, width: "100%" }}>
                                  {snap.geofences.map((g) => g.geofence_name).join(", ")}
                                </span>
                              </div>
                            )}
                          </td>
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
              </div>
            )}
          </Card>
        </div>

        <div className="col-side">
          <Card title="Register a vehicle">
            <form onSubmit={register} style={{ display: "grid", gap: 14 }}>
              {registerError && (
                <Banner
                  kind="error"
                  title={registerError.message}
                  details={registerError.details}
                />
              )}
              {registered && <Banner kind="success" title={registered} />}

              <Field label="Vehicle number" required hint="Must be unique across the fleet">
                <input
                  value={form.vehicle_number}
                  onChange={(e) => setForm({ ...form, vehicle_number: e.target.value })}
                  placeholder="KA-01-AB-1234"
                  required
                />
              </Field>
              <Field label="Driver name" required>
                <input
                  value={form.driver_name}
                  onChange={(e) => setForm({ ...form, driver_name: e.target.value })}
                  placeholder="John Doe"
                  required
                />
              </Field>
              <Field label="Vehicle type" required>
                <select
                  value={form.vehicle_type}
                  onChange={(e) => setForm({ ...form, vehicle_type: e.target.value })}
                >
                  {VEHICLE_TYPES.map((t) => (
                    <option key={t} value={t}>
                      {t}
                    </option>
                  ))}
                </select>
              </Field>
              <Field label="Driver phone" required>
                <input
                  type="tel"
                  value={form.phone}
                  onChange={(e) => setForm({ ...form, phone: e.target.value })}
                  placeholder="+14155550142"
                  required
                />
              </Field>

              <button type="submit" className="btn btn-primary" disabled={registering}>
                {registering ? "Registering…" : "Register"}
              </button>
            </form>
          </Card>

          <Card title="Update location" subtitle="Triggers alerts">
            <form onSubmit={sendLocation} style={{ display: "grid", gap: 14 }}>
              {sendError && (
                <Banner kind="error" title={sendError.message} details={sendError.details} />
              )}

              <Field label="Vehicle" required hint="Search by number or driver">
                <SearchSelect
                  options={vehicleOptions}
                  value={vehicleId}
                  onChange={setVehicleId}
                  required
                  placeholder={
                    vehicles.length === 0 ? "No vehicles registered" : "Type to search…"
                  }
                  disabled={vehicles.length === 0}
                />
              </Field>

              <div className="grid-2">
                <Field label="Latitude" required hint="−90 … 90">
                  <input
                    value={lat}
                    onChange={(e) => setLat(e.target.value)}
                    placeholder="37.78490"
                    required
                  />
                </Field>
                <Field label="Longitude" required hint="−180 … 180">
                  <input
                    value={lng}
                    onChange={(e) => setLng(e.target.value)}
                    placeholder="-122.41940"
                    required
                  />
                </Field>
              </div>

              <Field
                label="Timestamp (ISO 8601)"
                hint="Defaults to now if left blank"
              >
                <input
                  value={timestamp}
                  onChange={(e) => setTimestamp(e.target.value)}
                  placeholder={nowIso()}
                />
              </Field>

              <button
                type="submit"
                className="btn btn-primary"
                disabled={sending || vehicles.length === 0}
              >
                {sending ? "Sending…" : "Send location update"}
              </button>

              {result && (
                <div
                  style={{
                    borderTop: "1px solid var(--border)",
                    paddingTop: 12,
                    display: "grid",
                    gap: 8,
                  }}
                >
                  <p style={{ margin: 0, fontSize: 12, fontWeight: 700, color: "var(--text-secondary)" }}>
                    Last response
                  </p>
                  {/* Entry and exit fire on a transition. Saying so when
                      nothing changed is the difference between "the system
                      is quiet" and "the system is broken". */}
                  {result.entered.length === 0 && result.exited.length === 0 ? (
                    <Banner
                      kind="info"
                      title="No zone change — so no alert was sent"
                      details={[
                        result.inside.length > 0
                          ? `The vehicle was already inside ${result.inside
                              .map((z) => z.geofence_name)
                              .join(", ")}, and entry fires only on crossing in.`
                          : "The vehicle was outside every zone before and after this fix.",
                        "To see an alert, move it outside a zone first, then back in.",
                      ]}
                    />
                  ) : (
                    <Banner
                      kind="success"
                      title={
                        [
                          result.entered.length ? `Entered ${result.entered.join(", ")}` : "",
                          result.exited.length ? `Left ${result.exited.length} zone(s)` : "",
                        ]
                          .filter(Boolean)
                          .join(" · ") + " — alerts pushed for any matching rule"
                      }
                    />
                  )}

                  <p className="mono" style={{ margin: 0 }}>
                    location_updated:{" "}
                    <strong style={{ color: "var(--success-700)" }}>true</strong>
                  </p>
                  <p className="mono" style={{ margin: 0 }}>
                    current_geofences: {result.inside.length}
                  </p>
                  {result.inside.map((membership) => (
                    <div
                      key={membership.geofence_id}
                      style={{ display: "flex", gap: 8, alignItems: "center" }}
                    >
                      <CategoryChip category={categoryById[membership.geofence_id]} />
                      <span style={{ fontSize: 12 }}>{membership.geofence_name}</span>
                    </div>
                  ))}
                  <p className="mono muted" style={{ margin: 0 }}>
                    time_ns {result.timeNs} — {formatTimeNs(result.timeNs)}
                  </p>
                </div>
              )}
            </form>
          </Card>
        </div>
      </div>
    </AppShell>
  );
}

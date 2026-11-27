import { useCallback, useEffect, useMemo, useState } from "react";
import { Link } from "react-router-dom";
import { api, formatTimeNs } from "../api/client";
import type { Category, GeofenceContext, VehicleLocation } from "../api/types";
import { AlertFeed } from "../components/AlertFeed";
import { AlertToast } from "../components/AlertToast";
import { AppShell } from "../components/AppShell";
import { MapLegend, MapView, type VehiclePin } from "../components/MapView";
import { Banner, Card, Kpi, StreamPill, TableSkeleton } from "../components/ui";
import { useAppData } from "../state/AppData";

interface Position {
  vehicleId: string;
  vehicleNumber: string;
  location: VehicleLocation | null;
  geofences: GeofenceContext[];
}

/** Restricted beats toll beats delivery beats customer when a vehicle sits
 *  inside overlapping zones, so the marker shows the most urgent one. */
const SEVERITY: Category[] = [
  "restricted_zone",
  "toll_zone",
  "delivery_zone",
  "customer_area",
];

function dominant(contexts: GeofenceContext[]): Category | undefined {
  for (const category of SEVERITY) {
    if (contexts.some((c) => c.category === category)) return category;
  }
  return undefined;
}

export function LiveOperationsPage() {
  const { geofences, vehicles, loading, error, stream } = useAppData();
  const [positions, setPositions] = useState<Position[]>([]);
  const [lastTimeNs, setLastTimeNs] = useState<string>();
  const [dismissed, setDismissed] = useState<string | null>(null);

  // One request per vehicle. That is fine at demo scale and keeps the API
  // surface exactly as specified; a fleet endpoint returning every current
  // position is the obvious next step.
  const loadPositions = useCallback(async () => {
    if (vehicles.length === 0) {
      setPositions([]);
      return;
    }

    const results = await Promise.allSettled(
      vehicles.map((v) => api.getVehicleLocation(v.id)),
    );

    const next: Position[] = [];
    let timeNs: string | undefined;

    results.forEach((result, index) => {
      const vehicle = vehicles[index];
      if (result.status !== "fulfilled") return;
      timeNs = result.value.time_ns;
      next.push({
        vehicleId: vehicle.id,
        vehicleNumber: result.value.vehicle_number,
        location: result.value.current_location,
        geofences: result.value.current_geofences,
      });
    });

    setPositions(next);
    setLastTimeNs(timeNs);
  }, [vehicles]);

  useEffect(() => {
    void loadPositions();
    const id = window.setInterval(() => void loadPositions(), 10_000);
    return () => window.clearInterval(id);
  }, [loadPositions]);

  // A crossing moves a vehicle, so refresh the map as soon as one arrives.
  const newestAlertId = stream.items[0]?.id;
  useEffect(() => {
    if (newestAlertId) void loadPositions();
  }, [newestAlertId, loadPositions]);

  const pins = useMemo<VehiclePin[]>(
    () =>
      positions
        .filter((p): p is Position & { location: VehicleLocation } => p.location !== null)
        .map((p) => ({
          id: p.vehicleId,
          label: p.vehicleNumber,
          latitude: p.location.latitude,
          longitude: p.location.longitude,
          category: dominant(p.geofences),
          detail:
            p.geofences.length > 0
              ? p.geofences.map((g) => g.geofence_name).join(", ")
              : "Not inside any zone",
        })),
    [positions],
  );

  const insideCount = positions.filter((p) => p.geofences.length > 0).length;
  const reportingCount = positions.filter((p) => p.location !== null).length;
  const restrictedToday = stream.items.filter(
    (item) => item.category === "restricted_zone" && item.eventType === "entry",
  ).length;

  const toast =
    stream.criticalAlert && stream.criticalAlert.id !== dismissed
      ? stream.criticalAlert
      : null;

  return (
    <AppShell
      title="Live operations"
      subtitle={`${geofences.length} geofences · ${vehicles.length} vehicles tracked`}
      actions={<StreamPill status={stream.status} attempt={stream.attempt} />}
    >
      {error && <Banner kind="error" title="Could not reach the API" details={[error]} />}

      <div className="kpi-row">
        <Kpi
          label="Vehicles reporting"
          value={reportingCount}
          unit={`of ${vehicles.length}`}
        />
        <Kpi label="Inside a geofence" value={insideCount} />
        <Kpi
          label="Restricted-zone entries this session"
          value={restrictedToday}
          note="Counted from alerts received since this tab opened"
        />
        <Kpi
          label="GET /vehicles/location"
          value={formatTimeNs(lastTimeNs)}
          note="time_ns from the most recent response"
        />
      </div>

      <div className="row">
        <div className="col-main">
          <Card
            title="Fleet map"
            actions={<MapLegend />}
            bodyless
            footer={
              <>
                <span>Zones and live positions. Click a marker for detail.</span>
                <span className="spacer" />
                <span>Refreshes every 10s and on every alert</span>
              </>
            }
          >
            <MapView geofences={geofences} vehicles={pins} />
          </Card>
        </div>

        <div className="col-side">
          <Card
            title="Live alerts"
            subtitle={`${stream.items.length} in feed`}
            actions={
              <button
                type="button"
                className="btn btn-secondary btn-sm"
                onClick={stream.clear}
                disabled={stream.items.length === 0}
              >
                Clear
              </button>
            }
            bodyless
            footer={
              <Link to="/violations">See all events in violation history →</Link>
            }
          >
            {loading ? (
              <TableSkeleton rows={3} cols={2} />
            ) : (
              <AlertFeed
                items={stream.items}
                emptyHint={
                  geofences.length === 0
                    ? "Create a geofence and an alert rule, then move a vehicle across the boundary."
                    : "The socket is connected. Alerts appear the moment a vehicle crosses a boundary."
                }
              />
            )}
          </Card>
        </div>
      </div>

      {toast && (
        <AlertToast alert={toast} onDismiss={() => setDismissed(toast.id)} />
      )}
    </AppShell>
  );
}

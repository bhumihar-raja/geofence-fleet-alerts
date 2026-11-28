import { useCallback, useEffect, useMemo, useState } from "react";
import { ApiError, api, formatTimeNs } from "../api/client";
import type { Violation } from "../api/types";
import { AppShell } from "../components/AppShell";
import { SearchSelect } from "../components/SearchSelect";
import {
  Banner,
  Card,
  CategoryChip,
  EmptyState,
  Field,
  StreamPill,
  TableSkeleton,
  coords,
  stamp,
} from "../components/ui";
import { useAppData } from "../state/AppData";

const PAGE_SIZES = [50, 100, 250, 500];

/** Converts a datetime-local value to the RFC 3339 instant the API wants. */
function toInstant(local: string): string | undefined {
  if (!local) return undefined;
  const date = new Date(local);
  return Number.isNaN(date.getTime()) ? undefined : date.toISOString();
}

export function ViolationsPage() {
  const { geofences, vehicles, categoryById, stream } = useAppData();

  const geofenceOptions = useMemo(
    () => geofences.map((g) => ({ value: g.id, label: g.name, hint: g.category })),
    [geofences],
  );
  const vehicleOptions = useMemo(
    () =>
      vehicles.map((v) => ({ value: v.id, label: v.vehicle_number, hint: v.driver_name })),
    [vehicles],
  );

  const [vehicleId, setVehicleId] = useState("");
  const [geofenceId, setGeofenceId] = useState("");
  const [startDate, setStartDate] = useState("");
  const [endDate, setEndDate] = useState("");
  const [limit, setLimit] = useState(50);
  const [page, setPage] = useState(0);

  const [rows, setRows] = useState<Violation[]>([]);
  const [total, setTotal] = useState(0);
  const [timeNs, setTimeNs] = useState<string>();
  const [loading, setLoading] = useState(true);
  const [problem, setProblem] = useState<ApiError | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    setProblem(null);

    try {
      const response = await api.violationHistory({
        vehicle_id: vehicleId || undefined,
        geofence_id: geofenceId || undefined,
        start_date: toInstant(startDate),
        end_date: toInstant(endDate),
        limit,
        offset: page * limit,
      });
      setRows(response.violations);
      setTotal(response.total_count);
      setTimeNs(response.time_ns);
    } catch (cause) {
      setProblem(
        cause instanceof ApiError
          ? cause
          : new ApiError(0, "unknown", "Could not load history.", []),
      );
      setRows([]);
      setTotal(0);
    } finally {
      setLoading(false);
    }
  }, [vehicleId, geofenceId, startDate, endDate, limit, page]);

  useEffect(() => {
    void load();
  }, [load]);

  const pageCount = Math.max(1, Math.ceil(total / limit));
  const from = total === 0 ? 0 : page * limit + 1;
  const to = Math.min(total, page * limit + rows.length);

  const entries = rows.filter((r) => r.event_type === "entry").length;
  const exits = rows.length - entries;

  function applyFilters(event: React.FormEvent) {
    event.preventDefault();
    setPage(0);
    void load();
  }

  function reset() {
    setVehicleId("");
    setGeofenceId("");
    setStartDate("");
    setEndDate("");
    setLimit(50);
    setPage(0);
  }

  return (
    <AppShell
      title="Violation history"
      subtitle="GET /violations/history"
      actions={<StreamPill status={stream.status} attempt={stream.attempt} />}
    >
      <Card>
        <form
          onSubmit={applyFilters}
          style={{ display: "flex", flexWrap: "wrap", gap: 12, alignItems: "flex-end" }}
        >
          <div style={{ flex: "1 1 190px", minWidth: 170 }}>
            <Field label="Vehicle">
              <SearchSelect
                options={vehicleOptions}
                value={vehicleId}
                onChange={setVehicleId}
                anyLabel="All vehicles"
              />
            </Field>
          </div>

          <div style={{ flex: "1 1 210px", minWidth: 180 }}>
            <Field label="Geofence">
              <SearchSelect
                options={geofenceOptions}
                value={geofenceId}
                onChange={setGeofenceId}
                anyLabel="All geofences"
              />
            </Field>
          </div>

          <div style={{ flex: "1 1 180px", minWidth: 160 }}>
            <Field label="Start date">
              <input
                type="datetime-local"
                value={startDate}
                onChange={(e) => setStartDate(e.target.value)}
              />
            </Field>
          </div>

          <div style={{ flex: "1 1 180px", minWidth: 160 }}>
            <Field label="End date">
              <input
                type="datetime-local"
                value={endDate}
                onChange={(e) => setEndDate(e.target.value)}
              />
            </Field>
          </div>

          <div style={{ flex: "0 1 120px", minWidth: 110 }}>
            <Field label="Limit">
              <select
                value={limit}
                onChange={(e) => {
                  setLimit(Number(e.target.value));
                  setPage(0);
                }}
              >
                {PAGE_SIZES.map((size) => (
                  <option key={size} value={size}>
                    {size}
                    {size === 500 ? " (max)" : ""}
                  </option>
                ))}
              </select>
            </Field>
          </div>

          <div style={{ display: "flex", gap: 8 }}>
            <button type="submit" className="btn btn-primary">
              Apply
            </button>
            <button type="button" className="btn btn-secondary" onClick={reset}>
              Reset
            </button>
          </div>
        </form>
      </Card>

      <Card
        title={`${total} event${total === 1 ? "" : "s"}`}
        subtitle={total === 0 ? undefined : `Showing ${from}–${to}`}
        actions={
          <span className="muted">
            {entries} entry · {exits} exit on this page
          </span>
        }
        bodyless
        footer={
          <>
            <span>
              GET /violations/history · time_ns {timeNs ?? "—"} ({formatTimeNs(timeNs)})
            </span>
            <span className="spacer" />
            <span>offset {page * limit}</span>
          </>
        }
      >
        {problem && (
          <div className="card-body">
            <Banner kind="error" title={problem.message} details={problem.details} />
          </div>
        )}

        {loading ? (
          <TableSkeleton rows={6} cols={7} />
        ) : rows.length === 0 ? (
          <EmptyState
            title="No events match these filters"
            body="Widen the date range, or clear the vehicle and geofence filters."
            action={
              <button type="button" className="btn btn-secondary btn-sm" onClick={reset}>
                Clear filters
              </button>
            }
          />
        ) : (
          <div className="table-scroll">
            <table>
              <thead>
                <tr>
                  <th>Event</th>
                  <th>Vehicle</th>
                  <th>Geofence</th>
                  <th>Type</th>
                  <th>Latitude</th>
                  <th>Longitude</th>
                  <th>Timestamp (UTC)</th>
                </tr>
              </thead>
              <tbody>
                {rows.map((row) => (
                  <tr key={row.id}>
                    <td className="mono">{row.id}</td>
                    <td>
                      <strong>{row.vehicle_number}</strong>
                    </td>
                    <td>
                      <CategoryChip category={categoryById[row.geofence_id]} />
                      <br />
                      {row.geofence_name}
                    </td>
                    <td>
                      <strong
                        style={{
                          color:
                            row.event_type === "entry"
                              ? "var(--error-800)"
                              : "var(--text-secondary)",
                        }}
                      >
                        {row.event_type}
                      </strong>
                    </td>
                    <td className="mono">{row.latitude.toFixed(5)}</td>
                    <td className="mono">{row.longitude.toFixed(5)}</td>
                    <td>
                      {stamp(row.timestamp)}
                      <br />
                      <span className="mono muted">
                        {coords(row.latitude, row.longitude)}
                      </span>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}

        <div className="pagination">
          <span className="muted">
            {limit} per page · total_count {total}
          </span>
          <span className="spacer" />
          <button
            type="button"
            className="btn btn-secondary btn-sm"
            onClick={() => setPage((p) => Math.max(0, p - 1))}
            disabled={page === 0 || loading}
          >
            Previous
          </button>
          <span className="muted">
            Page {page + 1} of {pageCount}
          </span>
          <button
            type="button"
            className="btn btn-secondary btn-sm"
            onClick={() => setPage((p) => p + 1)}
            disabled={page + 1 >= pageCount || loading}
          >
            Next
          </button>
        </div>
      </Card>
    </AppShell>
  );
}

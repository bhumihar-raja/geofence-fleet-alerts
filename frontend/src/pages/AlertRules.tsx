import { useCallback, useEffect, useMemo, useState } from "react";
import { ApiError, api, formatTimeNs } from "../api/client";
import type { AlertRule, RuleEventType } from "../api/types";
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
  stamp,
} from "../components/ui";
import { useAppData } from "../state/AppData";

const EVENT_TYPES: { value: RuleEventType; title: string; blurb: string }[] = [
  { value: "entry", title: "entry", blurb: "Push when a vehicle crosses in" },
  { value: "exit", title: "exit", blurb: "Push when a vehicle crosses out" },
  {
    value: "both",
    title: "both",
    blurb: "Push on either crossing — the default for restricted zones",
  },
];

export function AlertRulesPage() {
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

  const [rules, setRules] = useState<AlertRule[]>([]);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [lastTimeNs, setLastTimeNs] = useState<string>();

  const [geofenceId, setGeofenceId] = useState("");
  const [vehicleId, setVehicleId] = useState("");
  const [eventType, setEventType] = useState<RuleEventType>("entry");
  const [submitting, setSubmitting] = useState(false);
  const [problem, setProblem] = useState<ApiError | null>(null);
  const [created, setCreated] = useState<string | null>(null);

  const [filterGeofence, setFilterGeofence] = useState("");
  const [filterVehicle, setFilterVehicle] = useState("");

  // Managing existing rules: which row is busy, and which is awaiting a
  // delete confirmation. Deleting is destructive, so it takes two clicks
  // rather than a native dialog.
  const [busyId, setBusyId] = useState<string | null>(null);
  const [confirmingId, setConfirmingId] = useState<string | null>(null);
  const [manageError, setManageError] = useState<string | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const response = await api.listAlerts({
        geofence_id: filterGeofence || undefined,
        vehicle_id: filterVehicle || undefined,
      });
      setRules(response.alerts);
      setLastTimeNs(response.time_ns);
      setLoadError(null);
    } catch (cause) {
      setLoadError(
        cause instanceof ApiError ? cause.fullMessage : "Could not load alert rules.",
      );
    } finally {
      setLoading(false);
    }
  }, [filterGeofence, filterVehicle]);

  useEffect(() => {
    void load();
  }, [load]);

  useEffect(() => {
    if (!geofenceId && geofences.length > 0) setGeofenceId(geofences[0].id);
  }, [geofences, geofenceId]);

  async function submit(event: React.FormEvent) {
    event.preventDefault();
    if (submitting || !geofenceId) return;

    setSubmitting(true);
    setProblem(null);
    setCreated(null);

    try {
      const response = await api.configureAlert({
        geofence_id: geofenceId,
        vehicle_id: vehicleId || undefined,
        event_type: eventType,
      });
      setCreated(`Rule ${response.alert_id} created in ${formatTimeNs(response.time_ns)}`);
      await load();
    } catch (cause) {
      setProblem(
        cause instanceof ApiError
          ? cause
          : new ApiError(0, "unknown", "The rule could not be created.", []),
      );
    } finally {
      setSubmitting(false);
    }
  }

  async function toggleStatus(rule: AlertRule) {
    setBusyId(rule.alert_id);
    setManageError(null);
    try {
      await api.setAlertStatus(
        rule.alert_id,
        rule.status === "active" ? "paused" : "active",
      );
      await load();
    } catch (cause) {
      setManageError(
        cause instanceof ApiError ? cause.fullMessage : "Could not update the rule.",
      );
    } finally {
      setBusyId(null);
    }
  }

  async function remove(rule: AlertRule) {
    setBusyId(rule.alert_id);
    setManageError(null);
    try {
      await api.deleteAlert(rule.alert_id);
      setConfirmingId(null);
      await load();
    } catch (cause) {
      setManageError(
        cause instanceof ApiError ? cause.fullMessage : "Could not delete the rule.",
      );
    } finally {
      setBusyId(null);
    }
  }

  // Which zones nobody is listening to. A geofence with no rule still records
  // history; it just never pushes.
  const uncovered = useMemo(
    () => geofences.filter((g) => !rules.some((r) => r.geofence_id === g.id)),
    [geofences, rules],
  );

  const restrictedUncovered = uncovered.filter(
    (g) => g.category === "restricted_zone",
  );

  const selectedGeofence = geofences.find((g) => g.id === geofenceId);
  const selectedVehicle = vehicles.find((v) => v.id === vehicleId);

  return (
    <AppShell
      title="Alert rules"
      subtitle="POST /alerts/configure · GET /alerts"
      actions={<StreamPill status={stream.status} attempt={stream.attempt} />}
    >
      <div className="row">
        <div className="col-main">
          <Card
            title="Configured rules"
            subtitle={`${rules.length} rules`}
            actions={
              <>
                <div style={{ width: 200 }}>
                  <SearchSelect
                    ariaLabel="Filter by geofence"
                    options={geofenceOptions}
                    value={filterGeofence}
                    onChange={setFilterGeofence}
                    anyLabel="All geofences"
                  />
                </div>
                <div style={{ width: 200 }}>
                  <SearchSelect
                    ariaLabel="Filter by vehicle"
                    options={vehicleOptions}
                    value={filterVehicle}
                    onChange={setFilterVehicle}
                    anyLabel="All vehicles"
                  />
                </div>
              </>
            }
            bodyless
            footer={<span>GET /alerts · {formatTimeNs(lastTimeNs)}</span>}
          >
            {(loadError || manageError) && (
              <div className="card-body">
                <Banner kind="error" title={loadError ?? manageError ?? ""} />
              </div>
            )}
            {loading ? (
              <TableSkeleton cols={6} />
            ) : rules.length === 0 ? (
              <EmptyState
                title="No alert rules"
                body="Without a rule, crossings are still recorded in history but nothing is pushed to connected clients."
              />
            ) : (
              <div className="table-scroll">
                <table>
                  <thead>
                    <tr>
                      <th>Alert</th>
                      <th>Geofence</th>
                      <th>Vehicle</th>
                      <th>Event</th>
                      <th>Status</th>
                      <th>Created</th>
                      <th>Manage</th>
                    </tr>
                  </thead>
                  <tbody>
                    {rules.map((rule) => (
                      <tr key={rule.alert_id}>
                        <td className="mono">{rule.alert_id}</td>
                        <td>
                          <CategoryChip category={categoryById[rule.geofence_id]} />
                          <br />
                          {rule.geofence_name}
                        </td>
                        <td>
                          {rule.vehicle_number ?? (
                            <em className="muted">All vehicles</em>
                          )}
                        </td>
                        <td>
                          <strong>{rule.event_type}</strong>
                        </td>
                        <td>
                          <span
                            className={`chip ${rule.status === "active" ? "chip-customer_area" : "chip-neutral"}`}
                          >
                            {rule.status}
                          </span>
                        </td>
                        <td>{stamp(rule.created_at)}</td>
                        <td>
                          {confirmingId === rule.alert_id ? (
                            <div style={{ display: "flex", gap: 6, alignItems: "center" }}>
                              <span style={{ fontSize: 12 }}>Delete?</span>
                              <button
                                type="button"
                                className="btn btn-danger btn-sm"
                                disabled={busyId === rule.alert_id}
                                onClick={() => void remove(rule)}
                              >
                                Yes
                              </button>
                              <button
                                type="button"
                                className="btn btn-secondary btn-sm"
                                onClick={() => setConfirmingId(null)}
                              >
                                No
                              </button>
                            </div>
                          ) : (
                            <div style={{ display: "flex", gap: 6 }}>
                              <button
                                type="button"
                                className="btn btn-secondary btn-sm"
                                disabled={busyId === rule.alert_id}
                                onClick={() => void toggleStatus(rule)}
                              >
                                {rule.status === "active" ? "Pause" : "Resume"}
                              </button>
                              <button
                                type="button"
                                className="btn btn-secondary btn-sm"
                                disabled={busyId === rule.alert_id}
                                onClick={() => setConfirmingId(rule.alert_id)}
                              >
                                Delete
                              </button>
                            </div>
                          )}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </Card>

          <Card title="Coverage">
            <p className="muted" style={{ margin: "0 0 12px", fontSize: 12 }}>
              A geofence with no rule still records entry and exit events in
              history — it just never pushes anything to a connected client.
            </p>
            {restrictedUncovered.length > 0 ? (
              <Banner
                kind="error"
                title={`${restrictedUncovered.length} restricted zone${restrictedUncovered.length === 1 ? "" : "s"} with no rule`}
                details={restrictedUncovered.map((g) => g.name)}
              />
            ) : (
              <Banner
                kind="success"
                title="Every restricted zone is covered by a rule"
              />
            )}
            {uncovered.length > 0 && (
              <div style={{ marginTop: 12 }}>
                <Banner
                  kind="info"
                  title={`${uncovered.length} zone${uncovered.length === 1 ? "" : "s"} with no rule`}
                  details={uncovered.map((g) => `${g.name} (${g.category})`)}
                />
              </div>
            )}
          </Card>
        </div>

        <div className="col-side">
          <Card title="New alert rule">
            <form onSubmit={submit} style={{ display: "grid", gap: 14 }}>
              {problem && (
                <Banner kind="error" title={problem.message} details={problem.details} />
              )}
              {created && <Banner kind="success" title={created} />}

              <Field label="Geofence" required>
                <SearchSelect
                  options={geofenceOptions}
                  value={geofenceId}
                  onChange={setGeofenceId}
                  required
                  placeholder={
                    geofences.length === 0 ? "No geofences yet" : "Type to search…"
                  }
                  disabled={geofences.length === 0}
                />
              </Field>

              <Field
                label="Vehicle"
                hint="Leave blank and the rule applies to every vehicle, including ones registered later."
              >
                <SearchSelect
                  options={vehicleOptions}
                  value={vehicleId}
                  onChange={setVehicleId}
                  anyLabel="All vehicles"
                />
              </Field>

              <fieldset style={{ margin: 0, padding: 0, border: 0 }}>
                <legend style={{ padding: 0, fontSize: 13, fontWeight: 700 }}>
                  Event type
                </legend>
                <div style={{ display: "grid", gap: 8, marginTop: 8 }}>
                  {EVENT_TYPES.map((option) => (
                    <label
                      key={option.value}
                      style={{
                        display: "flex",
                        gap: 10,
                        alignItems: "flex-start",
                        padding: "10px 12px",
                        border: `1px solid ${eventType === option.value ? "var(--brand-500)" : "var(--border-strong)"}`,
                        background:
                          eventType === option.value ? "var(--brand-25)" : "transparent",
                        borderRadius: "var(--radius-sm)",
                        cursor: "pointer",
                      }}
                    >
                      <input
                        type="radio"
                        name="event_type"
                        value={option.value}
                        checked={eventType === option.value}
                        onChange={() => setEventType(option.value)}
                        style={{ width: 16, height: 16, minHeight: 0, marginTop: 3 }}
                      />
                      <span>
                        <strong style={{ display: "block", fontSize: 13 }}>
                          {option.title}
                        </strong>
                        <span style={{ fontSize: 12, color: "var(--text-secondary)" }}>
                          {option.blurb}
                        </span>
                      </span>
                    </label>
                  ))}
                </div>
              </fieldset>

              <div className="banner banner-info">
                <div>
                  <strong>This rule reads as</strong>
                  <p style={{ margin: "4px 0 0" }}>
                    Alert{" "}
                    <strong>
                      {selectedVehicle ? selectedVehicle.vehicle_number : "every vehicle"}
                    </strong>{" "}
                    when it{" "}
                    <strong>
                      {eventType === "entry"
                        ? "enters"
                        : eventType === "exit"
                          ? "leaves"
                          : "enters or leaves"}
                    </strong>{" "}
                    <strong>{selectedGeofence?.name ?? "—"}</strong>, pushed over{" "}
                    <code>/ws/alerts</code> to all connected clients.
                  </p>
                </div>
              </div>

              <button
                type="submit"
                className="btn btn-primary"
                disabled={submitting || geofences.length === 0}
              >
                {submitting ? "Creating…" : "Create rule"}
              </button>
            </form>
          </Card>
        </div>
      </div>
    </AppShell>
  );
}

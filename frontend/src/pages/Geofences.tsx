import { useMemo, useState } from "react";
import { ApiError, api, formatTimeNs } from "../api/client";
import type { Category, LatLng } from "../api/types";
import { AppShell } from "../components/AppShell";
import { MapLegend, MapView } from "../components/MapView";
import {
  Banner,
  CATEGORIES,
  Card,
  CategoryChip,
  EmptyState,
  Field,
  StreamPill,
  TableSkeleton,
  stamp,
} from "../components/ui";
import { useAppData } from "../state/AppData";

/** The four validation rules the API enforces, mirrored so the operator sees
 *  the shape pass or fail before submitting rather than after. */
function checkRing(points: LatLng[]) {
  const closedCount = points.length + 1; // the closing repeat is added on submit
  return [
    {
      label: "First and last coordinate identical",
      ok: points.length >= 3,
      note: "added automatically on submit",
    },
    {
      label: `${closedCount} points (${points.length} unique + 1 closing)`,
      ok: closedCount >= 4,
      note: "minimum is 4",
    },
    {
      label: "Latitude within −90 … 90",
      ok: points.every(([lat]) => lat >= -90 && lat <= 90),
    },
    {
      label: "Longitude within −180 … 180",
      ok: points.every(([, lng]) => lng >= -180 && lng <= 180),
    },
  ];
}

export function GeofencesPage() {
  const { geofences, loading, error, reload, stream } = useAppData();

  const [draft, setDraft] = useState<LatLng[]>([]);
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [category, setCategory] = useState<Category>("delivery_zone");
  const [filter, setFilter] = useState<Category | "">("");
  const [submitting, setSubmitting] = useState(false);
  const [problem, setProblem] = useState<ApiError | null>(null);
  const [created, setCreated] = useState<string | null>(null);

  const rules = useMemo(() => checkRing(draft), [draft]);
  const ready = name.trim() !== "" && draft.length >= 3 && rules.every((r) => r.ok);

  const visible = useMemo(
    () => (filter ? geofences.filter((g) => g.category === filter) : geofences),
    [geofences, filter],
  );

  async function submit(event: React.FormEvent) {
    event.preventDefault();
    if (!ready || submitting) return;

    setSubmitting(true);
    setProblem(null);
    setCreated(null);

    // Close the ring: the API requires the last point to repeat the first.
    const coordinates: LatLng[] = [...draft, draft[0]];

    try {
      const result = await api.createGeofence({
        name: name.trim(),
        description: description.trim(),
        coordinates,
        category,
      });
      setCreated(`${result.name} created as ${result.id} in ${formatTimeNs(result.time_ns)}`);
      setDraft([]);
      setName("");
      setDescription("");
      await reload();
    } catch (cause) {
      setProblem(
        cause instanceof ApiError
          ? cause
          : new ApiError(0, "unknown", "The geofence could not be created.", []),
      );
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <AppShell
      title="Geofences"
      subtitle="POST /geofences · GET /geofences"
      actions={<StreamPill status={stream.status} attempt={stream.attempt} />}
    >
      {error && <Banner kind="error" title="Could not reach the API" details={[error]} />}

      <div className="row">
        <div className="col-main">
          <Card
            title="Draw a zone"
            subtitle="Click the map to place each corner"
            actions={
              <>
                <MapLegend />
                <button
                  type="button"
                  className="btn btn-secondary btn-sm"
                  onClick={() => setDraft((d) => d.slice(0, -1))}
                  disabled={draft.length === 0}
                >
                  Undo point
                </button>
                <button
                  type="button"
                  className="btn btn-secondary btn-sm"
                  onClick={() => setDraft([])}
                  disabled={draft.length === 0}
                >
                  Clear
                </button>
              </>
            }
            bodyless
            footer={
              <span>
                {draft.length === 0
                  ? "No points placed yet."
                  : `${draft.length} point${draft.length === 1 ? "" : "s"} placed. The ring is closed for you on submit.`}
              </span>
            }
          >
            <MapView
              geofences={visible}
              draft={draft}
              onMapClick={(point) => setDraft((current) => [...current, point])}
            />
          </Card>

          <Card
            title="All geofences"
            subtitle={`${visible.length} of ${geofences.length}`}
            actions={
              <>
                <span className="muted">Filter</span>
                <button
                  type="button"
                  className={`chip ${filter === "" ? "chip-delivery_zone" : "chip-neutral"}`}
                  onClick={() => setFilter("")}
                  style={{ border: 0, cursor: "pointer" }}
                >
                  all
                </button>
                {CATEGORIES.map((c) => (
                  <button
                    key={c}
                    type="button"
                    className={`chip ${filter === c ? `chip-${c}` : "chip-neutral"}`}
                    onClick={() => setFilter(c)}
                    style={{ border: 0, cursor: "pointer" }}
                  >
                    {c}
                  </button>
                ))}
              </>
            }
            bodyless
          >
            {loading ? (
              <TableSkeleton />
            ) : visible.length === 0 ? (
              <EmptyState
                title="No geofences yet"
                body="Draw one on the map, then give it a name and a category."
              />
            ) : (
              <div className="table-scroll">
                <table>
                  <thead>
                    <tr>
                      <th>Name</th>
                      <th>ID</th>
                      <th>Category</th>
                      <th>Points</th>
                      <th>Created</th>
                    </tr>
                  </thead>
                  <tbody>
                    {visible.map((fence) => (
                      <tr key={fence.id}>
                        <td>
                          <strong>{fence.name}</strong>
                          {fence.description && (
                            <>
                              <br />
                              <span className="muted">{fence.description}</span>
                            </>
                          )}
                        </td>
                        <td className="mono">{fence.id}</td>
                        <td>
                          <CategoryChip category={fence.category} />
                        </td>
                        <td>{fence.coordinates.length}</td>
                        <td>{stamp(fence.created_at)}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </Card>
        </div>

        <div className="col-side">
          <Card title="New geofence">
            <form onSubmit={submit} style={{ display: "grid", gap: 14 }}>
              {problem && (
                <Banner kind="error" title={problem.message} details={problem.details} />
              )}
              {created && <Banner kind="success" title={created} />}

              <Field label="Name" required>
                <input
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  placeholder="Downtown Delivery Zone"
                  required
                />
              </Field>

              <Field label="Description">
                <textarea
                  value={description}
                  onChange={(e) => setDescription(e.target.value)}
                  placeholder="What this zone is for"
                />
              </Field>

              <Field label="Category" required>
                <select
                  value={category}
                  onChange={(e) => setCategory(e.target.value as Category)}
                >
                  {CATEGORIES.map((c) => (
                    <option key={c} value={c}>
                      {c}
                    </option>
                  ))}
                </select>
              </Field>

              <div>
                <p style={{ margin: "0 0 8px", fontSize: 13, fontWeight: 700 }}>
                  Coordinates <span className="muted">[latitude, longitude]</span>
                </p>
                {draft.length === 0 ? (
                  <p className="muted" style={{ margin: 0, fontSize: 12 }}>
                    Click the map to place the first corner.
                  </p>
                ) : (
                  <div style={{ display: "grid", gap: 6 }}>
                    {draft.map((point, index) => (
                      <div className="coord-row" key={`${index}-${point[0]}-${point[1]}`}>
                        <span className="muted">{index + 1}</span>
                        <span className="mono">{point[0].toFixed(5)}</span>
                        <span className="mono">{point[1].toFixed(5)}</span>
                        <button
                          type="button"
                          aria-label={`Remove point ${index + 1}`}
                          className="btn btn-secondary btn-sm"
                          onClick={() =>
                            setDraft((d) => d.filter((_, i) => i !== index))
                          }
                        >
                          ×
                        </button>
                      </div>
                    ))}
                    <div className="coord-row" style={{ color: "var(--text-secondary)" }}>
                      <span>{draft.length + 1}</span>
                      <span className="mono">{draft[0][0].toFixed(5)}</span>
                      <span className="mono">{draft[0][1].toFixed(5)}</span>
                      <span style={{ fontSize: 10, fontWeight: 700, color: "var(--success-700)" }}>
                        auto
                      </span>
                    </div>
                  </div>
                )}
              </div>

              <div
                className={`banner banner-${rules.every((r) => r.ok) ? "success" : "info"}`}
              >
                <div>
                  <strong>
                    {rules.filter((r) => r.ok).length} of {rules.length} validation rules pass
                  </strong>
                  <ul>
                    {rules.map((rule) => (
                      <li key={rule.label}>
                        {rule.ok ? "✓" : "•"} {rule.label}
                        {rule.note ? ` — ${rule.note}` : ""}
                      </li>
                    ))}
                  </ul>
                </div>
              </div>

              <div style={{ display: "flex", gap: 8 }}>
                <button type="submit" className="btn btn-primary" disabled={!ready || submitting}>
                  {submitting ? "Creating…" : "Create geofence"}
                </button>
                <button
                  type="button"
                  className="btn btn-secondary"
                  onClick={() => {
                    setDraft([]);
                    setName("");
                    setDescription("");
                    setProblem(null);
                    setCreated(null);
                  }}
                >
                  Reset
                </button>
              </div>
            </form>
          </Card>
        </div>
      </div>
    </AppShell>
  );
}

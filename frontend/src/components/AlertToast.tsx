import type { FeedItem } from "../hooks/useAlertStream";
import { clock, coords } from "./ui";

/**
 * Restricted-zone entries are the only alert that persists until dismissed.
 * Everything else lives in the feed, so a busy shift cannot bury the one
 * event that needs a human.
 */
export function AlertToast({
  alert,
  onDismiss,
}: {
  alert: FeedItem;
  onDismiss: () => void;
}) {
  return (
    <div className="toast" role="alert">
      <div style={{ display: "flex", gap: 12 }}>
        <div style={{ minWidth: 0, flex: "1 1 auto" }}>
          <p style={{ margin: 0, fontWeight: 700, color: "var(--error-800)" }}>
            Restricted zone entered
          </p>
          <p style={{ margin: "4px 0 0", fontSize: 13, lineHeight: "20px" }}>
            {alert.vehicleNumber}
            {alert.driverName ? ` (${alert.driverName})` : ""} entered{" "}
            <strong>{alert.geofenceName}</strong> at {clock(alert.timestamp)}.
          </p>
          <p style={{ margin: "6px 0 0", fontSize: 11, color: "var(--text-secondary)" }}>
            {alert.id} · {coords(alert.latitude, alert.longitude)}
          </p>
          <div style={{ display: "flex", gap: 8, marginTop: 12 }}>
            <button type="button" className="btn btn-danger btn-sm" onClick={onDismiss}>
              Acknowledge
            </button>
          </div>
        </div>

        <button
          type="button"
          aria-label="Dismiss alert"
          onClick={onDismiss}
          style={{
            flex: "0 0 auto",
            width: 28,
            height: 28,
            border: 0,
            borderRadius: 6,
            background: "transparent",
            color: "var(--text-secondary)",
            cursor: "pointer",
            fontSize: 18,
            lineHeight: 1,
          }}
        >
          ×
        </button>
      </div>
    </div>
  );
}

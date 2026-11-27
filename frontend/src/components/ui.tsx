import type { ReactNode } from "react";
import type { Category } from "../api/types";
import type { StreamStatus } from "../hooks/useAlertStream";

/** Colours per geofence category, matching the design. Category is always
 *  spelled out in text too, so colour is never the only signal. */
export const CATEGORY_COLOR: Record<Category, string> = {
  delivery_zone: "#0E65E5",
  restricted_zone: "#B42318",
  toll_zone: "#B54708",
  customer_area: "#067647",
};

export const CATEGORIES: Category[] = [
  "delivery_zone",
  "restricted_zone",
  "toll_zone",
  "customer_area",
];

export function CategoryChip({ category }: { category?: Category }) {
  if (!category) return <span className="chip chip-neutral">unknown</span>;
  return <span className={`chip chip-${category}`}>{category}</span>;
}

export function Card({
  title,
  subtitle,
  actions,
  footer,
  children,
  bodyless,
}: {
  title?: string;
  subtitle?: ReactNode;
  actions?: ReactNode;
  footer?: ReactNode;
  children: ReactNode;
  /** Set when the child supplies its own padding, e.g. a table or a map. */
  bodyless?: boolean;
}) {
  return (
    <section className="card">
      {(title || actions) && (
        <div className="card-header">
          {title && <h2>{title}</h2>}
          {subtitle && <span className="muted">{subtitle}</span>}
          {actions && (
            <>
              <span className="spacer" />
              {actions}
            </>
          )}
        </div>
      )}
      {bodyless ? children : <div className="card-body">{children}</div>}
      {footer && <div className="card-footer">{footer}</div>}
    </section>
  );
}

export function Field({
  label,
  required,
  hint,
  error,
  children,
}: {
  label: string;
  required?: boolean;
  hint?: string;
  error?: string;
  children: ReactNode;
}) {
  return (
    <div className={`field${error ? " has-error" : ""}`}>
      <label>
        {label}
        {required && <span className="req"> *</span>}
      </label>
      {children}
      {error ? (
        <span className="hint" style={{ color: "var(--error-700)" }}>
          {error}
        </span>
      ) : (
        hint && <span className="hint">{hint}</span>
      )}
    </div>
  );
}

export function Banner({
  kind,
  title,
  details,
}: {
  kind: "error" | "success" | "info";
  title: string;
  details?: string[];
}) {
  return (
    <div className={`banner banner-${kind}`} role={kind === "error" ? "alert" : "status"}>
      <div>
        <strong>{title}</strong>
        {details && details.length > 0 && (
          <ul>
            {details.map((d) => (
              <li key={d}>{d}</li>
            ))}
          </ul>
        )}
      </div>
    </div>
  );
}

export function EmptyState({
  title,
  body,
  action,
}: {
  title: string;
  body: string;
  action?: ReactNode;
}) {
  return (
    <div className="empty">
      <strong>{title}</strong>
      <span>{body}</span>
      {action}
    </div>
  );
}

export function TableSkeleton({ rows = 4, cols = 5 }: { rows?: number; cols?: number }) {
  return (
    <div className="card-body" style={{ display: "grid", gap: 10 }}>
      {Array.from({ length: rows }, (_, r) => (
        <div key={r} style={{ display: "flex", gap: 10 }}>
          {Array.from({ length: cols }, (_, c) => (
            <div key={c} className="skeleton" style={{ flex: c === 0 ? 2 : 1 }} />
          ))}
        </div>
      ))}
    </div>
  );
}

/** The transport health indicator. It is never silent: each state is named. */
export function StreamPill({
  status,
  attempt,
}: {
  status: StreamStatus;
  attempt: number;
}) {
  switch (status) {
    case "live":
      return (
        <span className="pill pill-live">
          <span className="dot" aria-hidden="true" />
          WebSocket live
        </span>
      );
    case "connecting":
      return (
        <span className="pill pill-idle">
          <span className="dot" aria-hidden="true" />
          Connecting…
        </span>
      );
    case "reconnecting":
      return (
        <span className="pill pill-warn">
          <span className="dot" aria-hidden="true" />
          Reconnecting · attempt {attempt} of 8
        </span>
      );
    case "polling":
      return (
        <span className="pill pill-idle">
          <span className="dot" aria-hidden="true" />
          Polling every 5s
        </span>
      );
  }
}

export function Kpi({
  label,
  value,
  unit,
  note,
}: {
  label: string;
  value: string | number;
  unit?: string;
  note?: string;
}) {
  return (
    <div className="kpi">
      <p className="label">{label}</p>
      <p className="value">
        {value}
        {unit && <span className="unit">{unit}</span>}
      </p>
      {note && <p className="note">{note}</p>}
    </div>
  );
}

/** Formats an ISO instant as a short UTC clock time. */
export function clock(iso: string): string {
  const d = new Date(iso);
  return Number.isNaN(d.getTime())
    ? iso
    : d.toISOString().slice(11, 19) + " UTC";
}

/** Formats an ISO instant as a short UTC date and time. */
export function stamp(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return `${d.toISOString().slice(0, 10)} ${d.toISOString().slice(11, 19)}`;
}

export function coords(lat: number, lng: number): string {
  return `${lat.toFixed(5)}, ${lng.toFixed(5)}`;
}

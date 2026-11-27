import type { ReactNode } from "react";
import { NavLink } from "react-router-dom";

/** Inline stroke icons: no icon dependency, and they inherit currentColor. */
function Icon({ path, label }: { path: string; label: string }) {
  return (
    <svg
      role="img"
      aria-label={label}
      viewBox="0 0 24 24"
      width="20"
      height="20"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.8"
      strokeLinecap="round"
      strokeLinejoin="round"
    >
      <path d={path} />
    </svg>
  );
}

const NAV = [
  {
    to: "/",
    label: "Live operations",
    path: "M3 13h8V3H3v10Zm10 8h8V11h-8v10ZM3 21h8v-6H3v6Zm10-12h8V3h-8v6Z",
  },
  {
    to: "/geofences",
    label: "Geofences",
    path: "m12 3 8 4.5v9L12 21l-8-4.5v-9L12 3Z",
  },
  {
    to: "/vehicles",
    label: "Vehicles",
    path: "M3 7h11v9H3V7Zm11 3h4l3 3v3h-7v-6ZM7 19a1.5 1.5 0 1 0 0-3 1.5 1.5 0 0 0 0 3Zm10 0a1.5 1.5 0 1 0 0-3 1.5 1.5 0 0 0 0 3Z",
  },
  {
    to: "/alerts",
    label: "Alert rules",
    path: "M18 8a6 6 0 1 0-12 0c0 7-2 8-2 8h16s-2-1-2-8M13.7 21a2 2 0 0 1-3.4 0",
  },
  {
    to: "/violations",
    label: "Violation history",
    path: "M3 12a9 9 0 1 0 3-6.7L3 8m0-5v5h5M12 7v5l3 2",
  },
];

export function AppShell({
  title,
  subtitle,
  actions,
  children,
}: {
  title: string;
  subtitle: string;
  actions?: ReactNode;
  children: ReactNode;
}) {
  return (
    <div className="shell">
      <nav className="rail" aria-label="Primary">
        <div className="rail-logo" aria-hidden="true">
          <svg viewBox="0 0 24 24" width="22" height="22" fill="currentColor">
            <path d="m12 2 9 5v10l-9 5-9-5V7l9-5Zm0 2.3L5 8.2v7.6l7 3.9 7-3.9V8.2l-7-3.9Z" />
          </svg>
        </div>

        {NAV.map((item) => (
          <NavLink
            key={item.to}
            to={item.to}
            end={item.to === "/"}
            title={item.label}
            className={({ isActive }) =>
              `rail-btn${isActive ? " is-active" : ""}`
            }
          >
            <Icon path={item.path} label={item.label} />
          </NavLink>
        ))}
      </nav>

      <div className="main-column">
        <header className="topbar">
          <div>
            <h1>{title}</h1>
            <p className="subtitle">{subtitle}</p>
          </div>
          <span className="spacer" />
          {actions}
        </header>

        <main className="page">{children}</main>
      </div>
    </div>
  );
}

import type {
  ConfigureAlertResponse,
  CreateGeofenceResponse,
  CreateVehicleResponse,
  LatLng,
  ListAlertsResponse,
  ListGeofencesResponse,
  ListVehiclesResponse,
  RuleEventType,
  UpdateLocationResponse,
  VehicleLocationResponse,
  ViolationHistoryResponse,
} from "./types";

export const API_BASE_URL: string =
  import.meta.env.VITE_API_BASE_URL ?? "http://localhost:8080";

// Declared before WS_URL, which reads it while this module initialises.
const API_KEY: string | undefined = import.meta.env.VITE_API_KEY;

/**
 * Derives the alert socket URL from the API's, so a deployment only has to
 * configure one variable.
 *
 * The scheme matters: a browser refuses an insecure ws:// socket opened from
 * an https:// page, so anything served over TLS must use wss://. Deriving it
 * removes the chance of the two settings disagreeing.
 */
function deriveWsUrl(apiBase: string): string {
  try {
    const url = new URL(apiBase, window.location.origin);
    url.protocol = url.protocol === "https:" ? "wss:" : "ws:";
    url.pathname = "/ws/alerts";
    url.search = "";
    url.hash = "";
    return url.toString();
  } catch {
    return "ws://localhost:8080/ws/alerts";
  }
}

/**
 * The alert socket URL, carrying the API key when one is configured.
 *
 * A browser cannot set headers on a WebSocket handshake, so the key has to
 * travel in the query string for this one route — the server accepts it
 * nowhere else. Without this the documented auth setup would 401 the socket
 * and the dashboard would silently fall back to polling forever.
 */
export const WS_URL: string = (() => {
  const base = import.meta.env.VITE_WS_URL ?? deriveWsUrl(API_BASE_URL);
  if (!API_KEY) return base;
  try {
    const url = new URL(base);
    url.searchParams.set("api_key", API_KEY);
    return url.toString();
  } catch {
    return base;
  }
})();

/**
 * An error carrying the API's structured detail, so a form can show the
 * specific rule that failed rather than "something went wrong".
 */
export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly details: string[];

  constructor(status: number, code: string, message: string, details: string[]) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
    this.details = details;
  }

  /** The message plus every failed rule, ready to render. */
  get fullMessage(): string {
    return this.details.length > 0
      ? `${this.message} ${this.details.join(". ")}`
      : this.message;
  }
}

interface ErrorEnvelope {
  error?: { code?: string; message?: string; details?: string[] };
}

async function request<T>(
  path: string,
  init: RequestInit = {},
): Promise<T> {
  const headers = new Headers(init.headers);
  if (init.body !== undefined) {
    headers.set("Content-Type", "application/json");
  }
  if (API_KEY) {
    headers.set("X-API-Key", API_KEY);
  }

  let response: Response;
  try {
    response = await fetch(`${API_BASE_URL}${path}`, { ...init, headers });
  } catch (cause) {
    // fetch only rejects on a transport failure, which from the browser's
    // point of view is indistinguishable from the API being down.
    throw new ApiError(0, "network_error", "The API is unreachable.", [
      cause instanceof Error ? cause.message : String(cause),
    ]);
  }

  const text = await response.text();
  const body: unknown = text ? JSON.parse(text) : {};

  if (!response.ok) {
    const envelope = body as ErrorEnvelope;
    throw new ApiError(
      response.status,
      envelope.error?.code ?? "unknown_error",
      envelope.error?.message ?? `Request failed with status ${response.status}.`,
      envelope.error?.details ?? [],
    );
  }

  return body as T;
}

function query(params: Record<string, string | number | undefined>): string {
  const search = new URLSearchParams();
  for (const [key, value] of Object.entries(params)) {
    if (value !== undefined && value !== "") {
      search.set(key, String(value));
    }
  }
  const qs = search.toString();
  return qs ? `?${qs}` : "";
}

export const api = {
  // --- geofences ------------------------------------------------------------
  listGeofences: (category?: string) =>
    request<ListGeofencesResponse>(`/geofences${query({ category })}`),

  createGeofence: (input: {
    name: string;
    description: string;
    coordinates: LatLng[];
    category: string;
  }) =>
    request<CreateGeofenceResponse>("/geofences", {
      method: "POST",
      body: JSON.stringify(input),
    }),

  // --- vehicles -------------------------------------------------------------
  listVehicles: () => request<ListVehiclesResponse>("/vehicles"),

  createVehicle: (input: {
    vehicle_number: string;
    driver_name: string;
    vehicle_type: string;
    phone: string;
  }) =>
    request<CreateVehicleResponse>("/vehicles", {
      method: "POST",
      body: JSON.stringify(input),
    }),

  updateLocation: (input: {
    vehicle_id: string;
    latitude: number;
    longitude: number;
    timestamp: string;
  }) =>
    request<UpdateLocationResponse>("/vehicles/location", {
      method: "POST",
      body: JSON.stringify(input),
    }),

  getVehicleLocation: (vehicleId: string) =>
    request<VehicleLocationResponse>(
      `/vehicles/location/${encodeURIComponent(vehicleId)}`,
    ),

  // --- alerts ---------------------------------------------------------------
  listAlerts: (filters: { geofence_id?: string; vehicle_id?: string } = {}) =>
    request<ListAlertsResponse>(`/alerts${query(filters)}`),

  configureAlert: (input: {
    geofence_id: string;
    vehicle_id?: string;
    event_type: RuleEventType;
  }) =>
    request<ConfigureAlertResponse>("/alerts/configure", {
      method: "POST",
      body: JSON.stringify(input),
    }),

  /** Pause or resume a rule. Paused rules stop matching but stay configured. */
  setAlertStatus: (alertId: string, status: "active" | "paused") =>
    request<ConfigureAlertResponse>(`/alerts/${encodeURIComponent(alertId)}`, {
      method: "PATCH",
      body: JSON.stringify({ status }),
    }),

  /** Delete a rule. Alerts it already delivered stay in history. */
  deleteAlert: (alertId: string) =>
    request<{ alert_id: string; status: string; time_ns: string }>(
      `/alerts/${encodeURIComponent(alertId)}`,
      { method: "DELETE" },
    ),

  // --- history --------------------------------------------------------------
  violationHistory: (filters: {
    vehicle_id?: string;
    geofence_id?: string;
    start_date?: string;
    end_date?: string;
    limit?: number;
    offset?: number;
  }) =>
    request<ViolationHistoryResponse>(`/violations/history${query(filters)}`),
};

/** Renders a time_ns string as milliseconds, e.g. "2.35 ms". */
export function formatTimeNs(timeNs: string | undefined): string {
  if (!timeNs) return "—";
  const ns = Number(timeNs);
  if (!Number.isFinite(ns)) return "—";
  return `${(ns / 1e6).toFixed(2)} ms`;
}

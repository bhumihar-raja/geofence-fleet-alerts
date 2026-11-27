/** Shapes returned by the Go API. Every response carries time_ns. */

export type Category =
  | "delivery_zone"
  | "restricted_zone"
  | "toll_zone"
  | "customer_area";

export type EventType = "entry" | "exit";
export type RuleEventType = EventType | "both";

/** A [latitude, longitude] pair, the order the API speaks. */
export type LatLng = [number, number];

export interface Timed {
  time_ns: string;
}

export interface Geofence {
  id: string;
  name: string;
  description: string;
  coordinates: LatLng[];
  category: Category;
  created_at: string;
}

export interface Vehicle {
  id: string;
  vehicle_number: string;
  driver_name: string;
  vehicle_type: string;
  phone: string;
  status: string;
  created_at: string;
}

export interface GeofenceMembership {
  geofence_id: string;
  geofence_name: string;
  status: string;
}

export interface GeofenceContext {
  geofence_id: string;
  geofence_name: string;
  category: Category;
}

export interface VehicleLocation {
  latitude: number;
  longitude: number;
  timestamp: string;
}

export interface AlertRule {
  alert_id: string;
  geofence_id: string;
  geofence_name: string;
  vehicle_id: string | null;
  vehicle_number: string | null;
  event_type: RuleEventType;
  status: string;
  created_at: string;
}

export interface Violation {
  id: string;
  vehicle_id: string;
  vehicle_number: string;
  geofence_id: string;
  geofence_name: string;
  event_type: EventType;
  latitude: number;
  longitude: number;
  timestamp: string;
}

/** The WebSocket payload pushed on an entry or exit. */
export interface AlertEvent {
  event_id: string;
  event_type: EventType;
  timestamp: string;
  vehicle: {
    vehicle_id: string;
    vehicle_number: string;
    driver_name: string;
  };
  geofence: {
    geofence_id: string;
    geofence_name: string;
    category: Category;
  };
  location: {
    latitude: number;
    longitude: number;
  };
}

// --- response envelopes -----------------------------------------------------

export interface CreateGeofenceResponse extends Timed {
  id: string;
  name: string;
  status: string;
}

export interface ListGeofencesResponse extends Timed {
  geofences: Geofence[];
}

export interface CreateVehicleResponse extends Timed {
  id: string;
  vehicle_number: string;
  status: string;
}

export interface ListVehiclesResponse extends Timed {
  vehicles: Vehicle[];
}

export interface UpdateLocationResponse extends Timed {
  vehicle_id: string;
  location_updated: boolean;
  current_geofences: GeofenceMembership[];
}

export interface VehicleLocationResponse extends Timed {
  vehicle_id: string;
  vehicle_number: string;
  current_location: VehicleLocation | null;
  current_geofences: GeofenceContext[];
}

export interface ConfigureAlertResponse extends Timed {
  alert_id: string;
  geofence_id: string;
  vehicle_id: string | null;
  event_type: RuleEventType;
  status: string;
}

export interface ListAlertsResponse extends Timed {
  alerts: AlertRule[];
}

export interface ViolationHistoryResponse extends Timed {
  violations: Violation[];
  total_count: number;
}

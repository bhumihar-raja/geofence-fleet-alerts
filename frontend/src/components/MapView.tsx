import { useEffect } from "react";
import {
  CircleMarker,
  MapContainer,
  Polygon,
  Popup,
  TileLayer,
  Tooltip,
  useMap,
  useMapEvents,
} from "react-leaflet";
import type { LatLngExpression } from "leaflet";
import "leaflet/dist/leaflet.css";
import type { Category, Geofence, LatLng } from "../api/types";
import { CATEGORY_COLOR } from "./ui";

/** San Francisco, matching the seeded demo scenario. */
export const DEFAULT_CENTER: LatLngExpression = [37.7849, -122.4094];
export const DEFAULT_ZOOM = 12;

export interface VehiclePin {
  id: string;
  label: string;
  latitude: number;
  longitude: number;
  /** Colour cue: the strongest category the vehicle is currently inside. */
  category?: Category;
  detail?: string;
}

/** Captures map clicks so a page can place a vertex or a vehicle position. */
function ClickCapture({ onClick }: { onClick: (point: LatLng) => void }) {
  useMapEvents({
    click(event) {
      onClick([event.latlng.lat, event.latlng.lng]);
    },
  });
  return null;
}

/** Leaflet measures its container on mount; this nudges it after layout. */
function InvalidateOnMount() {
  const map = useMap();
  useEffect(() => {
    const id = window.setTimeout(() => map.invalidateSize(), 120);
    return () => window.clearTimeout(id);
  }, [map]);
  return null;
}

export function MapView({
  geofences,
  vehicles = [],
  draft = [],
  onMapClick,
  height = "tall",
  center = DEFAULT_CENTER,
}: {
  geofences: Geofence[];
  vehicles?: VehiclePin[];
  /** An in-progress polygon, drawn while the operator places vertices. */
  draft?: LatLng[];
  onMapClick?: (point: LatLng) => void;
  height?: "tall" | "short";
  center?: LatLngExpression;
}) {
  return (
    <div
      className={[
        "map-wrap",
        height === "short" ? "is-short" : "",
        onMapClick ? "is-drawing" : "",
      ]
        .filter(Boolean)
        .join(" ")}
    >
      <MapContainer center={center} zoom={DEFAULT_ZOOM} scrollWheelZoom>
        <InvalidateOnMount />
        <TileLayer
          attribution='&copy; <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a> contributors'
          url="https://{s}.tile.openstreetmap.org/{z}/{x}/{y}.png"
        />

        {onMapClick && <ClickCapture onClick={onMapClick} />}

        {geofences.map((fence) => (
          <Polygon
            key={fence.id}
            positions={fence.coordinates as LatLngExpression[]}
            pathOptions={{
              color: CATEGORY_COLOR[fence.category],
              weight: 3,
              fillOpacity: 0.16,
              // The restricted zone is the one category where a misread is
              // expensive, so it is dashed as well as red.
              dashArray: fence.category === "restricted_zone" ? "6 4" : undefined,
            }}
          >
            <Tooltip sticky>
              <strong>{fence.name}</strong>
              <br />
              {fence.category}
            </Tooltip>
          </Polygon>
        ))}

        {draft.length > 1 && (
          <Polygon
            positions={draft as LatLngExpression[]}
            pathOptions={{
              color: CATEGORY_COLOR.delivery_zone,
              weight: 3,
              dashArray: "8 6",
              fillOpacity: 0.12,
            }}
          />
        )}

        {draft.map((point, index) => (
          <CircleMarker
            key={`draft-${index}-${point[0]}-${point[1]}`}
            center={point as LatLngExpression}
            radius={6}
            pathOptions={{
              color: CATEGORY_COLOR.delivery_zone,
              fillColor: "#ffffff",
              fillOpacity: 1,
              weight: 3,
            }}
          >
            <Tooltip>{`Point ${index + 1}`}</Tooltip>
          </CircleMarker>
        ))}

        {vehicles.map((vehicle) => {
          const color = vehicle.category
            ? CATEGORY_COLOR[vehicle.category]
            : "#667085";
          return (
            <CircleMarker
              key={vehicle.id}
              center={[vehicle.latitude, vehicle.longitude]}
              radius={9}
              pathOptions={{
                color: "#ffffff",
                weight: 3,
                fillColor: color,
                fillOpacity: 1,
              }}
            >
              <Popup>
                <strong>{vehicle.label}</strong>
                <br />
                {vehicle.detail ?? "No zone"}
                <br />
                <span className="mono">
                  {vehicle.latitude.toFixed(5)}, {vehicle.longitude.toFixed(5)}
                </span>
              </Popup>
              <Tooltip direction="top">{vehicle.label}</Tooltip>
            </CircleMarker>
          );
        })}
      </MapContainer>
    </div>
  );
}

export function MapLegend() {
  return (
    <div className="map-legend">
      {(Object.keys(CATEGORY_COLOR) as Category[]).map((category) => (
        <span className="item" key={category}>
          <span
            className="swatch"
            style={{
              borderColor: CATEGORY_COLOR[category],
              background: `${CATEGORY_COLOR[category]}29`,
            }}
          />
          {category}
        </span>
      ))}
    </div>
  );
}

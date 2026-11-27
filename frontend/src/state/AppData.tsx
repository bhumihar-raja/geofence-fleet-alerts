import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from "react";
import { ApiError, api } from "../api/client";
import type { Category, Geofence, Vehicle } from "../api/types";
import { useAlertStream } from "../hooks/useAlertStream";

interface AppData {
  geofences: Geofence[];
  vehicles: Vehicle[];
  categoryById: Record<string, Category>;
  loading: boolean;
  error: string | null;
  reload: () => Promise<void>;
  stream: ReturnType<typeof useAlertStream>;
}

const Context = createContext<AppData | null>(null);

/**
 * Geofences, vehicles and the alert socket are shared by every screen, so
 * they live once at the top rather than being refetched per route. The socket
 * in particular must survive navigation: reconnecting on every click would
 * lose alerts.
 */
export function AppDataProvider({ children }: { children: ReactNode }) {
  const [geofences, setGeofences] = useState<Geofence[]>([]);
  const [vehicles, setVehicles] = useState<Vehicle[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const reload = useCallback(async () => {
    setLoading(true);
    try {
      const [fences, fleet] = await Promise.all([
        api.listGeofences(),
        api.listVehicles(),
      ]);
      setGeofences(fences.geofences);
      setVehicles(fleet.vehicles);
      setError(null);
    } catch (cause) {
      setError(
        cause instanceof ApiError
          ? cause.fullMessage
          : "Could not load geofences and vehicles.",
      );
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void reload();
  }, [reload]);

  const categoryById = useMemo(() => {
    const map: Record<string, Category> = {};
    for (const fence of geofences) map[fence.id] = fence.category;
    return map;
  }, [geofences]);

  const stream = useAlertStream({ categoryById });

  const value = useMemo<AppData>(
    () => ({ geofences, vehicles, categoryById, loading, error, reload, stream }),
    [geofences, vehicles, categoryById, loading, error, reload, stream],
  );

  return <Context.Provider value={value}>{children}</Context.Provider>;
}

export function useAppData(): AppData {
  const value = useContext(Context);
  if (!value) {
    throw new Error("useAppData must be used inside <AppDataProvider>");
  }
  return value;
}

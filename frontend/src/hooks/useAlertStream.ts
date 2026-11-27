import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { WS_URL, api } from "../api/client";
import type { AlertEvent, Category, EventType } from "../api/types";

/**
 * How the feed is currently being fed. The dashboard always shows one of
 * these: the transport is never silent about its own health, because a quiet
 * feed and a broken feed look identical otherwise.
 */
export type StreamStatus = "connecting" | "live" | "reconnecting" | "polling";

/** One row in the alert feed, from either transport. */
export interface FeedItem {
  id: string;
  eventType: EventType;
  timestamp: string;
  vehicleId: string;
  vehicleNumber: string;
  driverName?: string;
  geofenceId: string;
  geofenceName: string;
  category?: Category;
  latitude: number;
  longitude: number;
  source: "socket" | "history";
  /**
   * True only for events that arrived while this client was already
   * watching. Replayed history is false, so a page load cannot raise a
   * toast for something that happened hours ago.
   */
  live: boolean;
}

const MAX_SOCKET_ATTEMPTS = 8;
const POLL_INTERVAL_MS = 5000;
const MAX_FEED_ITEMS = 100;

/**
 * The server replays recent alerts immediately after the upgrade, as one
 * burst. Frames landing inside this window after the socket opens are
 * treated as that replay. The cost of the heuristic is that a real crossing
 * in the first second and a half after connecting is not toasted — it still
 * appears in the feed — which is a far better failure than shouting about
 * stale events on every reload.
 */
const BACKFILL_WINDOW_MS = 1500;

function backoffMs(attempt: number): number {
  return Math.min(1000 * 2 ** (attempt - 1), 30_000);
}

function fromAlert(event: AlertEvent, live: boolean): FeedItem {
  return {
    live,
    id: event.event_id,
    eventType: event.event_type,
    timestamp: event.timestamp,
    vehicleId: event.vehicle.vehicle_id,
    vehicleNumber: event.vehicle.vehicle_number,
    driverName: event.vehicle.driver_name,
    geofenceId: event.geofence.geofence_id,
    geofenceName: event.geofence.geofence_name,
    category: event.geofence.category,
    latitude: event.location.latitude,
    longitude: event.location.longitude,
    source: "socket",
  };
}

interface Options {
  /** Resolves a category for items that arrive without one. */
  categoryById?: Record<string, Category>;
  paused?: boolean;
}

/**
 * Subscribes to /ws/alerts, with exponential backoff and a polling fallback.
 *
 * Reconnecting is not enough on its own: events that fired while the socket
 * was down would be missing. On every (re)connect the server replays its
 * recent alerts, and items are de-duplicated by id, so the feed closes its
 * own gaps.
 */
export function useAlertStream({ categoryById, paused = false }: Options = {}) {
  const [status, setStatus] = useState<StreamStatus>("connecting");
  const [items, setItems] = useState<FeedItem[]>([]);
  const [attempt, setAttempt] = useState(0);

  const socketRef = useRef<WebSocket | null>(null);
  const reconnectRef = useRef<number | null>(null);
  const pollRef = useRef<number | null>(null);
  const attemptRef = useRef(0);
  const closedByUs = useRef(false);
  const pausedRef = useRef(paused);

  // Timestamp after which frames count as live rather than replayed.
  const liveFromRef = useRef(Number.POSITIVE_INFINITY);
  // The first poll in fallback mode returns history, not news.
  const polledOnceRef = useRef(false);

  // Held in a ref, not a dependency: the category lookup changes identity
  // whenever geofences reload, and nothing about that should tear down a
  // healthy socket.
  const categoryRef = useRef(categoryById);

  useEffect(() => {
    pausedRef.current = paused;
  }, [paused]);

  useEffect(() => {
    categoryRef.current = categoryById;
  }, [categoryById]);

  const push = useCallback((incoming: FeedItem[]) => {
    if (incoming.length === 0 || pausedRef.current) return;

    setItems((current) => {
      const seen = new Set(current.map((item) => item.id));
      const fresh = incoming.filter((item) => !seen.has(item.id));
      if (fresh.length === 0) return current;

      return [...fresh, ...current]
        .sort((a, b) => b.timestamp.localeCompare(a.timestamp))
        .slice(0, MAX_FEED_ITEMS);
    });
  }, []);

  // --- polling fallback -----------------------------------------------------
  const startPolling = useCallback(() => {
    if (pollRef.current !== null) return;

    setStatus("polling");

    const poll = async () => {
      try {
        const page = await api.violationHistory({ limit: 20 });
        push(
          page.violations.map((v) => ({
            id: v.id,
            eventType: v.event_type,
            timestamp: v.timestamp,
            vehicleId: v.vehicle_id,
            vehicleNumber: v.vehicle_number,
            geofenceId: v.geofence_id,
            geofenceName: v.geofence_name,
            category: categoryRef.current?.[v.geofence_id],
            latitude: v.latitude,
            longitude: v.longitude,
            source: "history" as const,
            live: polledOnceRef.current,
          })),
        );
        polledOnceRef.current = true;
      } catch {
        // Keep polling: the API may simply be restarting.
      }
    };

    void poll();
    pollRef.current = window.setInterval(poll, POLL_INTERVAL_MS);
  }, [push]);

  const stopPolling = useCallback(() => {
    if (pollRef.current !== null) {
      window.clearInterval(pollRef.current);
      pollRef.current = null;
    }
  }, []);

  // --- socket ---------------------------------------------------------------
  useEffect(() => {
    closedByUs.current = false;

    const connect = () => {
      attemptRef.current += 1;
      setAttempt(attemptRef.current);
      setStatus(attemptRef.current === 1 ? "connecting" : "reconnecting");

      let socket: WebSocket;
      try {
        socket = new WebSocket(WS_URL);
      } catch {
        scheduleReconnect();
        return;
      }
      socketRef.current = socket;

      socket.onopen = () => {
        attemptRef.current = 0;
        setAttempt(0);
        setStatus("live");
        // Anything the server replays lands in the next moment; only what
        // arrives after that counts as news.
        liveFromRef.current = Date.now() + BACKFILL_WINDOW_MS;
        stopPolling();
      };

      socket.onmessage = (message) => {
        try {
          const event = JSON.parse(message.data as string) as AlertEvent;
          push([fromAlert(event, Date.now() >= liveFromRef.current)]);
        } catch {
          // A frame we cannot parse is not worth tearing the socket down for.
        }
      };

      socket.onclose = () => {
        socketRef.current = null;
        if (!closedByUs.current) scheduleReconnect();
      };

      socket.onerror = () => {
        // onclose always follows, which is where reconnection is handled.
        socket.close();
      };
    };

    const scheduleReconnect = () => {
      if (closedByUs.current) return;

      if (attemptRef.current >= MAX_SOCKET_ATTEMPTS) {
        // The socket is not coming back on its own. Degrade to polling
        // rather than going quiet, and keep trying in the background.
        startPolling();
        reconnectRef.current = window.setTimeout(connect, 30_000);
        return;
      }

      setStatus("reconnecting");
      reconnectRef.current = window.setTimeout(connect, backoffMs(attemptRef.current));
    };

    connect();

    return () => {
      closedByUs.current = true;
      if (reconnectRef.current !== null) window.clearTimeout(reconnectRef.current);
      stopPolling();
      socketRef.current?.close();
      socketRef.current = null;
    };
  }, [push, startPolling, stopPolling]);

  const clear = useCallback(() => setItems([]), []);

  /**
   * The newest restricted-zone entry that arrived while we were watching.
   * Replayed history is excluded: a toast means "this just happened", so
   * reloading the page must not raise one for a stale event.
   */
  const criticalAlert = useMemo(
    () =>
      items.find(
        (item) =>
          item.live &&
          item.category === "restricted_zone" &&
          item.eventType === "entry",
      ) ?? null,
    [items],
  );

  return useMemo(
    () => ({ status, items, attempt, criticalAlert, clear }),
    [status, items, attempt, criticalAlert, clear],
  );
}

package api

import (
	"log/slog"
	"net/http"

	"github.com/gorilla/websocket"
)

// handleWebSocket upgrades the connection and hands it to the hub.
//
// The socket is one-way in practice — the server pushes alerts and the client
// never needs to say anything — but WebSocket is used rather than SSE because
// it keeps the door open for client-side filtering later (subscribing to a
// single vehicle or zone) without changing the transport.
func (s *Server) handleWebSocket(w http.ResponseWriter, r *http.Request) {
	upgrader := websocket.Upgrader{
		ReadBufferSize:  1024,
		WriteBufferSize: 4096,
		// Origin is checked against the same allow-list as CORS. A browser
		// cannot be relied on to omit a forged Origin, but this keeps the
		// socket consistent with the REST surface.
		CheckOrigin: func(r *http.Request) bool {
			origin := r.Header.Get("Origin")
			if origin == "" {
				return true // non-browser client, e.g. websocat or a test
			}
			return s.cfg.AllowsOrigin(origin)
		},
	}

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		// Upgrade already wrote an error response.
		slog.Warn("websocket upgrade failed", "error", err)
		return
	}

	// Backfill so a dashboard opened mid-shift is not empty until the next
	// crossing. A client that reconnects after a drop gets the same window,
	// and de-duplicates on event_id.
	backlog, err := s.store.RecentAlerts(r.Context(), 25)
	if err != nil {
		slog.Error("loading alert backlog", "error", err)
		backlog = nil
	}

	// Oldest first, so the client's feed reads in chronological order.
	for i, j := 0, len(backlog)-1; i < j; i, j = i+1, j-1 {
		backlog[i], backlog[j] = backlog[j], backlog[i]
	}

	s.hub.Add(conn, backlog)
}

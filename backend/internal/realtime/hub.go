// Package realtime broadcasts alerts to connected WebSocket clients.
//
// The hub owns its client set and is driven by a single goroutine, so no
// client map is ever touched from two places at once. Every send is
// non-blocking: a client that cannot keep up is disconnected rather than
// allowed to stall the broadcast for everyone else. Dropping a slow dashboard
// is recoverable — it reconnects and backfills from /violations/history —
// whereas a blocked hub would stall the whole fleet's alerts.
package realtime

import (
	"encoding/json"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/abhijeet/geofence-alerts/internal/models"
	"github.com/gorilla/websocket"
)

const (
	// clientBuffer is how many alerts may queue for one slow client.
	clientBuffer = 64
	// writeWait is the deadline for a single frame.
	writeWait = 10 * time.Second
	// pongWait is how long a client may go silent before it is cut.
	pongWait = 60 * time.Second
	// pingPeriod must stay comfortably below pongWait.
	pingPeriod = 25 * time.Second
)

// Hub fans alerts out to connected clients.
type Hub struct {
	register   chan *client
	unregister chan *client
	broadcast  chan []byte
	clients    map[*client]struct{}
	count      atomic.Int64
}

type client struct {
	conn *websocket.Conn
	send chan []byte
	hub  *Hub
}

// NewHub returns a hub that is not yet running; call Run in a goroutine.
func NewHub() *Hub {
	return &Hub{
		register:   make(chan *client),
		unregister: make(chan *client),
		broadcast:  make(chan []byte, 256),
		clients:    make(map[*client]struct{}),
	}
}

// Run owns the client set until done is closed.
func (h *Hub) Run(done <-chan struct{}) {
	for {
		select {
		case c := <-h.register:
			h.clients[c] = struct{}{}
			h.count.Store(int64(len(h.clients)))
			slog.Info("alert client connected", "clients", len(h.clients))

		case c := <-h.unregister:
			if _, ok := h.clients[c]; ok {
				delete(h.clients, c)
				close(c.send)
				h.count.Store(int64(len(h.clients)))
				slog.Info("alert client disconnected", "clients", len(h.clients))
			}

		case payload := <-h.broadcast:
			for c := range h.clients {
				select {
				case c.send <- payload:
				default:
					// Buffer full: this client is not keeping up.
					delete(h.clients, c)
					close(c.send)
					h.count.Store(int64(len(h.clients)))
					slog.Warn("dropping slow alert client", "clients", len(h.clients))
				}
			}

		case <-done:
			for c := range h.clients {
				delete(h.clients, c)
				close(c.send)
			}
			h.count.Store(0)
			return
		}
	}
}

// Clients reports the number of connected clients.
func (h *Hub) Clients() int { return int(h.count.Load()) }

// Broadcast queues alerts for delivery. It never blocks the caller, so it is
// safe to call from an HTTP handler's hot path.
func (h *Hub) Broadcast(events ...models.AlertEvent) {
	for _, event := range events {
		payload, err := json.Marshal(event)
		if err != nil {
			slog.Error("encoding alert for broadcast", "error", err, "event_id", event.EventID)
			continue
		}
		select {
		case h.broadcast <- payload:
		default:
			slog.Warn("alert broadcast queue full, dropping", "event_id", event.EventID)
		}
	}
}

// Add registers a connection and starts its read and write pumps.
func (h *Hub) Add(conn *websocket.Conn, backlog []models.AlertEvent) {
	c := &client{conn: conn, send: make(chan []byte, clientBuffer), hub: h}
	h.register <- c

	// Give the new client the recent history so a dashboard opened mid-shift
	// is not blank until the next crossing.
	for _, event := range backlog {
		if payload, err := json.Marshal(event); err == nil {
			select {
			case c.send <- payload:
			default:
			}
		}
	}

	go c.writePump()
	go c.readPump()
}

// readPump keeps the connection's read side alive so pongs are processed,
// and notices when the peer goes away.
func (c *client) readPump() {
	defer func() {
		c.hub.unregister <- c
		_ = c.conn.Close()
	}()

	c.conn.SetReadLimit(4096)
	_ = c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		return c.conn.SetReadDeadline(time.Now().Add(pongWait))
	})

	for {
		if _, _, err := c.conn.ReadMessage(); err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseNormalClosure) {
				slog.Debug("alert client read error", "error", err)
			}
			return
		}
		// Inbound frames are not part of the protocol; reading them only
		// refreshes the deadline.
	}
}

func (c *client) writePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		_ = c.conn.Close()
	}()

	for {
		select {
		case payload, ok := <-c.send:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				_ = c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			if err := c.conn.WriteMessage(websocket.TextMessage, payload); err != nil {
				return
			}

		case <-ticker.C:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

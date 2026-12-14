package notification

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const (
	wsWriteWait  = 10 * time.Second
	wsPongWait   = 60 * time.Second
	wsPingPeriod = (wsPongWait * 9) / 10
)

var wsUpgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	// Allow local/dev origins; tighten with an explicit origin allowlist in production.
	CheckOrigin: func(r *http.Request) bool { return true },
}

type wsClient struct {
	userID string
	conn   *websocket.Conn
	send   chan []byte
}

// WSHub manages active WebSocket client connections and pushes notification messages.
type WSHub struct {
	mu      sync.RWMutex
	clients map[*wsClient]struct{}
}

// NewWSHub creates a new WebSocket notification hub.
func NewWSHub() *WSHub {
	return &WSHub{
		clients: make(map[*wsClient]struct{}),
	}
}

// ServeWS upgrades an HTTP connection to WebSocket and registers the client.
// Optional query parameter: ?user_id=<id> to receive user-targeted notifications.
func (h *WSHub) ServeWS(w http.ResponseWriter, r *http.Request) {
	conn, err := wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("[WSHub] Upgrade failed: %v", err)
		return
	}

	client := &wsClient{
		userID: r.URL.Query().Get("user_id"),
		conn:   conn,
		send:   make(chan []byte, 64),
	}

	h.register(client)
	log.Printf("[WSHub] Client connected (user_id=%q, total=%d)", client.userID, h.ClientCount())

	go h.writePump(client)
	h.readPump(client)
}

// Notify serializes msg as JSON and pushes it to matching connected WebSocket clients.
// If recipient is empty, the notification is broadcast to all connected clients.
func (h *WSHub) Notify(_ context.Context, recipient string, msg Message) error {
	payload, err := json.Marshal(msg)
	if err != nil {
		return err
	}

	h.mu.RLock()
	defer h.mu.RUnlock()

	for c := range h.clients {
		if recipient != "" && c.userID != "" && c.userID != recipient {
			continue
		}
		select {
		case c.send <- payload:
		default:
			// Drop message for slow/stalled client rather than blocking Kafka consumer.
			log.Printf("[WSHub] Send buffer full, dropping message for user_id=%q", c.userID)
		}
	}
	return nil
}

// ClientCount returns the number of currently connected WebSocket clients.
func (h *WSHub) ClientCount() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.clients)
}

func (h *WSHub) register(c *wsClient) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.clients[c] = struct{}{}
}

func (h *WSHub) unregister(c *wsClient) {
	h.mu.Lock()
	if _, ok := h.clients[c]; ok {
		delete(h.clients, c)
		close(c.send)
	}
	h.mu.Unlock()
	_ = c.conn.Close()
}

func (h *WSHub) readPump(c *wsClient) {
	defer func() {
		h.unregister(c)
		log.Printf("[WSHub] Client disconnected (user_id=%q, total=%d)", c.userID, h.ClientCount())
	}()

	c.conn.SetReadLimit(4096)
	_ = c.conn.SetReadDeadline(time.Now().Add(wsPongWait))
	c.conn.SetPongHandler(func(string) error {
		return c.conn.SetReadDeadline(time.Now().Add(wsPongWait))
	})

	for {
		if _, _, err := c.conn.ReadMessage(); err != nil {
			break
		}
	}
}

func (h *WSHub) writePump(c *wsClient) {
	ticker := time.NewTicker(wsPingPeriod)
	defer func() {
		ticker.Stop()
		_ = c.conn.Close()
	}()

	for {
		select {
		case msg, ok := <-c.send:
			_ = c.conn.SetWriteDeadline(time.Now().Add(wsWriteWait))
			if !ok {
				_ = c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		case <-ticker.C:
			_ = c.conn.SetWriteDeadline(time.Now().Add(wsWriteWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

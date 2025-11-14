package websocket

import (
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"ride-hail/internal/logger"
	"ride-hail/internal/models"

	"github.com/gorilla/websocket"
)

const (
	writeWait      = 10 * time.Second
	pongWait       = 60 * time.Second
	pingPeriod     = 30 * time.Second
	maxMessageSize = 512
)

type Client struct {
	hub      *Hub
	conn     *websocket.Conn
	send     chan []byte
	id       string
	lastPing time.Time
	mu       sync.Mutex
}

type Hub struct {
	clients    map[string]*Client
	broadcast  chan []byte
	register   chan *Client
	unregister chan *Client
	mu         sync.RWMutex
	log        *logger.Logger
}

func NewHub() *Hub {
	return &Hub{
		broadcast:  make(chan []byte),
		register:   make(chan *Client),
		unregister: make(chan *Client),
		clients:    make(map[string]*Client),
	}
}

func (h *Hub) Run() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case client := <-h.register:
			h.mu.Lock()
			h.clients[client.id] = client
			h.mu.Unlock()
			if h.log != nil {
				h.log.Info("Passenger connected via WebSocket", logger.F("passenger_id", client.id))
			}

		case client := <-h.unregister:
			h.mu.Lock()
			if _, ok := h.clients[client.id]; ok {
				delete(h.clients, client.id)
				close(client.send)
			}
			h.mu.Unlock()
			if h.log != nil {
				h.log.Info("Passenger disconnected from WebSocket", logger.F("passenger_id", client.id))
			}

		case message := <-h.broadcast:
			h.mu.RLock()
			for _, client := range h.clients {
				select {
				case client.send <- message:
				default:
					close(client.send)
					delete(h.clients, client.id)
				}
			}
			h.mu.RUnlock()

		case <-ticker.C:
			h.pingAllClients()
		}
	}
}

func (h *Hub) pingAllClients() {
	h.mu.RLock()
	defer h.mu.RUnlock()

	pingMsg := models.WebSocketMessage{
		Type:      models.WSMsgTypePing,
		Timestamp: time.Now(),
	}
	data, _ := json.Marshal(pingMsg)

	for id, client := range h.clients {
		select {
		case client.send <- data:
		default:
			if h.log != nil {
				h.log.Debug("Failed to send ping to passenger", logger.F("passenger_id", id))
			}
		}
	}
}

func (h *Hub) SendToClient(clientID string, message interface{}) error {
	h.mu.RLock()
	client, exists := h.clients[clientID]
	h.mu.RUnlock()

	if !exists {
		return fmt.Errorf("passenger %s not connected", clientID)
	}

	data, err := json.Marshal(message)
	if err != nil {
		return fmt.Errorf("failed to marshal message: %w", err)
	}

	select {
	case client.send <- data:
		return nil
	case <-time.After(30 * time.Second):
		return fmt.Errorf("timeout sending message to passenger %s", clientID)
	}
}

func (h *Hub) IsClientConnected(clientID string) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	_, ok := h.clients[clientID]
	return ok
}

func (c *Client) readPump() {
	defer func() {
		c.hub.unregister <- c
		c.conn.Close()
	}()

	c.conn.SetReadLimit(maxMessageSize)
	c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		c.conn.SetReadDeadline(time.Now().Add(pongWait))
		c.mu.Lock()
		c.lastPing = time.Now()
		c.mu.Unlock()
		return nil
	})

	for {
		_, message, err := c.conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				if c.hub.log != nil {
					c.hub.log.Error("WebSocket unexpected close error", err, logger.F("passenger_id", c.id))
				}
			}
			break
		}

		c.handleMessage(message)
	}
}

func (c *Client) handleMessage(message []byte) {
	var wsMsg models.WebSocketMessage
	if err := json.Unmarshal(message, &wsMsg); err != nil {
		if c.hub.log != nil {
			c.hub.log.Error("Failed to unmarshal WebSocket message", err, logger.F("passenger_id", c.id))
		}
		return
	}

	switch wsMsg.Type {
	case models.WSMsgTypePong:
		c.mu.Lock()
		c.lastPing = time.Now()
		c.mu.Unlock()
	default:
		if c.hub.log != nil {
			c.hub.log.Debug("Received message from passenger",
				logger.F("type", wsMsg.Type),
				logger.F("passenger_id", c.id))
		}
	}
}

func (c *Client) writePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		c.conn.Close()
	}()

	for {
		select {
		case message, ok := <-c.send:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}

			w, err := c.conn.NextWriter(websocket.TextMessage)
			if err != nil {
				return
			}
			w.Write(message)

			// Add queued messages to the current websocket message
			n := len(c.send)
			for i := 0; i < n; i++ {
				w.Write([]byte{'\n'})
				w.Write(<-c.send)
			}

			if err := w.Close(); err != nil {
				return
			}

		case <-ticker.C:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

// Close implements graceful shutdown
func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()

	for _, client := range h.clients {
		client.conn.Close()
	}

	close(h.register)
	close(h.unregister)
	close(h.broadcast)

	if h.log != nil {
		h.log.Info("WebSocket Hub closed")
	}
}

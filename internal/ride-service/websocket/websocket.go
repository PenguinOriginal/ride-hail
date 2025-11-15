package websocket

import (
	"encoding/json"
	"errors"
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

	// Добавлена защита состояния клиента
	mu       sync.Mutex
	isClosed bool
}

// Send - безопасный метод отправки сообщения клиенту.
// Гарантирует, что мы не пишем в закрытый канал.
func (c *Client) Send(message []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.isClosed {
		return errors.New("client connection is closed")
	}

	select {
	case c.send <- message:
		return nil
	default:
		return errors.New("client send buffer is full")
	}
}

// Close - безопасное закрытие соединения со стороны клиента
func (c *Client) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.isClosed {
		return
	}

	c.isClosed = true
	close(c.send)
	c.conn.Close()
}

type Hub struct {
	clients    map[string]*Client
	broadcast  chan []byte
	register   chan *Client
	unregister chan *Client

	mu       sync.RWMutex
	shutdown bool // Флаг для безопасной остановки
	log      *logger.Logger
}

func NewHub() *Hub {
	return &Hub{
		broadcast:  make(chan []byte),
		register:   make(chan *Client),
		unregister: make(chan *Client),
		clients:    make(map[string]*Client),
	}
}

// RegisterSafe - безопасная регистрация клиента.
// Защищает от записи в закрытый канал register при остановке сервиса.
func (h *Hub) Register(c *Client) error {
	h.mu.RLock()
	defer h.mu.RUnlock()

	if h.shutdown {
		return errors.New("hub is shutting down")
	}

	// ВАЖНО: Мы держим RLock во время записи.
	// Это требует, чтобы consumer (Hub.Run) не блокировался надолго.
	select {
	case h.register <- c:
		return nil
	case <-time.After(1 * time.Second):
		return errors.New("timeout registering client")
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
				// ИЗМЕНЕНИЕ: Мы НЕ закрываем client.send здесь.
				// Канал закроет сам клиент в своем методе Close() или writePump.
				// Это устраняет гонку, когда кто-то пытается писать клиенту, которого только что удалили.
			}
			h.mu.Unlock()
			if h.log != nil {
				h.log.Info("Passenger disconnected from WebSocket", logger.F("passenger_id", client.id))
			}

		case message := <-h.broadcast:
			h.mu.RLock()
			for _, client := range h.clients {
				// Используем безопасный метод Send
				// Если буфер полон или клиент закрыт, мы просто отключаем его
				if err := client.Send(message); err != nil {
					// Запускаем отключение в отдельной горутине, чтобы не блокировать broadcast loop
					go func(c *Client) {
						h.unregister <- c
						c.Close()
					}(client)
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
		if err := client.Send(data); err != nil {
			if h.log != nil {
				h.log.Debug("Failed to send ping to passenger (removing)", logger.F("passenger_id", id))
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

	// ИЗМЕНЕНИЕ: Используем безопасный Send
	return client.Send(data)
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
		c.Close() // Безопасное закрытие ресурсов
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
		// Обратите внимание: мы не закрываем c.send здесь, так как
		// writePump завершается, когда c.send уже закрыт (в методе Close)
	}()

	for {
		select {
		case message, ok := <-c.send:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				// Канал закрыт (вызван c.Close()), отправляем CloseMessage и выходим
				c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}

			w, err := c.conn.NextWriter(websocket.TextMessage)
			if err != nil {
				return
			}
			w.Write(message)

			// Add queued messages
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

func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.shutdown = true // Устанавливаем флаг, запрещающий новые регистрации

	// Закрываем каналы только после установки флага
	close(h.register)
	close(h.unregister)
	close(h.broadcast)

	// Закрываем соединения всех клиентов
	for _, client := range h.clients {
		client.Close()
	}

	if h.log != nil {
		h.log.Info("WebSocket Hub closed")
	}
}

package websocket

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"ride-hail/internal/logger"
	"ride-hail/internal/models"

	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin: func(r *http.Request) bool {
		return true
	},
}

type DriverConnection struct {
	DriverID        string
	UserID          string
	Conn            *websocket.Conn
	Send            chan []byte
	Hub             *Hub
	LastPing        time.Time
	IsAuthenticated bool
	AuthTimer       *time.Timer
	mu              sync.Mutex
	isClosed        bool
}
type Hub struct {
	drivers    map[string]*DriverConnection
	register   chan *DriverConnection
	unregister chan *DriverConnection
	broadcast  chan *BroadcastMessage
	mu         sync.RWMutex
	log        *logger.Logger
}

type BroadcastMessage struct {
	DriverID string
	Data     []byte
}

func NewHub(log *logger.Logger) *Hub {
	return &Hub{
		drivers:    make(map[string]*DriverConnection),
		register:   make(chan *DriverConnection),
		unregister: make(chan *DriverConnection),
		broadcast:  make(chan *BroadcastMessage),
		log:        log,
	}
}

func (c *DriverConnection) SendMessage(message []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.isClosed {
		return fmt.Errorf("connection closed")
	}

	select {
	case c.Send <- message:
		return nil
	default:
		return fmt.Errorf("buffer full")
	}
}

func (c *DriverConnection) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.isClosed {
		return
	}
	c.isClosed = true
	close(c.Send)
	c.Conn.Close()
}

func (h *Hub) Run() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case conn := <-h.register:
			h.mu.Lock()
			h.drivers[conn.DriverID] = conn
			h.mu.Unlock()
			h.log.Info("Driver connected via WebSocket", logger.F("driver_id", conn.DriverID))
		case conn := <-h.unregister:
			h.mu.Lock()
			if _, ok := h.drivers[conn.DriverID]; ok {
				delete(h.drivers, conn.DriverID)
			}
			h.mu.Unlock()
			h.log.Info("Driver disconnected from WebSocket", logger.F("driver_id", conn.DriverID))

		case message := <-h.broadcast:
			h.mu.Lock()
			conn, ok := h.drivers[message.DriverID]
			h.mu.Unlock()
			if ok {
				if err := conn.SendMessage(message.Data); err != nil {
					// Если не вышло отправить, отключаем водителя асинхронно
					go func(c *DriverConnection) {
						h.unregister <- c
						c.Close()
					}(conn)
				}
			}
		case <-ticker.C:
			h.pingAllDrivers()

		}
	}
}

func (h *Hub) pingAllDrivers() {
	h.mu.RLock()
	defer h.mu.RUnlock()

	pingMsg := models.WebSocketMessage{
		Type:      "ping",
		Timestamp: time.Now(),
	}
	data, _ := json.Marshal(pingMsg)

	for _, conn := range h.drivers {
		_ = conn.SendMessage(data)
	}
}

func (h *Hub) SendToDriver(driverID string, message interface{}) error {
	// Маршалим сообщение ДО получения блокировки
	data, err := json.Marshal(message)
	if err != nil {
		return fmt.Errorf("failed to marshal message: %w", err)
	}

	h.mu.RLock()
	conn, ok := h.drivers[driverID]
	h.mu.RUnlock()

	if !ok {
		return fmt.Errorf("driver %s not connected", driverID)
	}

	return conn.SendMessage(data)
}

func (h *Hub) IsDriverConnected(driverID string) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	_, ok := h.drivers[driverID]
	return ok
}

func (c *DriverConnection) readPump() {
	defer func() {
		// 1. Попытка удалить из хаба (с таймаутом, чтобы не зависнуть, если хаб мертв)
		select {
		case c.Hub.unregister <- c:
		case <-time.After(1 * time.Second):
			c.Hub.log.Error("Failed to unregister driver (hub might be closed)",
				nil, logger.F("driver_id", c.DriverID))
		}

		// 2. ВАЖНО: Вызываем безопасный метод Close(), а не c.Conn.Close() напрямую!
		// Этот метод ставит флаг isClosed и безопасно закрывает канал c.Send.
		c.Close()
	}()

	c.Conn.SetReadLimit(1024 * 1024) // Лимит 1Мб
	c.Conn.SetReadDeadline(time.Now().Add(60 * time.Second))

	c.Conn.SetPongHandler(func(string) error {
		c.Conn.SetReadDeadline(time.Now().Add(60 * time.Second))

		// Защищаем обновление времени мьютексом
		c.mu.Lock()
		c.LastPing = time.Now()
		c.mu.Unlock()
		return nil
	})

	for {
		_, message, err := c.Conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				c.Hub.log.Error("WebSocket read error", err, logger.F("driver_id", c.DriverID))
			}
			break
		}
		c.handleMessage(message)
	}
}

func (c *DriverConnection) handleMessage(message []byte) {
	var wsMsg models.WebSocketMessage

	if err := json.Unmarshal(message, &wsMsg); err != nil {
		c.Hub.log.Error("Failed to unmarshal WebSocket message", err, logger.F("driver_id", c.DriverID))
		return
	}

	switch wsMsg.Type {
	case "pong":
		c.mu.Lock()
		c.LastPing = time.Now()
		c.mu.Unlock()

	case "ride_response":
		var rideResponse models.RideResponse
		responseData, err := json.Marshal(wsMsg.Data)
		if err != nil {
			c.Hub.log.Error("Failed to marshal ride response", err, logger.F("driver_id", c.DriverID))
			return
		}

		if err := json.Unmarshal(responseData, &rideResponse); err != nil {
			c.Hub.log.Error("Failed to parse ride response", err, logger.F("driver_id", c.DriverID))
			return
		}

		// ✅ Валидация обязательных полей
		if rideResponse.OfferID == "" || rideResponse.RideID == "" {
			c.Hub.log.Error("Missing required fields in ride response", nil, logger.F("driver_id", c.DriverID))
			return
		}

		// ✅ КРИТИЧНО: DriverID берется из WebSocket соединения, а не из сообщения!
		// Это предотвращает spoofing атаки
		c.Hub.log.Info("Driver responded to ride offer",
			logger.F("driver_id", c.DriverID),
			logger.F("ride_id", rideResponse.RideID),
			logger.F("offer_id", rideResponse.OfferID),
			logger.F("accepted", rideResponse.Accepted))

	case "location_update":
		var locationData models.LocationData
		locData, _ := json.Marshal(wsMsg.Data)
		if err := json.Unmarshal(locData, &locationData); err != nil {
			c.Hub.log.Error("Failed to unmarshal WebSocket message", err, logger.F("driver_id", c.DriverID))
			return
		}
		c.Hub.log.Debug("Received location update via WebSocket",
			logger.F("driver_id", c.DriverID),
			logger.F("lat", locationData.Latitude),
			logger.F("lng", locationData.Longitude))
	default:
		c.Hub.log.Debug("Unknown WebSocket message type",
			logger.F("type", wsMsg.Type),
			logger.F("driver_id", c.DriverID))
	}
}

func (c *DriverConnection) writePump() {
	ticker := time.NewTicker(30 * time.Second)
	defer func() {
		ticker.Stop()
		c.Conn.Close()
	}()
	for {
		select {
		case message, ok := <-c.Send:
			c.Conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if !ok {
				c.Conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			w, err := c.Conn.NextWriter(websocket.TextMessage)
			if err != nil {
				return
			}
			w.Write(message)

			n := len(c.Send)
			for i := 0; i < n; i++ {
				w.Write([]byte{'\n'})
				w.Write(<-c.Send)
			}
			if err := w.Close(); err != nil {
				return
			}

		case <-ticker.C:
			c.Conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := c.Conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

// Close implements the Shutdownable interface for graceful shutdown
func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()

	// Close all driver connections
	for _, conn := range h.drivers {
		conn.Conn.Close()
	}

	// Close channels
	close(h.register)
	close(h.unregister)
	close(h.broadcast)

	h.log.Info("WebSocket Hub closed")
}

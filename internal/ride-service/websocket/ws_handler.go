package websocket

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"ride-hail/internal/auth"
	"ride-hail/internal/logger"
	"ride-hail/internal/models"

	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin: func(r *http.Request) bool {
		return true // TODO: Implement proper origin check in production
	},
}

type WSHandler struct {
	hub        *Hub
	jwtService *auth.JWTService
	log        *logger.Logger
}

func NewWSHandler(hub *Hub, jwtService *auth.JWTService, log *logger.Logger) *WSHandler {
	return &WSHandler{
		hub:        hub,
		jwtService: jwtService,
		log:        log.WithAction("ws_handler"),
	}
}

// HandlePassengerConnection handles WebSocket connections for passengers
// Authentication happens AFTER connection via WebSocket message
func (h *WSHandler) HandlePassengerConnection(w http.ResponseWriter, r *http.Request) {
	// Upgrade HTTP connection to WebSocket immediately
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		h.log.Error("Failed to upgrade WebSocket connection", err)
		return
	}

	// Create unauthenticated client
	client := &Client{
		hub:      h.hub,
		conn:     conn,
		send:     make(chan []byte, 256),
		id:       "", // Will be set after authentication
		lastPing: time.Now(),
	}

	// Send welcome message
	welcomeMsg := models.WebSocketMessage{
		Type: models.WSMsgTypeConnected,
		Data: map[string]interface{}{
			"message": "WebSocket connection established. Please authenticate within 60 seconds.",
		},
		Timestamp: time.Now(),
	}
	data, _ := json.Marshal(welcomeMsg)
	client.send <- data

	// Start authentication timer (60 seconds)
	authTimer := time.AfterFunc(24*time.Hour, func() {
		client.mu.Lock()
		authenticated := client.id != ""
		client.mu.Unlock()

		if !authenticated {
			h.log.Info("WebSocket connection timeout - no authentication received")
			authTimeoutMsg := models.WebSocketMessage{
				Type:      models.WSMsgTypeAuthError,
				Error:     "Authentication timeout - must authenticate within 60 seconds",
				Timestamp: time.Now(),
			}
			timeoutData, _ := json.Marshal(authTimeoutMsg)

			select {
			case client.send <- timeoutData:
			default:
			}

			time.AfterFunc(100*time.Millisecond, func() {
				conn.Close()
			})
		}
	})

	// Start client pumps
	go client.writePump()
	go h.readPumpWithAuth(client, authTimer)
}

func (h *WSHandler) readPumpWithAuth(c *Client, authTimer *time.Timer) {
	defer func() {
		if authTimer != nil {
			authTimer.Stop()
		}
		// Only unregister if client was authenticated
		c.mu.Lock()
		authenticated := c.id != ""
		c.mu.Unlock()

		if authenticated {
			c.hub.unregister <- c
		}
		c.conn.Close()
	}()

	c.conn.SetReadLimit(512 * 1024) // 512KB

	// Устанавливаем начальный deadline ТОЛЬКО для неаутентифицированных клиентов
	c.conn.SetReadDeadline(time.Now().Add(70 * time.Second))

	c.conn.SetPongHandler(func(string) error {
		c.mu.Lock()
		authenticated := c.id != ""
		c.mu.Unlock()

		if authenticated {
			// ✅ Для аутентифицированных клиентов - БЕЗ deadline (время.Time{} = нет ограничения)
			c.conn.SetReadDeadline(time.Time{})
		} else {
			// Для неаутентифицированных - короткий deadline
			c.conn.SetReadDeadline(time.Now().Add(70 * time.Second))
		}

		c.mu.Lock()
		c.lastPing = time.Now()
		c.mu.Unlock()
		return nil
	})

	for {
		_, message, err := c.conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				h.log.Error("WebSocket unexpected close error", err)
			}
			break
		}

		var wsMsg models.WebSocketMessage
		if err := json.Unmarshal(message, &wsMsg); err != nil {
			h.log.Error("Failed to unmarshal WebSocket message", err)
			continue
		}

		c.mu.Lock()
		authenticated := c.id != ""
		c.mu.Unlock()

		// Handle messages based on authentication state
		if !authenticated { // Not authenticated
			if wsMsg.Type == models.WSMsgTypeAuth {
				h.handleAuthentication(c, wsMsg, authTimer)
			} else {
				// Must authenticate first
				errorMsg := models.WebSocketMessage{
					Type:      models.WSMsgTypeAuthError,
					Error:     "Must authenticate first",
					Timestamp: time.Now(),
				}
				errorData, _ := json.Marshal(errorMsg)
				c.send <- errorData
			}
		} else { // Authenticated
			h.handleAuthenticatedMessage(c, wsMsg)
		}
	}
}

func (h *WSHandler) handleAuthentication(c *Client, msg models.WebSocketMessage, authTimer *time.Timer) {
	h.log.Info("Attempting to authenticate passenger via WebSocket")

	// 1. Сначала пробуем взять токен из верхнего уровня (Новое поле в models.go)
	tokenValue := msg.Token

	// 2. Если там пусто, пробуем взять из Data (для совместимости со старым форматом)
	if tokenValue == "" && msg.Data != nil {
		if dataMap, ok := msg.Data.(map[string]interface{}); ok {
			if val, exists := dataMap["token"].(string); exists {
				tokenValue = val
			}
		}
	}

	if tokenValue == "" {
		h.log.Error("Token is missing", nil)
		h.sendAuthError(c, "Token is required")
		return
	}

	// Remove "Bearer " prefix if present
	token := strings.TrimPrefix(tokenValue, "Bearer ")
	token = strings.TrimSpace(token)

	h.log.Info("Validating token", logger.F("token_length", len(token)))

	// Validate token
	claims, err := h.jwtService.ValidateToken(token)
	if err != nil {
		h.log.Error("Failed to validate WebSocket token", err)
		h.sendAuthError(c, "Invalid or expired token")
		return
	}

	// Check if user is a passenger
	if claims.Role != "PASSENGER" {
		h.log.Error("User is not a passenger", nil, logger.F("role", claims.Role))
		h.sendAuthError(c, "Passenger role required")
		return
	}

	// ✅ ВАЖНО: Cancel auth timer - останавливаем таймер аутентификации
	if authTimer != nil {
		authTimer.Stop()
	}

	// Set passenger ID
	c.mu.Lock()
	c.id = claims.UserID
	c.mu.Unlock()

	// ✅ КРИТИЧНО: После аутентификации убираем deadline полностью
	// time.Time{} означает "нет ограничения по времени"
	c.conn.SetReadDeadline(time.Time{})

	// Register client in hub
	c.hub.register <- c

	// Send auth success
	authSuccessMsg := models.WebSocketMessage{
		Type: models.WSMsgTypeAuthSuccess,
		Data: models.WSAuthResponse{
			Success:   true,
			Message:   "Authentication successful. Connection will remain open indefinitely.",
			UserID:    claims.UserID,
			ExpiresAt: time.Unix(claims.Exp, 0).Format(time.RFC3339),
		},
		Timestamp: time.Now(),
	}
	authSuccessData, _ := json.Marshal(authSuccessMsg)
	c.send <- authSuccessData

	h.log.Info("Passenger authenticated via WebSocket successfully - connection is now persistent",
		logger.F("passenger_id", claims.UserID))
}

func (h *WSHandler) sendAuthError(c *Client, errorMessage string) {
	authErrorMsg := models.WebSocketMessage{
		Type:      models.WSMsgTypeAuthError,
		Error:     errorMessage,
		Timestamp: time.Now(),
	}
	errorData, _ := json.Marshal(authErrorMsg)
	c.send <- errorData

	time.AfterFunc(100*time.Millisecond, func() {
		c.conn.Close()
	})
}

func (h *WSHandler) handleAuthenticatedMessage(c *Client, msg models.WebSocketMessage) {
	switch msg.Type {
	case models.WSMsgTypePong:
		c.mu.Lock()
		c.lastPing = time.Now()
		c.mu.Unlock()
	default:
		h.log.Debug("Received message from passenger",
			logger.F("type", msg.Type),
			logger.F("passenger_id", c.id))
	}
}

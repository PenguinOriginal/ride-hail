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
		return true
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

func (h *WSHandler) HandlePassengerConnection(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		h.log.Error("Failed to upgrade WebSocket connection", err)
		return
	}

	client := &Client{
		hub:      h.hub,
		conn:     conn,
		send:     make(chan []byte, 256),
		id:       "",
		lastPing: time.Now(),
	}

	welcomeMsg := models.WebSocketMessage{
		Type: models.WSMsgTypeConnected,
		Data: map[string]interface{}{
			"message": "WebSocket connection established. Please authenticate within 60 seconds.",
		},
		Timestamp: time.Now(),
	}
	data, _ := json.Marshal(welcomeMsg)

	// ИЗМЕНЕНИЕ: Безопасная отправка
	if err := client.Send(data); err != nil {
		// Если не смогли отправить приветствие, сразу закрываем
		client.Close()
		return
	}

	// Таймер аутентификации
	authTimer := time.AfterFunc(60*time.Second, func() { // Исправлено на 60 сек, было 24 часа в примере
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

			// ИЗМЕНЕНИЕ: Безопасная отправка вместо select
			_ = client.Send(timeoutData)

			time.AfterFunc(100*time.Millisecond, func() {
				client.Close() // Безопасное закрытие
			})
		}
	})

	go client.writePump()
	go h.readPumpWithAuth(client, authTimer)
}

func (h *WSHandler) readPumpWithAuth(c *Client, authTimer *time.Timer) {
	defer func() {
		if authTimer != nil {
			authTimer.Stop()
		}

		c.mu.Lock()
		authenticated := c.id != ""
		c.mu.Unlock()

		if authenticated {
			// Мы не пишем напрямую в канал, а используем unregister
			// В Hub.Run обработка безопасна, так как это чтение, но
			// для полной надежности лучше просто закрыть клиента.
			// Hub сам удалит его при неудачной отправке broadcast или ping.
			// Но для порядка пробуем отправить в unregister (это безопасно если Hub жив)
			select {
			case c.hub.unregister <- c:
			default:
			}
		}
		c.Close() // Безопасное закрытие ресурсов
	}()

	c.conn.SetReadLimit(512 * 1024)

	c.conn.SetReadDeadline(time.Now().Add(70 * time.Second))

	c.conn.SetPongHandler(func(string) error {
		c.mu.Lock()
		authenticated := c.id != ""
		c.mu.Unlock()

		if authenticated {
			c.conn.SetReadDeadline(time.Time{})
		} else {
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

		if !authenticated {
			if wsMsg.Type == models.WSMsgTypeAuth {
				h.handleAuthentication(c, wsMsg, authTimer)
			} else {
				errorMsg := models.WebSocketMessage{
					Type:      models.WSMsgTypeAuthError,
					Error:     "Must authenticate first",
					Timestamp: time.Now(),
				}
				errorData, _ := json.Marshal(errorMsg)
				// ИЗМЕНЕНИЕ: Безопасная отправка
				c.Send(errorData)
			}
		} else {
			h.handleAuthenticatedMessage(c, wsMsg)
		}
	}
}

func (h *WSHandler) handleAuthentication(c *Client, msg models.WebSocketMessage, authTimer *time.Timer) {
	h.log.Info("Attempting to authenticate passenger via WebSocket")

	tokenValue := msg.Token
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

	token := strings.TrimPrefix(tokenValue, "Bearer ")
	token = strings.TrimSpace(token)

	claims, err := h.jwtService.ValidateToken(token)
	if err != nil {
		h.log.Error("Failed to validate WebSocket token", err)
		h.sendAuthError(c, "Invalid or expired token")
		return
	}

	if claims.Role != "PASSENGER" {
		h.log.Error("User is not a passenger", nil, logger.F("role", claims.Role))
		h.sendAuthError(c, "Passenger role required")
		return
	}

	if authTimer != nil {
		authTimer.Stop()
	}

	c.mu.Lock()
	c.id = claims.UserID
	c.mu.Unlock()

	c.conn.SetReadDeadline(time.Time{})

	// ИЗМЕНЕНИЕ: Используем безопасный Register вместо прямой записи в канал
	if err := c.hub.Register(c); err != nil {
		h.log.Error("Failed to register authenticated client", err)
		h.sendAuthError(c, "Server shutting down")
		return
	}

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

	// ИЗМЕНЕНИЕ: Безопасная отправка
	c.Send(authSuccessData)

	h.log.Info("Passenger authenticated via WebSocket successfully",
		logger.F("passenger_id", claims.UserID))
}

func (h *WSHandler) sendAuthError(c *Client, errorMessage string) {
	authErrorMsg := models.WebSocketMessage{
		Type:      models.WSMsgTypeAuthError,
		Error:     errorMessage,
		Timestamp: time.Now(),
	}
	errorData, _ := json.Marshal(authErrorMsg)

	// ИЗМЕНЕНИЕ: Безопасная отправка
	c.Send(errorData)

	time.AfterFunc(100*time.Millisecond, func() {
		c.Close() // Безопасное закрытие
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

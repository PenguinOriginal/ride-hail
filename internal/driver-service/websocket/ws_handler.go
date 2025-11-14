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

type RideMatchingService interface {
	HandleDriverResponse(offerID string, response *models.DriverResponse) error
}

type WSHandler struct {
	hub                 *Hub
	log                 *logger.Logger
	jwtService          *auth.JWTService
	rideMatchingService RideMatchingService
}

func NewWSHandler(
	hub *Hub,
	log *logger.Logger,
	jwtService *auth.JWTService,
	rideMatchingService RideMatchingService,
) *WSHandler {
	return &WSHandler{
		hub:                 hub,
		log:                 log.WithAction("ws_handler"),
		jwtService:          jwtService,
		rideMatchingService: rideMatchingService,
	}
}

func (h *WSHandler) HandleDriverConnection(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		h.log.Error("Failed to upgrade WebSocket connection", err)
		return
	}

	driverConn := &DriverConnection{
		Conn:            conn,
		Send:            make(chan []byte, 256),
		Hub:             h.hub,
		LastPing:        time.Now(),
		IsAuthenticated: false,
	}

	// Таймер аутентификации на 60 секунд
	driverConn.AuthTimer = time.AfterFunc(24*time.Hour, func() {
		driverConn.mu.Lock()
		authenticated := driverConn.IsAuthenticated
		driverConn.mu.Unlock()

		if !authenticated {
			h.log.Info("WebSocket connection timeout - no authentication received")
			authTimeoutMsg := models.WebSocketMessage{
				Type:      models.WSMsgTypeAuthError,
				Error:     "Authentication timeout - must authenticate within 60 seconds",
				Timestamp: time.Now(),
			}
			timeoutData, _ := json.Marshal(authTimeoutMsg)

			select {
			case driverConn.Send <- timeoutData:
			default:
			}

			time.AfterFunc(100*time.Millisecond, func() {
				conn.Close()
			})
		}
	})

	welcomeMsg := models.WebSocketMessage{
		Type: models.WSMsgTypeConnected,
		Data: map[string]string{
			"message": "WebSocket connection established. Please authenticate within 60 seconds.",
		},
		Timestamp: time.Now(),
	}
	welcomeData, _ := json.Marshal(welcomeMsg)
	driverConn.Send <- welcomeData

	go driverConn.writePump()
	go h.readPumpWithAuth(driverConn)
}

func (h *WSHandler) readPumpWithAuth(c *DriverConnection) {
	defer func() {
		if c.AuthTimer != nil {
			c.AuthTimer.Stop()
		}

		c.mu.Lock()
		authenticated := c.IsAuthenticated
		c.mu.Unlock()

		if authenticated {
			c.Hub.unregister <- c
		}
		c.Conn.Close()
	}()

	c.Conn.SetReadLimit(512 * 1024) // 512KB

	// Устанавливаем начальный deadline ТОЛЬКО для неаутентифицированных драйверов
	c.Conn.SetReadDeadline(time.Now().Add(70 * time.Second))

	c.Conn.SetPongHandler(func(string) error {
		c.mu.Lock()
		authenticated := c.IsAuthenticated
		c.mu.Unlock()

		if authenticated {
			// ✅ Для аутентифицированных драйверов - БЕЗ deadline (time.Time{} = нет ограничения)
			c.Conn.SetReadDeadline(time.Time{})
		} else {
			// Для неаутентифицированных - короткий deadline
			c.Conn.SetReadDeadline(time.Now().Add(70 * time.Second))
		}

		c.mu.Lock()
		c.LastPing = time.Now()
		c.mu.Unlock()
		return nil
	})

	for {
		_, message, err := c.Conn.ReadMessage()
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

		switch wsMsg.Type {
		case models.WSMsgTypeAuth:
			h.handleAuthentication(c, wsMsg)
		case models.WSMsgTypePong:
			c.mu.Lock()
			c.LastPing = time.Now()
			c.mu.Unlock()
		default:
			c.mu.Lock()
			authenticated := c.IsAuthenticated
			c.mu.Unlock()

			if !authenticated {
				errorMsg := models.WebSocketMessage{
					Type:      models.WSMsgTypeAuthError,
					Error:     "Must authenticate first",
					Timestamp: time.Now(),
				}
				errorData, _ := json.Marshal(errorMsg)
				c.Send <- errorData
				continue
			}
			h.handleAuthenticatedMessage(c, wsMsg)
		}
	}
}

func (h *WSHandler) handleAuthentication(c *DriverConnection, msg models.WebSocketMessage) {
	h.log.Info("Attempting to authenticate driver via WebSocket")

	// Parse auth data
	authData, ok := msg.Data.(map[string]interface{})
	if !ok {
		h.log.Error("Invalid authentication data format", nil)
		h.sendAuthError(c, "Invalid authentication data format")
		return
	}

	tokenValue, ok := authData["token"].(string)
	if !ok || tokenValue == "" {
		h.log.Error("Token is missing or not a string", nil)
		h.sendAuthError(c, "Token is required")
		return
	}

	// Удаляем префикс "Bearer " если он есть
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

	// Check if user is a driver
	if claims.Role != "DRIVER" {
		h.log.Error("User is not a driver", nil, logger.F("role", claims.Role))
		h.sendAuthError(c, "Driver role required")
		return
	}

	// ✅ ВАЖНО: Cancel auth timer - останавливаем таймер аутентификации
	if c.AuthTimer != nil {
		c.AuthTimer.Stop()
	}

	// Set authentication info
	c.mu.Lock()
	c.IsAuthenticated = true
	c.DriverID = claims.DriverID
	c.UserID = claims.UserID
	c.mu.Unlock()

	// ✅ КРИТИЧНО: После аутентификации убираем deadline полностью
	// time.Time{} означает "нет ограничения по времени"
	c.Conn.SetReadDeadline(time.Time{})

	// Register driver in hub
	c.Hub.register <- c

	// Send auth success
	authSuccessMsg := models.WebSocketMessage{
		Type: models.WSMsgTypeAuthSuccess,
		Data: models.WSAuthResponse{
			Success:   true,
			Message:   "Authentication successful. Connection will remain open indefinitely.",
			DriverID:  claims.DriverID,
			UserID:    claims.UserID,
			ExpiresAt: time.Unix(claims.Exp, 0).Format(time.RFC3339),
		},
		Timestamp: time.Now(),
	}
	authSuccessData, _ := json.Marshal(authSuccessMsg)
	c.Send <- authSuccessData

	h.log.Info("Driver authenticated via WebSocket successfully - connection is now persistent",
		logger.F("driver_id", claims.DriverID),
		logger.F("user_id", claims.UserID))
}

func (h *WSHandler) sendAuthError(c *DriverConnection, errorMessage string) {
	authErrorMsg := models.WebSocketMessage{
		Type:      models.WSMsgTypeAuthError,
		Error:     errorMessage,
		Timestamp: time.Now(),
	}
	errorData, _ := json.Marshal(authErrorMsg)
	c.Send <- errorData

	time.AfterFunc(100*time.Millisecond, func() {
		c.Conn.Close()
	})
}

func (h *WSHandler) handleAuthenticatedMessage(c *DriverConnection, msg models.WebSocketMessage) {
	switch msg.Type {
	case "ride_response":
		h.handleRideResponse(c, msg)
	case models.WSMsgTypeLocationUpdate:
		h.log.Debug("Received location update via WebSocket", logger.F("driver_id", c.DriverID))
	case models.WSMsgTypeStatusUpdate:
		h.log.Debug("Received status update via WebSocket", logger.F("driver_id", c.DriverID))
	default:
		h.log.Debug("Received unknown message type",
			logger.F("type", msg.Type),
			logger.F("driver_id", c.DriverID))
	}
}

func (h *WSHandler) handleRideResponse(c *DriverConnection, msg models.WebSocketMessage) {
	h.log.Info("Received ride response from driver", logger.F("driver_id", c.DriverID))

	responseData, err := json.Marshal(msg.Data)
	if err != nil {
		h.log.Error("Failed to marshal ride response data", err)
		h.sendError(c, "Invalid response data format")
		return
	}

	var rideResponse models.RideResponse
	if err := json.Unmarshal(responseData, &rideResponse); err != nil {
		h.log.Error("Failed to unmarshal ride response", err)
		h.sendError(c, "Invalid response format")
		return
	}

	if rideResponse.OfferID == "" {
		h.sendError(c, "offer_id is required")
		return
	}

	if rideResponse.RideID == "" {
		h.sendError(c, "ride_id is required")
		return
	}

	if rideResponse.Accepted {
		if rideResponse.CurrentLocation.Latitude == 0 || rideResponse.CurrentLocation.Longitude == 0 {
			h.sendError(c, "current_location is required when accepting ride")
			return
		}
	}

	h.log.Info("Processing ride response",
		logger.F("driver_id", c.DriverID),
		logger.F("offer_id", rideResponse.OfferID),
		logger.F("ride_id", rideResponse.RideID),
		logger.F("accepted", rideResponse.Accepted))

	driverResponse := &models.DriverResponse{
		DriverID:  c.DriverID,
		Accepted:  rideResponse.Accepted,
		Location:  rideResponse.CurrentLocation,
		Timestamp: time.Now(),
	}

	if err := h.rideMatchingService.HandleDriverResponse(rideResponse.OfferID, driverResponse); err != nil {
		h.log.Error("Failed to handle driver response", err,
			logger.F("offer_id", rideResponse.OfferID),
			logger.F("driver_id", c.DriverID))
		h.sendError(c, "Failed to process your response. Offer may have expired.")
		return
	}

	confirmationMsg := models.WebSocketMessage{
		Type: "response_received",
		Data: map[string]interface{}{
			"offer_id": rideResponse.OfferID,
			"ride_id":  rideResponse.RideID,
			"message":  "Your response has been received",
		},
		Timestamp: time.Now(),
	}
	confirmationData, _ := json.Marshal(confirmationMsg)
	c.Send <- confirmationData

	h.log.Info("Driver response processed successfully",
		logger.F("driver_id", c.DriverID),
		logger.F("offer_id", rideResponse.OfferID))
}

func (h *WSHandler) sendError(c *DriverConnection, errorMessage string) {
	errorMsg := models.WebSocketMessage{
		Type:      models.WSMsgTypeError,
		Error:     errorMessage,
		Timestamp: time.Now(),
	}
	errorData, _ := json.Marshal(errorMsg)
	c.Send <- errorData
}

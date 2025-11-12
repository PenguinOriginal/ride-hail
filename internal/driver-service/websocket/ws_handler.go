package websocket

import (
	"encoding/json"
	"net/http"
	"ride-hail/internal/auth"
	"ride-hail/internal/logger"
	"ride-hail/internal/models"
	"time"

	"github.com/gorilla/websocket"
)

// RideMatchingService интерфейс для обработки ответов водителей
type RideMatchingService interface {
	HandleDriverResponse(offerID string, response *models.DriverResponse) error
}

type WSHandler struct {
	hub                 *Hub
	log                 *logger.Logger
	jwtService          *auth.JWTService
	rideMatchingService RideMatchingService // Для обработки ответов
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
	// Upgrade connection to WebSocket
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		h.log.Error("Failed to upgrade WebSocket connection", err)
		return
	}

	// Create unauthenticated connection
	driverConn := &DriverConnection{
		Conn:            conn,
		Send:            make(chan []byte, 256),
		Hub:             h.hub,
		LastPing:        time.Now(),
		IsAuthenticated: false,
	}

	// Set 5-second authentication timeout
	driverConn.AuthTimer = time.AfterFunc(5*time.Second, func() {
		if !driverConn.IsAuthenticated {
			h.log.Info("WebSocket connection timeout - no authentication received")
			authTimeoutMsg := models.WebSocketMessage{
				Type:      models.WSMsgTypeAuthError,
				Error:     "Authentication timeout - must authenticate within 5 seconds",
				Timestamp: time.Now(),
			}
			timeoutData, _ := json.Marshal(authTimeoutMsg)
			driverConn.Send <- timeoutData

			// Close connection after a brief delay
			time.AfterFunc(100*time.Millisecond, func() {
				conn.Close()
			})
		}
	})

	// Send initial connection message
	welcomeMsg := models.WebSocketMessage{
		Type: models.WSMsgTypeConnected,
		Data: map[string]string{
			"message": "WebSocket connection established. Please authenticate within 5 seconds.",
		},
		Timestamp: time.Now(),
	}
	welcomeData, _ := json.Marshal(welcomeMsg)
	driverConn.Send <- welcomeData

	// Start connection handlers
	go driverConn.writePump()
	go h.readPumpWithAuth(driverConn)
}

// readPumpWithAuth handles WebSocket messages including authentication
func (h *WSHandler) readPumpWithAuth(c *DriverConnection) {
	defer func() {
		if c.AuthTimer != nil {
			c.AuthTimer.Stop()
		}
		if c.IsAuthenticated {
			c.Hub.unregister <- c
		}
		c.Conn.Close()
	}()

	c.Conn.SetReadLimit(512)
	c.Conn.SetReadDeadline(time.Now().Add(60 * time.Second))
	c.Conn.SetPongHandler(func(string) error {
		c.Conn.SetReadDeadline(time.Now().Add(60 * time.Second))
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

		// Parse message
		var wsMsg models.WebSocketMessage
		if err := json.Unmarshal(message, &wsMsg); err != nil {
			h.log.Error("Failed to unmarshal WebSocket message", err)
			continue
		}

		// Handle different message types
		switch wsMsg.Type {
		case models.WSMsgTypeAuth:
			h.handleAuthentication(c, wsMsg)
		case models.WSMsgTypePong:
			// Handle pong response
			c.mu.Lock()
			c.LastPing = time.Now()
			c.mu.Unlock()
		default:
			if !c.IsAuthenticated {
				// Send error if not authenticated
				errorMsg := models.WebSocketMessage{
					Type:      models.WSMsgTypeAuthError,
					Error:     "Must authenticate first",
					Timestamp: time.Now(),
				}
				errorData, _ := json.Marshal(errorMsg)
				c.Send <- errorData
				continue
			}
			// Handle authenticated messages here
			h.handleAuthenticatedMessage(c, wsMsg)
		}
	}
}

// handleAuthentication processes authentication messages
func (h *WSHandler) handleAuthentication(c *DriverConnection, msg models.WebSocketMessage) {
	// Parse auth data
	authData, ok := msg.Data.(map[string]interface{})
	if !ok {
		h.sendAuthError(c, "Invalid authentication data format")
		return
	}

	token, ok := authData["token"].(string)
	if !ok || token == "" {
		h.sendAuthError(c, "Token is required")
		return
	}

	// Validate token
	claims, err := h.jwtService.ValidateToken(token)
	if err != nil {
		h.log.Error("Failed to validate WebSocket token", err)
		h.sendAuthError(c, "Invalid or expired token")
		return
	}

	// Check if user is a driver
	if claims.Role != "DRIVER" {
		h.sendAuthError(c, "Driver role required")
		return
	}

	// Cancel auth timer
	if c.AuthTimer != nil {
		c.AuthTimer.Stop()
	}

	// Set authentication info
	c.mu.Lock()
	c.IsAuthenticated = true
	c.DriverID = claims.DriverID
	c.UserID = claims.UserID
	c.mu.Unlock()

	// Register driver in hub
	c.Hub.register <- c

	// Send auth success
	authSuccessMsg := models.WebSocketMessage{
		Type: models.WSMsgTypeAuthSuccess,
		Data: models.WSAuthResponse{
			Success:   true,
			Message:   "Authentication successful",
			DriverID:  claims.DriverID,
			UserID:    claims.UserID,
			ExpiresAt: time.Unix(claims.Exp, 0).Format(time.RFC3339),
		},
		Timestamp: time.Now(),
	}
	authSuccessData, _ := json.Marshal(authSuccessMsg)
	c.Send <- authSuccessData

	h.log.Info("Driver authenticated via WebSocket",
		logger.F("driver_id", claims.DriverID),
		logger.F("user_id", claims.UserID))
}

// sendAuthError sends authentication error message
func (h *WSHandler) sendAuthError(c *DriverConnection, errorMessage string) {
	authErrorMsg := models.WebSocketMessage{
		Type:      models.WSMsgTypeAuthError,
		Error:     errorMessage,
		Timestamp: time.Now(),
	}
	errorData, _ := json.Marshal(authErrorMsg)
	c.Send <- errorData

	// Close connection after a brief delay
	time.AfterFunc(100*time.Millisecond, func() {
		c.Conn.Close()
	})
}

// handleAuthenticatedMessage handles messages from authenticated drivers
func (h *WSHandler) handleAuthenticatedMessage(c *DriverConnection, msg models.WebSocketMessage) {
	switch msg.Type {
	case "ride_response":
		h.handleRideResponse(c, msg)
	case models.WSMsgTypeLocationUpdate:
		// Handle location updates via WebSocket
		h.log.Debug("Received location update via WebSocket", logger.F("driver_id", c.DriverID))
		// Process location update if needed
	case models.WSMsgTypeStatusUpdate:
		// Handle status updates
		h.log.Debug("Received status update via WebSocket", logger.F("driver_id", c.DriverID))
	default:
		h.log.Debug("Received unknown message type",
			logger.F("type", msg.Type),
			logger.F("driver_id", c.DriverID))
	}
}

// handleRideResponse обрабатывает ответ водителя на ride offer
func (h *WSHandler) handleRideResponse(c *DriverConnection, msg models.WebSocketMessage) {
	h.log.Info("Received ride response from driver", logger.F("driver_id", c.DriverID))

	// Parse ride response from msg.Data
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

	// Validate response
	if rideResponse.OfferID == "" {
		h.sendError(c, "offer_id is required")
		return
	}

	if rideResponse.RideID == "" {
		h.sendError(c, "ride_id is required")
		return
	}

	// Если водитель принял, проверяем локацию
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

	// Создаём внутреннюю структуру для передачи в RideMatchingService
	driverResponse := &models.DriverResponse{
		DriverID:  c.DriverID,
		Accepted:  rideResponse.Accepted,
		Location:  rideResponse.CurrentLocation,
		Timestamp: time.Now(),
	}

	// Передаём в RideMatchingService для обработки
	if err := h.rideMatchingService.HandleDriverResponse(rideResponse.OfferID, driverResponse); err != nil {
		h.log.Error("Failed to handle driver response", err,
			logger.F("offer_id", rideResponse.OfferID),
			logger.F("driver_id", c.DriverID))
		h.sendError(c, "Failed to process your response. Offer may have expired.")
		return
	}

	// Отправляем подтверждение водителю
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

// sendError отправляет сообщение об ошибке водителю
func (h *WSHandler) sendError(c *DriverConnection, errorMessage string) {
	errorMsg := models.WebSocketMessage{
		Type:      models.WSMsgTypeError,
		Error:     errorMessage,
		Timestamp: time.Now(),
	}
	errorData, _ := json.Marshal(errorMsg)
	c.Send <- errorData
}

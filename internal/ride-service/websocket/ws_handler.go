package websocket

import (
	"encoding/json"
	"net/http"
	"ride-hail/internal/auth"
	"ride-hail/internal/logger"
	"time"
)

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
func (h *WSHandler) HandlePassengerConnection(w http.ResponseWriter, r *http.Request) {
	// Extract token from query parameter
	token := r.URL.Query().Get("token")
	if token == "" {
		h.log.Error("Missing token in WebSocket connection", nil)
		http.Error(w, "token required", http.StatusUnauthorized)
		return
	}

	// Validate JWT token
	claims, err := h.jwtService.ValidateToken(token)
	if err != nil {
		h.log.Error("Invalid token in WebSocket connection", err)
		http.Error(w, "invalid token", http.StatusUnauthorized)
		return
	}

	// Check if user has PASSENGER role
	if claims.Role != "PASSENGER" {
		h.log.Error("Non-passenger attempting WebSocket connection", nil,
			logger.F("role", claims.Role),
			logger.F("user_id", claims.UserID))
		http.Error(w, "passenger role required", http.StatusForbidden)
		return
	}

	// Upgrade HTTP connection to WebSocket
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		h.log.Error("Failed to upgrade WebSocket connection", err)
		return
	}

	passengerID := claims.UserID

	h.log.Info("Passenger WebSocket connection established",
		logger.F("passenger_id", passengerID))

	// Create new WebSocket client
	client := &Client{
		hub:  h.hub,
		conn: conn,
		send: make(chan []byte, 256),
		id:   passengerID,
	}

	// Register client with hub
	client.hub.register <- client

	// Send welcome message
	welcomeMsg := map[string]interface{}{
		"type":         "connected",
		"message":      "Connected to Ride Service",
		"passenger_id": passengerID,
		"timestamp":    time.Now(),
	}
	data, _ := json.Marshal(welcomeMsg)
	client.send <- data

	// Start client read and write pumps
	go client.writePump()
	go client.readPump()
}

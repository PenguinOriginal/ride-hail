package router

import (
	"net/http"

	"ride-hail/internal/ride-service/api"
	"ride-hail/internal/ride-service/websocket"
)

// NewRouter creates a new router with all API handlers
func NewRouter(rideAPI *api.RideAPI, wsHandler *websocket.WSHandler) http.Handler {
	mux := http.NewServeMux()

	// Health check endpoint
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"status": "ok", "service": "ride-service"}`))
	})

	// WebSocket endpoint for passengers
	// Authentication happens AFTER connection via WebSocket message
	// Connection: ws://{host}/ws/passengers
	// Then send: {"type": "auth", "data": {"token": "Bearer {passenger_token}"}}
	mux.HandleFunc("GET /ws/passengers", wsHandler.HandlePassengerConnection)

	// Ride service endpoints
	mux.Handle("/rides", rideAPI)  // POST /rides - create ride
	mux.Handle("/rides/", rideAPI) // GET /rides/{id} - get ride status
	// POST /rides/{id}/cancel - cancel ride
	return mux
}

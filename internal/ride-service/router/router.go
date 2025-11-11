package router

import (
	"net/http"
	"ride-hail/internal/ride-service/api"
)

// NewRouter creates a new router with all API handlers
func NewRouter(rideAPI *api.RideAPI) http.Handler {
	mux := http.NewServeMux()

	// Health check endpoint
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"status": "ok", "service": "ride-service"}`))
	})

	// Passenger registration and login
	mux.HandleFunc("POST /passengers/register", rideAPI.RegisterPassengerHandler)
	mux.HandleFunc("POST /passengers/login", rideAPI.LoginPassengerHandler)

	// Ride service endpoints
	mux.Handle("/rides", rideAPI)  // POST /rides - create ride
	mux.Handle("/rides/", rideAPI) // GET /rides/{id} - get ride status
	// POST /rides/{id}/cancel - cancel ride
	return mux
}

package router

import (
	"net/http"
	"ride-hail/internal/ride-service/api"
)

// NewRouter creates a new router with all API handlers
func NewRouter(rideAPI *api.RideAPI) http.Handler {
	mux := http.NewServeMux()

	// Ride service endpoints
	mux.Handle("/rides", rideAPI)  // POST /rides - create ride
	mux.Handle("/rides/", rideAPI) // GET /rides/{id} - get ride status
	// POST /rides/{id}/cancel - cancel ride
	return mux
}

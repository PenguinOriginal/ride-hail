package api

import (
	"encoding/json"
	"net/http"
	"strings"

	"ride-hail/internal/models"
)

type RideAPI struct {
	service RideService
}

type RideService interface {
	CreateRide(ride *models.RideRequest) (*models.Ride, error)
	CancelRide(rideID string, reason string) error
	GetRideStatus(rideID string) (*models.Ride, error)
}

func NewRideAPI(service RideService) *RideAPI {
	return &RideAPI{
		service: service,
	}
}

// ServeHTTP implements the http.Handler interface
func (api *RideAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.Method == "POST" && r.URL.Path == "/rides":
		api.CreateRide(w, r)
	case r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/cancel"):
		api.CancelRide(w, r)
	case r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/rides/"):
		api.GetRideStatus(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (api *RideAPI) CreateRide(w http.ResponseWriter, r *http.Request) {
	var rideRequest models.RideRequest
	if err := json.NewDecoder(r.Body).Decode(&rideRequest); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	ride, err := api.service.CreateRide(&rideRequest)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(ride)
}

func (api *RideAPI) CancelRide(w http.ResponseWriter, r *http.Request) {
	// Extract ride_id from URL path
	parts := strings.Split(r.URL.Path, "/")
	if len(parts) < 3 {
		http.Error(w, "Invalid URL", http.StatusBadRequest)
		return
	}
	rideID := parts[2]

	var cancelRequest struct {
		Reason string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&cancelRequest); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	if err := api.service.CancelRide(rideID, cancelRequest.Reason); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{
		"message": "Ride cancelled successfully",
	})
}

func (api *RideAPI) GetRideStatus(w http.ResponseWriter, r *http.Request) {
	// Extract ride_id from URL path
	parts := strings.Split(r.URL.Path, "/")
	if len(parts) < 3 {
		http.Error(w, "Invalid URL", http.StatusBadRequest)
		return
	}
	rideID := parts[2]

	ride, err := api.service.GetRideStatus(rideID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(ride)
}

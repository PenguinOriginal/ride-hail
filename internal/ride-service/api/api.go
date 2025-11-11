package api

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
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
	case r.Method == "POST" && r.URL.Path == "/passengers/register":
		api.RegisterPassengerHandler(w, r)
	case r.Method == "POST" && r.URL.Path == "/passengers/login":
		api.LoginPassengerHandler(w, r)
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

// RegisterPassengerRequest represents passenger registration request
type RegisterPassengerRequest struct {
	Email     string `json:"email" validate:"required,email"`
	Password  string `json:"password" validate:"required,min=6"`
	FirstName string `json:"first_name" validate:"required"`
	LastName  string `json:"last_name" validate:"required"`
	Phone     string `json:"phone"`
}

// RegisterPassengerResponse represents passenger registration response
type RegisterPassengerResponse struct {
	PassengerID string `json:"passenger_id"`
	Email       string `json:"email"`
	FirstName   string `json:"first_name"`
	LastName    string `json:"last_name"`
	Status      string `json:"status"`
	Message     string `json:"message"`
}

// LoginPassengerRequest represents passenger login request
type LoginPassengerRequest struct {
	Email    string `json:"email" validate:"required,email"`
	Password string `json:"password" validate:"required"`
}

// LoginPassengerResponse represents passenger login response
type LoginPassengerResponse struct {
	Token       string `json:"token"`
	UserID      string `json:"user_id"`
	PassengerID string `json:"passenger_id"`
	Email       string `json:"email"`
	ExpiresIn   int    `json:"expires_in"`
}

// RegisterPassengerHandler handles passenger registration
func (a *RideAPI) RegisterPassengerHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req RegisterPassengerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	// Generate proper UUID v4
	b := make([]byte, 16)
	_, err := rand.Read(b)
	if err != nil {
		http.Error(w, "Failed to generate passenger ID", http.StatusInternalServerError)
		return
	}

	// Set version (4) and variant bits
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80

	passengerID := fmt.Sprintf("%02x%02x%02x%02x-%02x%02x-%02x%02x-%02x%02x-%02x%02x%02x%02x%02x%02x",
		b[0], b[1], b[2], b[3],
		b[4], b[5],
		b[6], b[7],
		b[8], b[9],
		b[10], b[11], b[12], b[13], b[14], b[15])

	response := RegisterPassengerResponse{
		PassengerID: passengerID,
		Email:       req.Email,
		FirstName:   req.FirstName,
		LastName:    req.LastName,
		Status:      "ACTIVE",
		Message:     "Passenger successfully registered",
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(response)
}

// LoginPassengerHandler handles passenger login
func (a *RideAPI) LoginPassengerHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req LoginPassengerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	// For demo purposes, accept any email/password combination
	// In production, verify against database
	passengerID := fmt.Sprintf("passenger-%s", strings.Split(req.Email, "@")[0])

	// Create a simple JWT token (simplified for demo)
	b := make([]byte, 16)
	rand.Read(b)
	token := fmt.Sprintf("passenger-token-%x", b)

	response := LoginPassengerResponse{
		Token:       token,
		UserID:      passengerID,
		PassengerID: passengerID,
		Email:       req.Email,
		ExpiresIn:   86400, // 24 hours
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

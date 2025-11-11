package driver

import (
	"encoding/json"
	"fmt"
	"net/http"
	service "ride-hail/internal/driver-service/service"
	utils "ride-hail/internal/driver-service/utils"
	"ride-hail/internal/logger"
	"ride-hail/internal/models"
	"strings"
	"time"
)

type DriverApi struct {
	service service.DriverServiceInterface
	log     *logger.Logger
}

func NewDriverApi(service service.DriverServiceInterface, log *logger.Logger) *DriverApi {
	return &DriverApi{
		service: service,
		log:     log,
	}
}

func (h *DriverApi) respond(w http.ResponseWriter, r *http.Request, data interface{}, status int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if data != nil {
		if err := json.NewEncoder(w).Encode(data); err != nil {
			h.log.Error("Failed to encode response", err)
		}
	}
}

func (h *DriverApi) errorResponse(w http.ResponseWriter, r *http.Request, err error, status int) {
	h.log.Error("API error", err, logger.F("status", status))

	h.respond(w, r, map[string]string{"error": err.Error()}, status)
}

type LocationUpdateRequest struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	Accuracy  float64 `json:"accuracy"`
}

func (h *DriverApi) UpdateLocationHandler(w http.ResponseWriter, r *http.Request) {
	// Extract driver_id from URL path (assumes router will handle path parsing)
	driverId := r.PathValue("driver_id")
	if driverId == "" {
		h.errorResponse(w, r, fmt.Errorf("driver_id is required"), http.StatusBadRequest)
		return
	}

	var req LocationUpdateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.errorResponse(w, r, err, http.StatusBadRequest)
		return
	}

	if err := h.service.UpdateDriverLocation(r.Context(), driverId, req.Latitude, req.Longitude, req.Accuracy); err != nil {
		if strings.Contains(err.Error(), "rate limit exceeded") {
			h.errorResponse(w, r, err, http.StatusTooManyRequests)
			return
		}
		if strings.Contains(err.Error(), "invalid") || strings.Contains(err.Error(), "offline") {
			h.errorResponse(w, r, err, http.StatusBadRequest)
			return
		}
		h.errorResponse(w, r, err, http.StatusInternalServerError)
		return
	}

	h.respond(w, r, map[string]string{"status": "location updated"}, http.StatusOK)
}

type StatusUpdateRequest struct {
	Status models.DriverStatus `json:"status"`
}

func (h *DriverApi) UpdateStatusHandler(w http.ResponseWriter, r *http.Request) {
	// Extract driver_id from URL path
	driverId := r.PathValue("driver_id")
	if driverId == "" {
		h.errorResponse(w, r, fmt.Errorf("driver_id is required"), http.StatusBadRequest)
		return
	}

	var req StatusUpdateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.errorResponse(w, r, err, http.StatusBadRequest)
		return
	}

	if err := h.service.UpdateDriverStatus(r.Context(), driverId, req.Status); err != nil {
		if strings.Contains(err.Error(), "invalid") || strings.Contains(err.Error(), "not found") || strings.Contains(err.Error(), "must be verified") {
			h.errorResponse(w, r, err, http.StatusBadRequest)
			return
		}
		h.errorResponse(w, r, err, http.StatusInternalServerError)
		return
	}

	h.respond(w, r, map[string]string{
		"driver_id":  driverId,
		"new_status": string(req.Status),
	}, http.StatusOK)
}

// GoOnlineHandler handles POST /drivers/{driver_id}/online
func (h *DriverApi) GoOnlineHandler(w http.ResponseWriter, r *http.Request) {
	driverId := r.PathValue("driver_id")
	if driverId == "" {
		h.errorResponse(w, r, fmt.Errorf("driver_id is required"), http.StatusBadRequest)
		return
	}

	// Start driver session (automatically sets status to AVAILABLE)
	session, err := h.service.StartDriverSession(r.Context(), driverId)
	if err != nil {
		if strings.Contains(err.Error(), "invalid") || strings.Contains(err.Error(), "not found") {
			h.errorResponse(w, r, err, http.StatusBadRequest)
			return
		}
		h.errorResponse(w, r, err, http.StatusInternalServerError)
		return
	}

	h.respond(w, r, map[string]interface{}{
		"status":     "AVAILABLE",
		"session_id": session.ID,
		"message":    "You are now online and ready to accept rides",
	}, http.StatusOK)
}

// GoOfflineHandler handles POST /drivers/{driver_id}/offline
func (h *DriverApi) GoOfflineHandler(w http.ResponseWriter, r *http.Request) {
	driverId := r.PathValue("driver_id")
	if driverId == "" {
		h.errorResponse(w, r, fmt.Errorf("driver_id is required"), http.StatusBadRequest)
		return
	}

	// Get session_id from request body or query param
	sessionId := r.URL.Query().Get("session_id")
	if sessionId == "" {
		h.errorResponse(w, r, fmt.Errorf("session_id is required"), http.StatusBadRequest)
		return
	}

	// End driver session (automatically sets status to OFFLINE)
	session, err := h.service.EndDriverSession(r.Context(), sessionId, driverId)
	if err != nil {
		if strings.Contains(err.Error(), "invalid") || strings.Contains(err.Error(), "not found") {
			h.errorResponse(w, r, err, http.StatusBadRequest)
			return
		}
		h.errorResponse(w, r, err, http.StatusInternalServerError)
		return
	}

	var durationHours float64
	if session.EndedAt != nil {
		durationHours = session.EndedAt.Sub(session.StartedAt).Hours()
	}

	h.respond(w, r, map[string]interface{}{
		"status":     "OFFLINE",
		"session_id": session.ID,
		"session_summary": map[string]interface{}{
			"duration_hours":  durationHours,
			"rides_completed": session.TotalRides,
			"earnings":        session.TotalEarnings,
		},
		"message": "You are now offline",
	}, http.StatusOK)
}

type StartRideRequest struct {
	RideID         string                `json:"ride_id"`
	DriverLocation LocationUpdateRequest `json:"driver_location"`
}

// StartRideHandler handles POST /drivers/{driver_id}/start
func (h *DriverApi) StartRideHandler(w http.ResponseWriter, r *http.Request) {
	driverId := r.PathValue("driver_id")
	if driverId == "" {
		h.errorResponse(w, r, fmt.Errorf("driver_id is required"), http.StatusBadRequest)
		return
	}

	var req StartRideRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.errorResponse(w, r, err, http.StatusBadRequest)
		return
	}

	// Update driver status to BUSY
	if err := h.service.UpdateDriverStatus(r.Context(), driverId, models.DriverStatusBusy); err != nil {
		h.errorResponse(w, r, err, http.StatusInternalServerError)
		return
	}

	// Update location if provided
	if req.DriverLocation.Latitude != 0 && req.DriverLocation.Longitude != 0 {
		if err := h.service.UpdateDriverLocation(r.Context(), driverId,
			req.DriverLocation.Latitude, req.DriverLocation.Longitude, req.DriverLocation.Accuracy); err != nil {
			h.log.Error("Failed to update location during ride start", err)
		}
	}

	h.respond(w, r, map[string]interface{}{
		"ride_id":    req.RideID,
		"status":     "BUSY",
		"started_at": time.Now(),
		"message":    "Ride started successfully",
	}, http.StatusOK)
}

type CompleteRideRequest struct {
	RideID            string                `json:"ride_id"`
	FinalLocation     LocationUpdateRequest `json:"final_location"`
	ActualDistanceKM  float64               `json:"actual_distance_km"`
	ActualDurationMin int                   `json:"actual_duration_minutes"`
}

// CompleteRideHandler handles POST /drivers/{driver_id}/complete
func (h *DriverApi) CompleteRideHandler(w http.ResponseWriter, r *http.Request) {
	driverId := r.PathValue("driver_id")
	if driverId == "" {
		h.errorResponse(w, r, fmt.Errorf("driver_id is required"), http.StatusBadRequest)
		return
	}

	var req CompleteRideRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.errorResponse(w, r, err, http.StatusBadRequest)
		return
	}

	// Update driver status back to AVAILABLE
	if err := h.service.UpdateDriverStatus(r.Context(), driverId, models.DriverStatusAvailable); err != nil {
		h.errorResponse(w, r, err, http.StatusInternalServerError)
		return
	}

	// Update final location
	if req.FinalLocation.Latitude != 0 && req.FinalLocation.Longitude != 0 {
		if err := h.service.UpdateDriverLocation(r.Context(), driverId,
			req.FinalLocation.Latitude, req.FinalLocation.Longitude, req.FinalLocation.Accuracy); err != nil {
			h.log.Error("Failed to update final location", err)
		}
	}

	// TODO: Calculate driver earnings based on ride fare
	driverEarnings := 1216.0 // Placeholder calculation

	h.respond(w, r, map[string]interface{}{
		"ride_id":         req.RideID,
		"status":          "AVAILABLE",
		"completed_at":    time.Now(),
		"driver_earnings": driverEarnings,
		"message":         "Ride completed successfully",
	}, http.StatusOK)
}

// LoginRequest структура для входа в систему
type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// LoginResponse структура ответа после успешного входа
type LoginResponse struct {
	Token     string `json:"token"`
	UserID    string `json:"user_id"`
	DriverID  string `json:"driver_id,omitempty"`
	Role      string `json:"role"`
	Email     string `json:"email"`
	ExpiresIn int64  `json:"expires_in"`
}

// LoginHandler обрабатывает вход в систему и выдает JWT токен
func (h *DriverApi) LoginHandler(w http.ResponseWriter, r *http.Request) {
	var req LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.errorResponse(w, r, err, http.StatusBadRequest)
		return
	}

	if err := utils.ValidateEmail(req.Email); err != nil {
		h.errorResponse(w, r, err, http.StatusBadRequest)
		return
	}

	// Здесь должна быть проверка пароля из базы данных
	// Пока что упрощенная версия - нужно будет добавить методы в service/repository
	user, driver, err := h.service.AuthenticateDriver(r.Context(), req.Email, req.Password)
	if err != nil {
		if strings.Contains(err.Error(), "invalid") || strings.Contains(err.Error(), "not found") {
			h.errorResponse(w, r, fmt.Errorf("invalid email or password"), http.StatusUnauthorized)
			return
		}
		h.errorResponse(w, r, err, http.StatusInternalServerError)
		return
	}

	// Генерируем JWT токен
	tokenString, expiresIn, err := h.service.GenerateDriverToken(user.ID, driver.ID, user.Email)
	if err != nil {
		h.errorResponse(w, r, fmt.Errorf("failed to generate token"), http.StatusInternalServerError)
		return
	}

	response := LoginResponse{
		Token:     tokenString,
		UserID:    user.ID,
		DriverID:  driver.ID,
		Role:      string(user.Role),
		Email:     user.Email,
		ExpiresIn: expiresIn,
	}

	h.respond(w, r, response, http.StatusOK)
}

// RideOfferResponse represents response to a ride offer
type RideOfferResponse struct {
	RideID   string `json:"ride_id"`
	Response string `json:"response"` // "ACCEPT" or "DECLINE"
	Reason   string `json:"reason,omitempty"`
}

// AcceptRideRequest represents request to accept a ride
type AcceptRideRequest struct {
	RideID           string  `json:"ride_id"`
	EstimatedArrival int     `json:"estimated_arrival_minutes"`
	CurrentLatitude  float64 `json:"current_latitude"`
	CurrentLongitude float64 `json:"current_longitude"`
}

// AcceptRideResponse represents response after accepting a ride
type AcceptRideResponse struct {
	RideID           string `json:"ride_id"`
	Status           string `json:"status"`
	Message          string `json:"message"`
	EstimatedArrival string `json:"estimated_arrival"`
}

// AcceptRideHandler handles ride acceptance by driver
func (h *DriverApi) AcceptRideHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		h.errorResponse(w, r, fmt.Errorf("method not allowed"), http.StatusMethodNotAllowed)
		return
	}

	// Extract driver ID from URL path
	driverID := strings.TrimPrefix(r.URL.Path, "/drivers/")
	driverID = strings.Split(driverID, "/")[0]

	var req AcceptRideRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.errorResponse(w, r, fmt.Errorf("invalid request body"), http.StatusBadRequest)
		return
	}

	// For demo purposes, simulate ride acceptance
	estimatedArrival := time.Now().Add(time.Duration(req.EstimatedArrival) * time.Minute)

	response := AcceptRideResponse{
		RideID:           req.RideID,
		Status:           "ACCEPTED",
		Message:          "Ride accepted successfully. Heading to pickup location.",
		EstimatedArrival: estimatedArrival.Format("2006-01-02T15:04:05Z"),
	}

	h.log.Info("Driver accepted ride",
		logger.F("driver_id", driverID),
		logger.F("ride_id", req.RideID),
		logger.F("estimated_arrival", req.EstimatedArrival),
	)

	h.respond(w, r, response, http.StatusOK)
}

// DeclineRideHandler handles ride decline by driver
func (h *DriverApi) DeclineRideHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		h.errorResponse(w, r, fmt.Errorf("method not allowed"), http.StatusMethodNotAllowed)
		return
	}

	// Extract driver ID from URL path
	driverID := strings.TrimPrefix(r.URL.Path, "/drivers/")
	driverID = strings.Split(driverID, "/")[0]

	var req RideOfferResponse
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.errorResponse(w, r, fmt.Errorf("invalid request body"), http.StatusBadRequest)
		return
	}

	response := map[string]interface{}{
		"ride_id": req.RideID,
		"status":  "DECLINED",
		"message": "Ride declined successfully",
		"reason":  req.Reason,
	}

	h.log.Info("Driver declined ride",
		logger.F("driver_id", driverID),
		logger.F("ride_id", req.RideID),
		logger.F("reason", req.Reason),
	)

	h.respond(w, r, response, http.StatusOK)
}

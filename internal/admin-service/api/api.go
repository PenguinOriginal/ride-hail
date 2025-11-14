package admin

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	service "ride-hail/internal/admin-service/service"
	utils "ride-hail/internal/driver-service/utils"
	"ride-hail/internal/logger"
	"ride-hail/internal/models"
)

type AdminApi struct {
	service service.AdminServiceInterface
	log     *logger.Logger
}

func NewAdminApi(service service.AdminServiceInterface, log *logger.Logger) *AdminApi {
	return &AdminApi{
		service: service,
		log:     log,
	}
}

func (h *AdminApi) respond(w http.ResponseWriter, r *http.Request, data interface{}, status int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if data != nil {
		if err := json.NewEncoder(w).Encode(data); err != nil {
			h.log.Error("Failed to encode response", err)
		}
	}
}

func (h *AdminApi) errorResponse(w http.ResponseWriter, r *http.Request, err error, status int) {
	h.log.Error("API error", err, logger.F("status", status), logger.F("path", r.URL.Path))
	h.respond(w, r, map[string]string{"error": err.Error()}, status)
}

type RegisterDriverRequest struct {
	Email         string                   `json:"email"`
	Password      string                   `json:"password"`
	LicenseNumber string                   `json:"license_number"`
	VehicleType   models.VehicleType       `json:"vehicle_type"`
	VehicleAttrs  models.VehicleAttributes `json:"vehicle_attrs"`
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

// LoginDriverRequest represents driver login request
type LoginDriverRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// LoginDriverResponse represents driver login response
type LoginDriverResponse struct {
	Token     string `json:"token"`
	UserID    string `json:"user_id"`
	DriverID  string `json:"driver_id,omitempty"`
	Role      string `json:"role"`
	Email     string `json:"email"`
	ExpiresIn int64  `json:"expires_in"`
}

// RegisterDriverHandler handles driver registration through admin service
func (h *AdminApi) RegisterDriverHandler(w http.ResponseWriter, r *http.Request) {
	var req RegisterDriverRequest

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.errorResponse(w, r, err, http.StatusBadRequest)
		return
	}

	// Validation
	if err := utils.ValidateEmail(req.Email); err != nil {
		h.errorResponse(w, r, err, http.StatusBadRequest)
		return
	}

	if err := utils.ValidateLicenseNumber(req.LicenseNumber); err != nil {
		h.errorResponse(w, r, err, http.StatusBadRequest)
		return
	}

	if err := utils.ValidateVehicleType(req.VehicleType); err != nil {
		h.errorResponse(w, r, err, http.StatusBadRequest)
		return
	}

	if err := utils.ValidateVehicleAttributes(req.VehicleAttrs); err != nil {
		h.errorResponse(w, r, err, http.StatusBadRequest)
		return
	}

	vehicleAttrsJSON, err := json.Marshal(req.VehicleAttrs)
	if err != nil {
		h.errorResponse(w, r, err, http.StatusInternalServerError)
		return
	}

	user := &models.User{
		Email:        req.Email,
		PasswordHash: req.Password,
	}

	driver := &models.Driver{
		LicenseNumber: req.LicenseNumber,
		VehicleType:   req.VehicleType,
		VehicleAttrs:  vehicleAttrsJSON,
	}

	if err := h.service.RegisterDriver(r.Context(), user, driver); err != nil {
		if strings.Contains(err.Error(), "invalid") {
			h.errorResponse(w, r, err, http.StatusBadRequest)
			return
		}
		h.errorResponse(w, r, err, http.StatusInternalServerError)
		return
	}

	h.respond(w, r, map[string]interface{}{
		"driver_id": driver.ID,
		"status":    "pending_verification",
		"message":   "Driver successfully registered through admin service",
	}, http.StatusCreated)
}

// VerifyDriverHandler handles driver verification
func (h *AdminApi) VerifyDriverHandler(w http.ResponseWriter, r *http.Request) {
	driverID := r.PathValue("driver_id")
	if driverID == "" {
		h.errorResponse(w, r, fmt.Errorf("driver_id is required"), http.StatusBadRequest)
		return
	}

	if err := h.service.VerifyDriver(r.Context(), driverID); err != nil {
		if strings.Contains(err.Error(), "not found") {
			h.errorResponse(w, r, err, http.StatusNotFound)
			return
		}
		h.errorResponse(w, r, err, http.StatusInternalServerError)
		return
	}

	h.respond(w, r, map[string]interface{}{
		"driver_id": driverID,
		"status":    "verified",
		"message":   "Driver successfully verified",
	}, http.StatusOK)
}

// GetAllDriversHandler returns list of all drivers for admin management
func (h *AdminApi) GetAllDriversHandler(w http.ResponseWriter, r *http.Request) {
	drivers, err := h.service.GetAllDrivers(r.Context())
	if err != nil {
		h.errorResponse(w, r, err, http.StatusInternalServerError)
		return
	}

	h.respond(w, r, map[string]interface{}{
		"drivers": drivers,
		"count":   len(drivers),
	}, http.StatusOK)
}

// GetDriverByIDHandler returns specific driver details
func (h *AdminApi) GetDriverByIDHandler(w http.ResponseWriter, r *http.Request) {
	driverID := r.PathValue("driver_id")
	if driverID == "" {
		h.errorResponse(w, r, fmt.Errorf("driver_id is required"), http.StatusBadRequest)
		return
	}

	driver, err := h.service.GetDriverByID(r.Context(), driverID)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			h.errorResponse(w, r, err, http.StatusNotFound)
			return
		}
		h.errorResponse(w, r, err, http.StatusInternalServerError)
		return
	}

	h.respond(w, r, driver, http.StatusOK)
}

// HealthCheckHandler provides service health status
func (h *AdminApi) HealthCheckHandler(w http.ResponseWriter, r *http.Request) {
	h.respond(w, r, map[string]string{
		"status":  "ok",
		"service": "admin-service",
	}, http.StatusOK)
}

// GetSystemOverviewHandler returns real system statistics
func (h *AdminApi) GetSystemOverviewHandler(w http.ResponseWriter, r *http.Request) {
	overview, err := h.service.GetSystemOverview(r.Context())
	if err != nil {
		h.errorResponse(w, r, err, http.StatusInternalServerError)
		return
	}

	h.respond(w, r, overview, http.StatusOK)
}

// GetActiveRidesHandler returns current active rides with pagination
func (h *AdminApi) GetActiveRidesHandler(w http.ResponseWriter, r *http.Request) {
	// Параметры пагинации
	limit := 20
	offset := 0

	if limitStr := r.URL.Query().Get("limit"); limitStr != "" {
		if parsedLimit, err := strconv.Atoi(limitStr); err == nil && parsedLimit > 0 && parsedLimit <= 100 {
			limit = parsedLimit
		}
	}

	if offsetStr := r.URL.Query().Get("offset"); offsetStr != "" {
		if parsedOffset, err := strconv.Atoi(offsetStr); err == nil && parsedOffset >= 0 {
			offset = parsedOffset
		}
	}

	activeRides, err := h.service.GetActiveRides(r.Context(), limit, offset)
	if err != nil {
		h.errorResponse(w, r, err, http.StatusInternalServerError)
		return
	}

	h.respond(w, r, activeRides, http.StatusOK)
}

// RegisterPassengerHandler handles passenger registration
func (h *AdminApi) RegisterPassengerHandler(w http.ResponseWriter, r *http.Request) {
	h.log.Info("RegisterPassengerHandler called", logger.F("method", r.Method), logger.F("path", r.URL.Path))

	var req RegisterPassengerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.errorResponse(w, r, fmt.Errorf("invalid JSON: %w", err), http.StatusBadRequest)
		return
	}

	// Валидация
	if req.Email == "" {
		h.errorResponse(w, r, fmt.Errorf("email is required"), http.StatusBadRequest)
		return
	}
	if req.Password == "" || len(req.Password) < 6 {
		h.errorResponse(w, r, fmt.Errorf("password must be at least 6 characters"), http.StatusBadRequest)
		return
	}
	if req.FirstName == "" {
		h.errorResponse(w, r, fmt.Errorf("first_name is required"), http.StatusBadRequest)
		return
	}
	if req.LastName == "" {
		h.errorResponse(w, r, fmt.Errorf("last_name is required"), http.StatusBadRequest)
		return
	}

	// Создаем пассажира через сервис
	user, err := h.service.RegisterPassenger(r.Context(), req.Email, req.Password, req.FirstName, req.LastName, req.Phone)
	if err != nil {
		h.log.Error("Failed to register passenger", err, logger.F("email", req.Email))
		if strings.Contains(err.Error(), "already exists") || strings.Contains(err.Error(), "duplicate") {
			h.errorResponse(w, r, fmt.Errorf("passenger with this email already exists"), http.StatusConflict)
		} else {
			h.errorResponse(w, r, fmt.Errorf("failed to register passenger"), http.StatusInternalServerError)
		}
		return
	}

	response := RegisterPassengerResponse{
		PassengerID: user.ID,
		Email:       user.Email,
		FirstName:   req.FirstName,
		LastName:    req.LastName,
		Status:      string(user.Status),
		Message:     "Passenger successfully registered",
	}

	h.respond(w, r, response, http.StatusCreated)
}

// LoginPassengerHandler handles passenger login
func (h *AdminApi) LoginPassengerHandler(w http.ResponseWriter, r *http.Request) {
	h.log.Info("LoginPassengerHandler called", logger.F("method", r.Method), logger.F("path", r.URL.Path))

	var req LoginPassengerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.errorResponse(w, r, fmt.Errorf("invalid JSON: %w", err), http.StatusBadRequest)
		return
	}

	// Валидация
	if req.Email == "" {
		h.errorResponse(w, r, fmt.Errorf("email is required"), http.StatusBadRequest)
		return
	}
	if req.Password == "" {
		h.errorResponse(w, r, fmt.Errorf("password is required"), http.StatusBadRequest)
		return
	}

	// Аутентификация через сервис
	user, token, err := h.service.AuthenticatePassenger(r.Context(), req.Email, req.Password)
	if err != nil {
		h.log.Error("Failed to authenticate passenger", err, logger.F("email", req.Email))
		h.errorResponse(w, r, fmt.Errorf("invalid email or password"), http.StatusUnauthorized)
		return
	}

	response := LoginPassengerResponse{
		Token:       token,
		UserID:      user.ID,
		PassengerID: user.ID, // В системе passenger_id = user_id для пассажиров
		Email:       user.Email,
		ExpiresIn:   86400, // 24 часа
	}

	h.respond(w, r, response, http.StatusOK)
}

// LoginDriverHandler handles driver login and JWT token generation
func (h *AdminApi) LoginDriverHandler(w http.ResponseWriter, r *http.Request) {
	h.log.Info("LoginDriverHandler called", logger.F("method", r.Method), logger.F("path", r.URL.Path))

	var req LoginDriverRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.errorResponse(w, r, fmt.Errorf("invalid JSON: %w", err), http.StatusBadRequest)
		return
	}

	// Валидация email
	if err := utils.ValidateEmail(req.Email); err != nil {
		h.errorResponse(w, r, err, http.StatusBadRequest)
		return
	}

	if req.Password == "" {
		h.errorResponse(w, r, fmt.Errorf("password is required"), http.StatusBadRequest)
		return
	}

	// Аутентификация водителя через сервис
	user, driver, token, expiresIn, err := h.service.AuthenticateDriver(r.Context(), req.Email, req.Password)
	if err != nil {
		h.log.Error("Failed to authenticate driver", err, logger.F("email", req.Email))
		if strings.Contains(err.Error(), "invalid") || strings.Contains(err.Error(), "not found") {
			h.errorResponse(w, r, fmt.Errorf("invalid email or password"), http.StatusUnauthorized)
		} else {
			h.errorResponse(w, r, err, http.StatusInternalServerError)
		}
		return
	}

	response := LoginDriverResponse{
		Token:     token,
		UserID:    user.ID,
		DriverID:  driver.ID,
		Role:      string(user.Role),
		Email:     user.Email,
		ExpiresIn: expiresIn,
	}

	h.respond(w, r, response, http.StatusOK)
}

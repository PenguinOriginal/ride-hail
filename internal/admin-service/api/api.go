package admin

import (
	"encoding/json"
	"fmt"
	"net/http"
	service "ride-hail/internal/admin-service/service"
	utils "ride-hail/internal/driver-service/utils"
	"ride-hail/internal/logger"
	"ride-hail/internal/models"
	"strconv"
	"strings"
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
	h.log.Error("API error", err, logger.F("status", status))
	h.respond(w, r, map[string]string{"error": err.Error()}, status)
}

type RegisterDriverRequest struct {
	Email         string                   `json:"email"`
	Password      string                   `json:"password"`
	LicenseNumber string                   `json:"license_number"`
	VehicleType   models.VehicleType       `json:"vehicle_type"`
	VehicleAttrs  models.VehicleAttributes `json:"vehicle_attrs"`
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

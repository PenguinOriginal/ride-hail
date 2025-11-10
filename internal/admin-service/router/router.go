package router

import (
	"encoding/json"
	"net/http"
	adminAPI "ride-hail/internal/admin-service/api"
	"ride-hail/internal/auth"
	"ride-hail/internal/logger"
)

// Router handles HTTP routing for admin service
type Router struct {
	api           *adminAPI.AdminApi
	jwtMiddleware *auth.JWTMiddleware
	log           *logger.Logger
}

// NewRouter creates a new HTTP router with admin API handlers
func NewRouter(adminApi *adminAPI.AdminApi, jwtMiddleware *auth.JWTMiddleware, log *logger.Logger) *Router {
	return &Router{
		api:           adminApi,
		jwtMiddleware: jwtMiddleware,
		log:           log,
	}
}

// SetupRoutes configures all HTTP routes
func (r *Router) SetupRoutes() *http.ServeMux {
	mux := http.NewServeMux()

	// Health check (public)
	mux.HandleFunc("GET /health", r.api.HealthCheckHandler)

	// Driver management routes (admin protected)
	mux.Handle("POST /admin/drivers/register", r.protectedAdmin(r.api.RegisterDriverHandler))
	mux.Handle("POST /admin/drivers/{driver_id}/verify", r.protectedAdmin(r.api.VerifyDriverHandler))
	mux.Handle("GET /admin/drivers", r.protectedAdmin(r.api.GetAllDriversHandler))
	mux.Handle("GET /admin/drivers/{driver_id}", r.protectedAdmin(r.api.GetDriverByIDHandler))

	// Existing admin routes
	mux.HandleFunc("GET /admin/overview", r.handleOverview)
	mux.HandleFunc("GET /admin/rides/active", r.handleActiveRides)

	return mux
}

// protectedAdmin applies admin authentication middleware
func (r *Router) protectedAdmin(handler http.HandlerFunc) http.Handler {
	// For now, we'll use basic admin auth, but this can be extended with proper JWT admin roles
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		// TODO: Implement proper admin authentication
		// For now, allow all requests (remove this in production)
		handler(w, req)
	})
}

// LoggingMiddleware logs all HTTP requests
func (r *Router) LoggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		r.log.Info("HTTP request",
			logger.F("method", req.Method),
			logger.F("path", req.URL.Path),
			logger.F("remote_addr", req.RemoteAddr),
		)
		next.ServeHTTP(w, req)
	})
}

// CORSMiddleware adds CORS headers
func (r *Router) CORSMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")

		if req.Method == "OPTIONS" {
			w.WriteHeader(http.StatusOK)
			return
		}

		next.ServeHTTP(w, req)
	})
}

// Existing handlers from main.go
func (r *Router) handleOverview(w http.ResponseWriter, req *http.Request) {
	mockOverview := map[string]interface{}{
		"timestamp": "2025-11-07T12:00:00Z",
		"metrics": map[string]interface{}{
			"active_rides":                  45,
			"available_drivers":             123,
			"busy_drivers":                  45,
			"total_rides_today":             892,
			"total_revenue_today":           1234567.5,
			"average_wait_time_minutes":     4.2,
			"average_ride_duration_minutes": 18.5,
			"cancellation_rate":             0.05,
		},
		"driver_distribution": map[string]int{
			"ECONOMY": 89,
			"PREMIUM": 28,
			"XL":      6,
		},
		"hotspots": []map[string]interface{}{
			{
				"location":        "Almaty Airport",
				"active_rides":    12,
				"waiting_drivers": 34,
			},
			{
				"location":        "Mega Alma-Ata",
				"active_rides":    8,
				"waiting_drivers": 15,
			},
		},
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(mockOverview)
}

func (r *Router) handleActiveRides(w http.ResponseWriter, req *http.Request) {
	mockActiveRides := map[string]interface{}{
		"rides": []map[string]interface{}{
			{
				"ride_id":              "550e8400-e29b-41d4-a716-446655440000",
				"ride_number":          "RIDE_20251107_001",
				"status":               "IN_PROGRESS",
				"passenger_id":         "880e8400-e29b-41d4-a716-446655440003",
				"driver_id":            "660e8400-e29b-41d4-a716-446655440001",
				"pickup_address":       "Almaty Central Park",
				"destination_address":  "Kok-Tobe Hill",
				"started_at":           "2025-11-07T11:30:00Z",
				"estimated_completion": "2025-11-07T11:45:00Z",
				"current_driver_location": map[string]float64{
					"latitude":  43.23,
					"longitude": 76.87,
				},
				"distance_completed_km": 2.3,
				"distance_remaining_km": 2.9,
			},
		},
		"total_count": 45,
		"page":        1,
		"page_size":   20,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(mockActiveRides)
}

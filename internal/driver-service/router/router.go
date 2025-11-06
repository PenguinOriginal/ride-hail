package driver

import (
	"net/http"
	api "ride-hail/internal/driver-service/api"
	"ride-hail/internal/logger"
)

// Router handles HTTP routing for driver service
type Router struct {
	api *api.DriverApi
	log *logger.Logger
}

// NewRouter creates a new HTTP router with driver API handlers
func NewRouter(driverApi *api.DriverApi, log *logger.Logger) *Router {
	return &Router{
		api: driverApi,
		log: log,
	}
}

// SetupRoutes configures all HTTP routes
func (r *Router) SetupRoutes() *http.ServeMux {
	mux := http.NewServeMux()

	// Driver registration (not in instruction but useful)
	mux.HandleFunc("POST /drivers/register", r.api.RegisterDriverHandler)

	// Driver status management
	mux.HandleFunc("POST /drivers/{driver_id}/online", r.api.GoOnlineHandler)
	mux.HandleFunc("POST /drivers/{driver_id}/offline", r.api.GoOfflineHandler)
	mux.HandleFunc("POST /drivers/{driver_id}/status", r.api.UpdateStatusHandler)

	// Location tracking
	mux.HandleFunc("POST /drivers/{driver_id}/location", r.api.UpdateLocationHandler)

	// Ride management
	mux.HandleFunc("POST /drivers/{driver_id}/start", r.api.StartRideHandler)
	mux.HandleFunc("POST /drivers/{driver_id}/complete", r.api.CompleteRideHandler)

	// Health check
	mux.HandleFunc("GET /health", r.healthCheckHandler)

	return mux
}

// healthCheckHandler provides service health status
func (r *Router) healthCheckHandler(w http.ResponseWriter, req *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(`{"status": "ok", "service": "driver-service"}`))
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

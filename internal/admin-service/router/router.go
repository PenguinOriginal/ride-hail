package router

import (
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

	// Passenger registration and login (public) - ИСПРАВЛЕНО
	mux.HandleFunc("POST /admin/passengers/register", r.api.RegisterPassengerHandler)
	mux.HandleFunc("POST /admin/passengers/login", r.api.LoginPassengerHandler)

	// Driver login (public) - перенесено из driver-service
	mux.HandleFunc("POST /admin/drivers/login", r.api.LoginDriverHandler)

	// Driver management routes (admin protected)
	mux.HandleFunc("POST /admin/drivers/register", r.protectedAdminFunc(r.api.RegisterDriverHandler))
	mux.HandleFunc("PUT /admin/drivers/{driver_id}/verify", r.protectedAdminFunc(r.api.VerifyDriverHandler))
	mux.HandleFunc("GET /admin/drivers/{driver_id}", r.protectedAdminFunc(r.api.GetDriverByIDHandler))
	mux.HandleFunc("GET /admin/drivers", r.protectedAdminFunc(r.api.GetAllDriversHandler))

	// System monitoring routes (admin protected)
	mux.HandleFunc("GET /admin/overview", r.protectedAdminFunc(r.api.GetSystemOverviewHandler))
	mux.HandleFunc("GET /admin/rides/active", r.protectedAdminFunc(r.api.GetActiveRidesHandler))

	return mux
}

// protectedAdminFunc applies admin authentication middleware to a HandlerFunc
func (r *Router) protectedAdminFunc(handler http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		// TODO: Implement proper admin authentication with JWT
		// For now, allow all requests (remove this in production)
		handler(w, req)
	}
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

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

	// Driver management routes (admin protected)
	mux.Handle("POST /admin/drivers/register", r.protectedAdmin(r.api.RegisterDriverHandler))
	mux.Handle("POST /admin/drivers/{driver_id}/verify", r.protectedAdmin(r.api.VerifyDriverHandler))
	mux.Handle("GET /admin/drivers", r.protectedAdmin(r.api.GetAllDriversHandler))
	mux.Handle("GET /admin/drivers/{driver_id}", r.protectedAdmin(r.api.GetDriverByIDHandler))

	// Existing admin routes
	mux.HandleFunc("GET /admin/overview", r.api.GetSystemOverviewHandler)
	mux.HandleFunc("GET /admin/rides/active", r.api.GetActiveRidesHandler)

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

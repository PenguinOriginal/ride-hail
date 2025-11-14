package driver

import (
	"net/http"

	"ride-hail/internal/auth"
	api "ride-hail/internal/driver-service/api"
	ws "ride-hail/internal/driver-service/websocket"
	"ride-hail/internal/logger"
)

// Router handles HTTP routing for driver service
type Router struct {
	api                    *api.DriverApi
	wsHandler              *ws.WSHandler
	jwtMiddleware          *auth.JWTMiddleware
	verificationMiddleware *auth.VerificationMiddleware
	log                    *logger.Logger
}

// NewRouter creates a new HTTP router with driver API handlers
func NewRouter(driverApi *api.DriverApi, wsHandler *ws.WSHandler, jwtMiddleware *auth.JWTMiddleware, verificationMiddleware *auth.VerificationMiddleware, log *logger.Logger) *Router {
	return &Router{
		api:                    driverApi,
		wsHandler:              wsHandler,
		jwtMiddleware:          jwtMiddleware,
		verificationMiddleware: verificationMiddleware,
		log:                    log,
	}
}

// SetupRoutes configures all HTTP routes
func (r *Router) SetupRoutes() *http.ServeMux {
	mux := http.NewServeMux()

	// Public routes (no authentication required)
	mux.HandleFunc("GET /health", r.healthCheckHandler)

	// WebSocket connection for drivers
	// Authentication happens AFTER connection via WebSocket message
	// Connection: ws://{host}/ws/drivers
	// Then send: {"type": "auth", "data": {"token": "Bearer {driver_token}"}}
	mux.HandleFunc("GET /ws/drivers", r.wsHandler.HandleDriverConnection)

	// Driver status management (requires JWT + auto-verification)
	mux.Handle("POST /drivers/{driver_id}/online", r.protectedWithVerification(r.api.GoOnlineHandler))
	mux.Handle("POST /drivers/{driver_id}/offline", r.protectedWithVerification(r.api.GoOfflineHandler))
	mux.Handle("POST /drivers/{driver_id}/status", r.protectedWithVerification(r.api.UpdateStatusHandler))

	// Location tracking (requires JWT + auto-verification)
	mux.Handle("POST /drivers/{driver_id}/location", r.protectedWithVerification(r.api.UpdateLocationHandler))

	// Ride management (requires JWT + auto-verification)
	mux.Handle("POST /drivers/{driver_id}/accept", r.protectedWithVerification(r.api.AcceptRideHandler))
	mux.Handle("POST /drivers/{driver_id}/decline", r.protectedWithVerification(r.api.DeclineRideHandler))
	mux.Handle("POST /drivers/{driver_id}/start", r.protectedWithVerification(r.api.StartRideHandler))
	mux.Handle("POST /drivers/{driver_id}/complete", r.protectedWithVerification(r.api.CompleteRideHandler))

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

// protectedWithVerification applies JWT authentication and auto-verification middleware
func (r *Router) protectedWithVerification(handler http.HandlerFunc) http.Handler {
	// Цепочка: JWT Auth -> Auto Verification -> Handler
	return r.jwtMiddleware.RequireDriverAuth(
		r.verificationMiddleware.AutoVerifyDriver(
			http.HandlerFunc(handler),
		),
	)
}

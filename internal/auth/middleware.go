package auth

import (
	"context"
	"fmt"
	"net/http"

	"ride-hail/internal/logger"
)

type contextKey string

const (
	ClaimsContextKey contextKey = "claims"
)

type JWTMiddleware struct {
	jwtService *JWTService
	log        *logger.Logger
}

func NewJWTMiddleware(jwtService *JWTService, log *logger.Logger) *JWTMiddleware {
	return &JWTMiddleware{
		jwtService: jwtService,
		log:        log.WithAction("jwt_middleware"),
	}
}

// RequireAuth middleware для проверки JWT токена
func (m *JWTMiddleware) RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, err := ExtractTokenFromHeader(r.Header.Get("Authorization"))
		if err != nil {
			m.log.Error("Failed to extract token from header", err)
			http.Error(w, "Unauthorized: "+err.Error(), http.StatusUnauthorized)
			return
		}

		claims, err := m.jwtService.ValidateToken(token)
		if err != nil {
			m.log.Error("Failed to validate token", err)
			http.Error(w, "Unauthorized: "+err.Error(), http.StatusUnauthorized)
			return
		}

		// Add claims to context
		ctx := context.WithValue(r.Context(), ClaimsContextKey, claims)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// RequireDriverAuth middleware специально для водителей
func (m *JWTMiddleware) RequireDriverAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, err := ExtractTokenFromHeader(r.Header.Get("Authorization"))
		if err != nil {
			m.log.Error("Failed to extract token from header", err)
			http.Error(w, "Unauthorized: "+err.Error(), http.StatusUnauthorized)
			return
		}

		claims, err := m.jwtService.ValidateToken(token)
		if err != nil {
			m.log.Error("Failed to validate token", err)
			http.Error(w, "Unauthorized: "+err.Error(), http.StatusUnauthorized)
			return
		}

		// Check if user is a driver
		if claims.Role != "DRIVER" {
			m.log.Error("Access denied: user is not a driver", fmt.Errorf("invalid role: %s", claims.Role), logger.F("role", claims.Role))
			http.Error(w, "Forbidden: driver role required", http.StatusForbidden)
			return
		}

		// Check if driver_id in path matches token
		driverIDFromPath := r.PathValue("driver_id")
		if driverIDFromPath != "" && claims.DriverID != driverIDFromPath {
			m.log.Error("Access denied: driver_id mismatch", fmt.Errorf("driver_id mismatch: token=%s path=%s", claims.DriverID, driverIDFromPath),
				logger.F("token_driver_id", claims.DriverID),
				logger.F("path_driver_id", driverIDFromPath))
			http.Error(w, "Forbidden: driver_id mismatch", http.StatusForbidden)
			return
		}

		// Add claims to context
		ctx := context.WithValue(r.Context(), ClaimsContextKey, claims)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// OptionalAuth middleware для опциональной аутентификации (не блокирует если токен отсутствует)
func (m *JWTMiddleware) OptionalAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeader := r.Header.Get("Authorization")
		if authHeader == "" {
			// No auth header, continue without authentication
			next.ServeHTTP(w, r)
			return
		}

		token, err := ExtractTokenFromHeader(authHeader)
		if err != nil {
			// Invalid auth header format, continue without authentication
			next.ServeHTTP(w, r)
			return
		}

		claims, err := m.jwtService.ValidateToken(token)
		if err != nil {
			// Invalid token, continue without authentication
			next.ServeHTTP(w, r)
			return
		}

		// Add claims to context
		ctx := context.WithValue(r.Context(), ClaimsContextKey, claims)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// GetClaimsFromContext извлекает claims из context
func GetClaimsFromContext(ctx context.Context) (*JWTClaims, bool) {
	claims, ok := ctx.Value(ClaimsContextKey).(*JWTClaims)
	return claims, ok
}

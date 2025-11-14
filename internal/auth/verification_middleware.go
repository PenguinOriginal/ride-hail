package auth

import (
	"context"
	"net/http"

	"ride-hail/internal/logger"
)

type VerificationMiddleware struct {
	jwtService *JWTService
	log        *logger.Logger
	verifier   DriverVerifier
}

// DriverVerifier интерфейс для верификации водителей
type DriverVerifier interface {
	VerifyDriver(ctx context.Context, driverID string) error
	IsDriverVerified(ctx context.Context, driverID string) (bool, error)
}

func NewVerificationMiddleware(jwtService *JWTService, verifier DriverVerifier, log *logger.Logger) *VerificationMiddleware {
	return &VerificationMiddleware{
		jwtService: jwtService,
		verifier:   verifier,
		log:        log.WithAction("verification_middleware"),
	}
}

// AutoVerifyDriver middleware для автоматической верификации при первом использовании API
func (m *VerificationMiddleware) AutoVerifyDriver(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Получаем claims из контекста (должны быть установлены JWT middleware)
		claims, ok := GetClaimsFromContext(r.Context())
		if !ok || claims == nil {
			// Если нет claims, пропускаем верификацию (пользователь не аутентифицирован)
			next.ServeHTTP(w, r)
			return
		}

		// Проверяем, является ли пользователь водителем
		if claims.Role != "DRIVER" {
			next.ServeHTTP(w, r)
			return
		}

		driverID := claims.DriverID
		if driverID == "" {
			next.ServeHTTP(w, r)
			return
		}

		// Проверяем, верифицирован ли водитель
		isVerified, err := m.verifier.IsDriverVerified(r.Context(), driverID)
		if err != nil {
			m.log.Error("Failed to check driver verification status", err, logger.F("driver_id", driverID))
			next.ServeHTTP(w, r)
			return
		}

		// Если не верифицирован - автоматически верифицируем
		if !isVerified {
			err := m.verifier.VerifyDriver(r.Context(), driverID)
			if err != nil {
				m.log.Error("Failed to auto-verify driver", err, logger.F("driver_id", driverID))
			} else {
				m.log.Info("Driver auto-verified on first API use", logger.F("driver_id", driverID))
			}
		}

		next.ServeHTTP(w, r)
	})
}

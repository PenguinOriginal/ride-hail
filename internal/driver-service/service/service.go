package driver

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"ride-hail/internal/auth"
	driverRepo "ride-hail/internal/driver-service/repository"
	utils "ride-hail/internal/driver-service/utils"
	"ride-hail/internal/logger"
	"ride-hail/internal/models"
	"ride-hail/internal/rabbitmq"
)

type DriverServiceInterface interface {
	UpdateDriverStatus(ctx context.Context, driverID string, status models.DriverStatus) error
	UpdateDriverLocation(ctx context.Context, driverID string, lat, lng float64, accuracy float64) error
	StartDriverSession(ctx context.Context, driverID string) (*models.DriverSession, error)
	EndDriverSession(ctx context.Context, sessionID, driverID string) (*models.DriverSession, error)
	AuthenticateDriver(ctx context.Context, email, password string) (*models.User, *models.Driver, error)
	GenerateDriverToken(userID, driverID, email string) (string, int64, error)
	VerifyDriver(ctx context.Context, driverID string) error
	IsDriverVerified(ctx context.Context, driverID string) (bool, error)
	FindNearbyDrivers(ctx context.Context, lat, lng float64, vehicleType models.VehicleType, radiusKM float64) ([]*models.NearbyDriver, error)
	StartRide(ctx context.Context, rideID, driverID string) error
	CompleteRide(ctx context.Context, rideID, driverID string, distanceKM float64, durationMin int) (float64, error)
}

type DriverService struct {
	log         *logger.Logger
	repo        driverRepo.DriverRepositoryInterface
	mq          *rabbitmq.RabbitMQService
	rateLimiter *LocationRateLimiter
	jwtService  *auth.JWTService
}

func NewDriverService(mq *rabbitmq.RabbitMQService, repo driverRepo.DriverRepositoryInterface, log *logger.Logger, limiter *LocationRateLimiter, jwtService *auth.JWTService) *DriverService {
	return &DriverService{
		log:         log.WithAction("driver_service"),
		repo:        repo,
		mq:          mq,
		rateLimiter: limiter,
		jwtService:  jwtService,
	}
}

func (s *DriverService) UpdateDriverStatus(ctx context.Context, driverID string, status models.DriverStatus) error {
	s.log.Info("Setting driver status", logger.F("driver_id", driverID), logger.F("new_status", status))

	if err := utils.ValidateDriverID(driverID); err != nil {
		return fmt.Errorf("invalid driver ID: %w", err)
	}

	if err := utils.ValidateDriverStatus(status); err != nil {
		return fmt.Errorf("invalid status: %w", err)
	}

	currentDriver, err := s.repo.GetDriverByID(ctx, driverID)
	if err != nil {
		s.log.Error("Failed to get driver for status check ", err)
		return fmt.Errorf("driver %s not found: %w", driverID, err)
	}
	if !currentDriver.IsVerified && (status == models.DriverStatusAvailable || status == models.DriverStatusBusy || status == models.DriverStatusEnRoute) {
		return fmt.Errorf("driver %s must be verified to change status to %s", driverID, status)
	}

	switch currentDriver.Status {
	case models.DriverStatusOffline:
		if status != models.DriverStatusAvailable && status != models.DriverStatusOffline {
			return fmt.Errorf("driver can only go AVAILABLE or stay OFFLINE from OFFLINE status")
		}
	case models.DriverStatusBusy:
		if status != models.DriverStatusAvailable && status != models.DriverStatusOffline && status != models.DriverStatusEnRoute {
			return fmt.Errorf("driver cannot change to %s from BUSY status", status)
		}
	}

	if err := s.repo.UpdateDriverStatus(ctx, driverID, status); err != nil {
		s.log.Error("Failed to update status or status", err)
		return err
	}

	publishStatus := []byte(fmt.Sprintf(`{"driver_id":"%s", "old_status":"%s", "new_status":"%s"}`, driverID, currentDriver.Status, status))
	routingKey := "driver.status_change." + string(status)
	if err := s.mq.Publish("driver_topic", routingKey, publishStatus); err != nil {
		s.log.Error("Failed to publish status change event", err)
	}

	return nil
}

func (s *DriverService) UpdateDriverLocation(ctx context.Context, driverID string, lat, lng float64, accuracy float64) error {
	s.log.Debug("Updating driver location", logger.F("driver_id", driverID), logger.F("lat", lat))

	if err := utils.ValidateDriverID(driverID); err != nil {
		return fmt.Errorf("invalid driver ID: %w", err)
	}

	if err := utils.ValidateCoordinates(lat, lng); err != nil {
		return fmt.Errorf("invalid coordinates: %w", err)
	}

	if err := utils.ValidateAccuracy(accuracy); err != nil {
		return fmt.Errorf("invalid accuracy: %w", err)
	}

	currentDriver, err := s.repo.GetDriverByID(ctx, driverID)
	if err != nil {
		return fmt.Errorf("driver %s not found: %w", driverID, err)
	}

	if currentDriver.Status == models.DriverStatusOffline {
		return fmt.Errorf("cannot update location for offline driver %s", driverID)
	}

	if !s.rateLimiter.CanUpdate(driverID) {
		return fmt.Errorf("location update rate limit exceeded for driver %s (max 1 per 3 seconds)", driverID)
	}

	coord := &models.Coordinate{
		EntityID:   driverID,
		EntityType: "driver",
		Address:    "Unknown",
		Latitude:   lat,
		Longitude:  lng,
		IsCurrent:  true,
	}

	if err := s.repo.UpdateCurrentCoordinate(ctx, driverID, coord); err != nil {
		s.log.Error("Failed to update current coordinate", err)
		return err
	}

	s.rateLimiter.UpdateTime(driverID)

	history := &models.LocationHistory{
		DriverID:       driverID,
		Latitude:       lat,
		Longitude:      lng,
		RecordedAt:     time.Now(),
		AccuracyMeters: accuracy,
	}
	if err := s.repo.InsertLocationHistory(ctx, driverID, history); err != nil {
		s.log.Error("Failed to insert location history", err)
	}

	eventData := []byte(fmt.Sprintf(`{"driver_id": "%s", "lat": %f, "lon": %f}`, driverID, lat, lng))
	if err := s.mq.Publish("location_fanout", "", eventData); err != nil {
		s.log.Error("Failed to publish location update event", err)
	}

	return nil
}

func (s *DriverService) StartDriverSession(ctx context.Context, driverID string) (*models.DriverSession, error) {
	if err := utils.ValidateDriverID(driverID); err != nil {
		return nil, fmt.Errorf("invalid driver ID: %w", err)
	}

	// Проверяем текущий статус водителя
	currentDriver, err := s.repo.GetDriverByID(ctx, driverID)
	if err != nil {
		return nil, fmt.Errorf("driver %s not found: %w", driverID, err)
	}

	// Проверяем верификацию
	if !currentDriver.IsVerified {
		return nil, fmt.Errorf("driver must be verified to go online")
	}

	// Если водитель уже не OFFLINE, возвращаем ошибку
	if currentDriver.Status != models.DriverStatusOffline {
		return nil, fmt.Errorf("driver must be OFFLINE to start a new session, current status: %s", currentDriver.Status)
	}

	// Создаем сессию
	session, err := s.repo.StartDriverSession(ctx, driverID)
	if err != nil {
		return nil, err
	}

	// Меняем статус на AVAILABLE
	if err := s.UpdateDriverStatus(ctx, driverID, models.DriverStatusAvailable); err != nil {
		s.log.Error("Failed to set driver status to AVAILABLE after starting session", err)
		// Попытаемся откатить сессию
		s.repo.EndDriverSession(ctx, session.ID, driverID)
		return nil, fmt.Errorf("failed to set driver online: %w", err)
	}

	s.log.Info("Driver session started and status set to AVAILABLE",
		logger.F("driver_id", driverID),
		logger.F("session_id", session.ID))

	return session, nil
}

func (s *DriverService) EndDriverSession(ctx context.Context, sessionID, driverID string) (*models.DriverSession, error) {
	if err := utils.ValidateDriverID(driverID); err != nil {
		return nil, fmt.Errorf("invalid driver ID: %w", err)
	}

	if strings.TrimSpace(sessionID) == "" {
		return nil, fmt.Errorf("session ID cannot be empty")
	}

	session, err := s.repo.EndDriverSession(ctx, sessionID, driverID)
	if err != nil {
		return nil, err
	}

	if err := s.UpdateDriverStatus(ctx, driverID, models.DriverStatusOffline); err != nil {
		s.log.Error("Failed to automatically set status to OFFLINE after session end", err)
	}

	eventData := []byte(fmt.Sprintf(`{"driver_id": "%s", "session_id": "%s", "rides": %d}`, driverID, session.ID, session.TotalRides))
	if err := s.mq.Publish("analytics_topic", "driver.session.ended", eventData); err != nil {
		s.log.Error("Failed to publish session ended event", err)
	}

	return session, nil
}

func (s *DriverService) AuthenticateDriver(ctx context.Context, email, password string) (*models.User, *models.Driver, error) {
	s.log.Info("Authenticating driver", logger.F("email", email))

	if err := utils.ValidateEmail(email); err != nil {
		return nil, nil, fmt.Errorf("invalid email: %w", err)
	}

	user, driver, err := s.repo.GetUserAndDriverByEmail(ctx, email)
	if err != nil {
		s.log.Error("Failed to get user and driver by email", err, logger.F("email", email))
		return nil, nil, fmt.Errorf("user not found")
	}

	if user.PasswordHash != password {
		s.log.Error("Invalid password attempt", fmt.Errorf("invalid password for email: %s", email), logger.F("email", email))
		return nil, nil, fmt.Errorf("invalid password")
	}

	if user.Status != models.UserStatusActive {
		return nil, nil, fmt.Errorf("user account is not active")
	}

	s.log.Info("Driver authenticated successfully", logger.F("driver_id", driver.ID), logger.F("email", email))
	return user, driver, nil
}

func (s *DriverService) GenerateDriverToken(userID, driverID, email string) (string, int64, error) {
	duration := 24 * time.Hour

	token, err := s.jwtService.GenerateToken(userID, driverID, "DRIVER", email, duration)
	if err != nil {
		s.log.Error("Failed to generate JWT token", err, logger.F("user_id", userID))
		return "", 0, err
	}

	s.log.Info("JWT token generated successfully", logger.F("user_id", userID), logger.F("driver_id", driverID))
	return token, int64(duration.Seconds()), nil
}

func (s *DriverService) VerifyDriver(ctx context.Context, driverID string) error {
	s.log.Info("Verifying driver", logger.F("driver_id", driverID))

	if err := utils.ValidateDriverID(driverID); err != nil {
		return fmt.Errorf("invalid driver ID: %w", err)
	}

	err := s.repo.VerifyDriver(ctx, driverID)
	if err != nil {
		s.log.Error("Failed to verify driver", err, logger.F("driver_id", driverID))
		return fmt.Errorf("failed to verify driver: %w", err)
	}

	eventData := []byte(fmt.Sprintf(`{"driver_id": "%s", "verified_at": "%s"}`, driverID, time.Now().Format(time.RFC3339)))
	if err := s.mq.Publish("driver_topic", "driver.verified", eventData); err != nil {
		s.log.Error("Failed to publish driver verification event", err)
	}

	s.log.Info("Driver verified successfully", logger.F("driver_id", driverID))
	return nil
}

func (s *DriverService) IsDriverVerified(ctx context.Context, driverID string) (bool, error) {
	if err := utils.ValidateDriverID(driverID); err != nil {
		return false, fmt.Errorf("invalid driver ID: %w", err)
	}

	driver, err := s.repo.GetDriverByID(ctx, driverID)
	if err != nil {
		s.log.Error("Failed to get driver for verification check", err, logger.F("driver_id", driverID))
		return false, fmt.Errorf("driver not found: %w", err)
	}

	return driver.IsVerified, nil
}

func (s *DriverService) HandleDriverResponse(offerID string, response *models.DriverResponse) error {
	s.log.Info("Processing driver response",
		logger.F("offer_id", offerID),
		logger.F("accepted", response.Accepted),
		logger.F("driver_id", response.DriverID))

	s.log.Info("Driver response processed successfully",
		logger.F("offer_id", offerID),
		logger.F("accepted", response.Accepted))
	return nil
}

func (s *DriverService) FindNearbyDrivers(ctx context.Context, lat, lng float64, vehicleType models.VehicleType, radiusKM float64) ([]*models.NearbyDriver, error) {
	s.log.Info("Finding nearby drivers",
		logger.F("lat", lat),
		logger.F("lng", lng),
		logger.F("vehicle_type", vehicleType),
		logger.F("radius_km", radiusKM))

	if err := utils.ValidateCoordinates(lat, lng); err != nil {
		return nil, fmt.Errorf("invalid coordinates: %w", err)
	}

	if err := utils.ValidateVehicleType(vehicleType); err != nil {
		return nil, fmt.Errorf("invalid vehicle type: %w", err)
	}

	drivers, err := s.repo.FindNearbyDrivers(ctx, lat, lng, vehicleType, radiusKM)
	if err != nil {
		s.log.Error("Failed to find nearby drivers", err)
		return nil, fmt.Errorf("failed to find nearby drivers: %w", err)
	}

	s.log.Info("Found nearby drivers", logger.F("count", len(drivers)))
	return drivers, nil
}

func (s *DriverService) StartRide(ctx context.Context, rideID, driverID string) error {
	s.log.Info("Starting ride", logger.F("ride_id", rideID), logger.F("driver_id", driverID))

	// 1. Обновляем статус поездки в БД
	if err := s.repo.UpdateRideStatus(ctx, rideID, models.RideStatusInProgress); err != nil {
		return fmt.Errorf("failed to update ride status: %w", err)
	}

	// 2. Обновляем статус водителя на BUSY (если еще не стоит)
	if err := s.UpdateDriverStatus(ctx, driverID, models.DriverStatusBusy); err != nil {
		s.log.Error("Failed to update driver status to BUSY", err)
		// Не прерываем выполнение, так как поездка уже началась
	}

	// 3. Публикуем событие в RabbitMQ
	event := map[string]interface{}{
		"ride_id":    rideID,
		"driver_id":  driverID,
		"status":     "IN_PROGRESS",
		"started_at": time.Now(),
	}
	eventBytes, _ := json.Marshal(event)

	routingKey := fmt.Sprintf("ride.status.%s", "IN_PROGRESS")
	if err := s.mq.Publish("ride_topic", routingKey, eventBytes); err != nil {
		s.log.Error("Failed to publish ride start event", err)
	}

	return nil
}

// NEW: Завершить поездку
func (s *DriverService) CompleteRide(ctx context.Context, rideID, driverID string, distanceKM float64, durationMin int) (float64, error) {
	s.log.Info("Completing ride", logger.F("ride_id", rideID))

	// 1. Рассчитываем стоимость (Простая логика для MVP)
	baseFare := 500.0
	perKm := 150.0
	perMin := 20.0
	finalFare := baseFare + (distanceKM * perKm) + (float64(durationMin) * perMin)

	// Защита от отрицательных значений
	if finalFare < 0 {
		finalFare = 0
	}

	// 2. Обновляем поездку в БД (Status = COMPLETED, FinalFare)
	if err := s.repo.CompleteRide(ctx, rideID, finalFare); err != nil {
		return 0, fmt.Errorf("failed to complete ride in DB: %w", err)
	}

	// 3. Освобождаем водителя (Status = AVAILABLE)
	if err := s.UpdateDriverStatus(ctx, driverID, models.DriverStatusAvailable); err != nil {
		s.log.Error("Failed to set driver available after ride", err)
	}

	// 4. Публикуем событие в RabbitMQ
	event := map[string]interface{}{
		"ride_id":      rideID,
		"driver_id":    driverID,
		"status":       "COMPLETED",
		"final_fare":   finalFare,
		"completed_at": time.Now(),
	}
	eventBytes, _ := json.Marshal(event)

	routingKey := fmt.Sprintf("ride.status.%s", "COMPLETED")
	if err := s.mq.Publish("ride_topic", routingKey, eventBytes); err != nil {
		s.log.Error("Failed to publish ride completion event", err)
	}

	return finalFare, nil
}

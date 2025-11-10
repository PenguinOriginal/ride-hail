package admin

import (
	"context"
	"fmt"
	"ride-hail/internal/admin-service/repository"
	utils "ride-hail/internal/driver-service/utils"
	"ride-hail/internal/logger"
	"ride-hail/internal/models"
	"ride-hail/internal/rabbitmq"
)

type AdminServiceInterface interface {
	RegisterDriver(ctx context.Context, user *models.User, driver *models.Driver) error
	VerifyDriver(ctx context.Context, driverID string) error
	GetAllDrivers(ctx context.Context) ([]*models.Driver, error)
	GetDriverByID(ctx context.Context, driverID string) (*models.Driver, error)
}

type AdminService struct {
	log  *logger.Logger
	repo repository.AdminRepositoryInterface
	mq   *rabbitmq.RabbitMQService
}

func NewAdminService(mq *rabbitmq.RabbitMQService, repo repository.AdminRepositoryInterface, log *logger.Logger) *AdminService {
	return &AdminService{
		log:  log.WithAction("admin_service"),
		repo: repo,
		mq:   mq,
	}
}

func (s *AdminService) RegisterDriver(ctx context.Context, user *models.User, driver *models.Driver) error {
	s.log.Info("Admin registering new driver", logger.F("email", user.Email))

	// Validation
	if err := utils.ValidateEmail(user.Email); err != nil {
		return fmt.Errorf("invalid email: %w", err)
	}

	if err := utils.ValidateLicenseNumber(driver.LicenseNumber); err != nil {
		return fmt.Errorf("invalid license number: %w", err)
	}

	if err := utils.ValidateVehicleType(driver.VehicleType); err != nil {
		return fmt.Errorf("invalid vehicle type: %w", err)
	}

	// Set default values
	user.Role = models.UserRoleDriver
	user.Status = models.UserStatusActive
	driver.Status = models.DriverStatusOffline
	driver.IsVerified = false // Admin can verify later
	driver.Rating = 5.0

	// Register driver through repository
	if err := s.repo.RegisterUserAndDriver(ctx, user, driver); err != nil {
		s.log.Error("Failed to register user and driver in DB", err)
		return err
	}

	// Publish driver registration event
	eventData := []byte(fmt.Sprintf(`{"driver_id": "%s", "email": "%s", "vehicle_type":"%s", "registered_by": "admin"}`,
		driver.ID, user.Email, driver.VehicleType))

	if err := s.mq.Publish("driver_topic", "driver_registered", eventData); err != nil {
		s.log.Error("failed to publish driver registered event", err)
		return fmt.Errorf("driver registered in DB but failed to notify services: %w", err)
	}

	s.log.Info("Driver successfully registered by admin", logger.F("driver_id", driver.ID))
	return nil
}

func (s *AdminService) VerifyDriver(ctx context.Context, driverID string) error {
	s.log.Info("Admin verifying driver", logger.F("driver_id", driverID))

	if err := utils.ValidateDriverID(driverID); err != nil {
		return fmt.Errorf("invalid driver ID: %w", err)
	}

	// Check if driver exists
	driver, err := s.repo.GetDriverByID(ctx, driverID)
	if err != nil {
		s.log.Error("Failed to get driver for verification", err)
		return fmt.Errorf("driver %s not found: %w", driverID, err)
	}

	if driver.IsVerified {
		return fmt.Errorf("driver %s is already verified", driverID)
	}

	if err := s.repo.VerifyDriver(ctx, driverID); err != nil {
		s.log.Error("Failed to verify driver in DB", err)
		return err
	}

	// Publish driver verification event
	eventData := []byte(fmt.Sprintf(`{"driver_id": "%s", "verified_by": "admin"}`, driverID))
	if err := s.mq.Publish("driver_topic", "driver_verified", eventData); err != nil {
		s.log.Error("failed to publish driver verified event", err)
		// Don't fail the operation if event publishing fails
	}

	s.log.Info("Driver successfully verified by admin", logger.F("driver_id", driverID))
	return nil
}

func (s *AdminService) GetAllDrivers(ctx context.Context) ([]*models.Driver, error) {
	s.log.Info("Admin getting all drivers")

	drivers, err := s.repo.GetAllDrivers(ctx)
	if err != nil {
		s.log.Error("Failed to get all drivers", err)
		return nil, err
	}

	s.log.Info("Successfully retrieved all drivers", logger.F("count", len(drivers)))
	return drivers, nil
}

func (s *AdminService) GetDriverByID(ctx context.Context, driverID string) (*models.Driver, error) {
	s.log.Info("Admin getting driver by ID", logger.F("driver_id", driverID))

	if err := utils.ValidateDriverID(driverID); err != nil {
		return nil, fmt.Errorf("invalid driver ID: %w", err)
	}

	driver, err := s.repo.GetDriverByID(ctx, driverID)
	if err != nil {
		s.log.Error("Failed to get driver by ID", err)
		return nil, err
	}

	return driver, nil
}

package admin

import (
	"context"
	"fmt"
	"time"

	"ride-hail/internal/admin-service/repository"
	"ride-hail/internal/auth"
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
	GetSystemOverview(ctx context.Context) (*SystemOverview, error)
	GetActiveRides(ctx context.Context, limit, offset int) (*ActiveRidesResponse, error)
	RegisterPassenger(ctx context.Context, email, password, firstName, lastName, phone string) (*models.User, error)
	AuthenticatePassenger(ctx context.Context, email, password string) (*models.User, string, error)
	AuthenticateDriver(ctx context.Context, email, password string) (*models.User, *models.Driver, string, int64, error)
}

type SystemOverview struct {
	Timestamp          string                       `json:"timestamp"`
	Metrics            repository.SystemMetrics     `json:"metrics"`
	DriverDistribution map[string]int               `json:"driver_distribution"`
	Hotspots           []repository.LocationHotspot `json:"hotspots"`
}

type ActiveRidesResponse struct {
	Rides      []repository.ActiveRide `json:"rides"`
	TotalCount int                     `json:"total_count"`
	Page       int                     `json:"page"`
	PageSize   int                     `json:"page_size"`
}

type AdminService struct {
	log        *logger.Logger
	repo       repository.AdminRepositoryInterface
	mq         *rabbitmq.RabbitMQService
	jwtService *auth.JWTService
}

func NewAdminService(mq *rabbitmq.RabbitMQService, repo repository.AdminRepositoryInterface, jwtService *auth.JWTService, log *logger.Logger) *AdminService {
	return &AdminService{
		log:        log.WithAction("admin_service"),
		repo:       repo,
		mq:         mq,
		jwtService: jwtService,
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

	// Hash password
	hashedPassword, err := utils.HashPassword(user.PasswordHash)
	if err != nil {
		return fmt.Errorf("failed to hash password: %w", err)
	}
	user.PasswordHash = hashedPassword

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

func (s *AdminService) GetSystemOverview(ctx context.Context) (*SystemOverview, error) {
	s.log.Info("Admin getting system overview")

	// Получаем статистику из репозитория
	stats, err := s.repo.GetSystemStatistics(ctx)
	if err != nil {
		s.log.Error("Failed to get system statistics", err)
		return nil, fmt.Errorf("failed to get system statistics: %w", err)
	}

	overview := &SystemOverview{
		Timestamp:          time.Now().Format(time.RFC3339),
		Metrics:            *stats,
		DriverDistribution: make(map[string]int),
		Hotspots:           []repository.LocationHotspot{},
	}

	// Получаем распределение водителей по типам транспорта
	distribution, err := s.repo.GetDriverDistribution(ctx)
	if err != nil {
		s.log.Error("Failed to get driver distribution", err)
		// Не возвращаем ошибку, просто логируем
		overview.DriverDistribution = map[string]int{
			"ECONOMY": 0,
			"PREMIUM": 0,
			"XL":      0,
		}
	} else {
		overview.DriverDistribution = distribution
	}

	// Получаем горячие точки
	hotspots, err := s.repo.GetLocationHotspots(ctx, 5) // топ 5 локаций
	if err != nil {
		s.log.Error("Failed to get location hotspots", err)
		// Не возвращаем ошибку, просто логируем
		overview.Hotspots = []repository.LocationHotspot{}
	} else {
		overview.Hotspots = hotspots
	}

	return overview, nil
}

func (s *AdminService) GetActiveRides(ctx context.Context, limit, offset int) (*ActiveRidesResponse, error) {
	s.log.Info("Admin getting active rides",
		logger.F("limit", limit),
		logger.F("offset", offset))

	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}

	activeRides, totalCount, err := s.repo.GetActiveRides(ctx, limit, offset)
	if err != nil {
		s.log.Error("Failed to get active rides", err)
		return nil, fmt.Errorf("failed to get active rides: %w", err)
	}

	response := &ActiveRidesResponse{
		Rides:      activeRides,
		TotalCount: totalCount,
		Page:       (offset / limit) + 1,
		PageSize:   limit,
	}

	return response, nil
}

// RegisterPassenger registers a new passenger
func (s *AdminService) RegisterPassenger(ctx context.Context, email, password, firstName, lastName, phone string) (*models.User, error) {
	s.log.Info("Registering new passenger",
		logger.F("email", email),
		logger.F("first_name", firstName),
		logger.F("last_name", lastName))

	// Валидация email
	if !utils.IsValidEmail(email) {
		return nil, fmt.Errorf("invalid email format")
	}

	// Проверяем, не существует ли уже пользователь
	existingUser, err := s.repo.GetUserByEmail(ctx, email)
	if err == nil && existingUser != nil {
		return nil, fmt.Errorf("user with email %s already exists", email)
	}

	// Хешируем пароль
	hashedPassword, err := utils.HashPassword(password)
	if err != nil {
		s.log.Error("Failed to hash password", err)
		return nil, fmt.Errorf("failed to hash password: %w", err)
	}

	// Создаем пользователя
	user := &models.User{
		Email:        email,
		Role:         models.UserRolePassenger,
		Status:       models.UserStatusActive,
		PasswordHash: hashedPassword,
		// Attrs можно использовать для хранения имени и телефона в JSON
		Attrs: []byte(fmt.Sprintf(`{"first_name": "%s", "last_name": "%s", "phone": "%s"}`, firstName, lastName, phone)),
	}

	// Сохраняем в репозиторий
	err = s.repo.CreateUser(ctx, user)
	if err != nil {
		s.log.Error("Failed to create passenger", err, logger.F("email", email))
		return nil, fmt.Errorf("failed to create passenger: %w", err)
	}

	s.log.Info("Passenger registered successfully", logger.F("user_id", user.ID))
	return user, nil
}

// AuthenticatePassenger authenticates a passenger and returns user and token
func (s *AdminService) AuthenticatePassenger(ctx context.Context, email, password string) (*models.User, string, error) {
	s.log.Info("Authenticating passenger", logger.F("email", email))

	// Получаем пользователя по email
	user, err := s.repo.GetUserByEmail(ctx, email)
	if err != nil {
		s.log.Error("Failed to find passenger", err, logger.F("email", email))
		return nil, "", fmt.Errorf("invalid credentials")
	}

	// Проверяем, что это пассажир
	if user.Role != models.UserRolePassenger {
		s.log.Error("User is not a passenger", fmt.Errorf("wrong role: %s", user.Role), logger.F("email", email))
		return nil, "", fmt.Errorf("invalid credentials")
	}

	// Проверяем пароль
	if !utils.CheckPassword(password, user.PasswordHash) {
		s.log.Error("Invalid password", fmt.Errorf("password mismatch"), logger.F("email", email))
		return nil, "", fmt.Errorf("invalid credentials")
	}

	// Создаем JWT токен (24 часа)
	token, err := s.jwtService.GenerateToken(user.ID, "", string(user.Role), user.Email, 24*time.Hour)
	if err != nil {
		s.log.Error("Failed to generate token", err, logger.F("user_id", user.ID))
		return nil, "", fmt.Errorf("failed to generate token: %w", err)
	}

	s.log.Info("Passenger authenticated successfully", logger.F("user_id", user.ID))
	return user, token, nil
}

// AuthenticateDriver authenticates a driver and returns user, driver, token, and expires time
func (s *AdminService) AuthenticateDriver(ctx context.Context, email, password string) (*models.User, *models.Driver, string, int64, error) {
	s.log.Info("Authenticating driver", logger.F("email", email))

	// Получаем пользователя по email
	user, err := s.repo.GetUserByEmail(ctx, email)
	if err != nil {
		s.log.Error("Failed to find user", err, logger.F("email", email))
		return nil, nil, "", 0, fmt.Errorf("invalid credentials")
	}

	// Проверяем, что это водитель
	if user.Role != models.UserRoleDriver {
		s.log.Error("User is not a driver", fmt.Errorf("wrong role: %s", user.Role), logger.F("email", email))
		return nil, nil, "", 0, fmt.Errorf("invalid credentials")
	}

	// Проверяем пароль
	if !utils.CheckPassword(password, user.PasswordHash) {
		s.log.Error("Invalid password", fmt.Errorf("password mismatch"), logger.F("email", email))
		return nil, nil, "", 0, fmt.Errorf("invalid credentials")
	}

	// Получаем информацию о водителе
	driver, err := s.repo.GetDriverByUserID(ctx, user.ID)
	if err != nil {
		s.log.Error("Failed to get driver info", err, logger.F("user_id", user.ID))
		return nil, nil, "", 0, fmt.Errorf("failed to retrieve driver information")
	}

	// Создаем JWT токен (24 часа)
	expiresIn := int64(24 * 60 * 60) // 24 hours in seconds
	token, err := s.jwtService.GenerateToken(user.ID, driver.ID, string(user.Role), user.Email, time.Duration(expiresIn)*time.Second)
	if err != nil {
		s.log.Error("Failed to generate token", err, logger.F("user_id", user.ID))
		return nil, nil, "", 0, fmt.Errorf("failed to generate token: %w", err)
	}

	s.log.Info("Driver authenticated successfully", logger.F("user_id", user.ID), logger.F("driver_id", driver.ID))
	return user, driver, token, expiresIn, nil
}

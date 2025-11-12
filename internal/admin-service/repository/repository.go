package repository

import (
	"context"
	"fmt"
	"ride-hail/internal/database"
	"ride-hail/internal/logger"
	"ride-hail/internal/models"
)

type AdminRepositoryInterface interface {
	RegisterUserAndDriver(ctx context.Context, user *models.User, driver *models.Driver) error
	VerifyDriver(ctx context.Context, driverID string) error
	GetDriverByID(ctx context.Context, driverID string) (*models.Driver, error)
	GetAllDrivers(ctx context.Context) ([]*models.Driver, error)
	GetUserByDriverID(ctx context.Context, driverID string) (*models.User, error)
	GetDriverByUserID(ctx context.Context, userID string) (*models.Driver, error)
	GetSystemStatistics(ctx context.Context) (*SystemMetrics, error)
	GetDriverDistribution(ctx context.Context) (map[string]int, error)
	GetLocationHotspots(ctx context.Context, limit int) ([]LocationHotspot, error)
	GetActiveRides(ctx context.Context, limit, offset int) ([]ActiveRide, int, error)
	CreateUser(ctx context.Context, user *models.User) error
	GetUserByEmail(ctx context.Context, email string) (*models.User, error)
}

// Импортируем типы из service пакета
type SystemMetrics struct {
	ActiveRides                int     `json:"active_rides"`
	AvailableDrivers           int     `json:"available_drivers"`
	BusyDrivers                int     `json:"busy_drivers"`
	TotalRidesToday            int     `json:"total_rides_today"`
	TotalRevenueToday          float64 `json:"total_revenue_today"`
	AverageWaitTimeMinutes     float64 `json:"average_wait_time_minutes"`
	AverageRideDurationMinutes float64 `json:"average_ride_duration_minutes"`
	CancellationRate           float64 `json:"cancellation_rate"`
}

type LocationHotspot struct {
	Location       string `json:"location"`
	ActiveRides    int    `json:"active_rides"`
	WaitingDrivers int    `json:"waiting_drivers"`
}

type ActiveRide struct {
	RideID                string          `json:"ride_id"`
	RideNumber            string          `json:"ride_number"`
	Status                string          `json:"status"`
	PassengerID           string          `json:"passenger_id"`
	DriverID              string          `json:"driver_id,omitempty"`
	PickupAddress         string          `json:"pickup_address"`
	DestinationAddress    string          `json:"destination_address"`
	StartedAt             string          `json:"started_at"`
	EstimatedCompletion   string          `json:"estimated_completion"`
	CurrentDriverLocation *DriverLocation `json:"current_driver_location,omitempty"`
	DistanceCompletedKm   float64         `json:"distance_completed_km"`
	DistanceRemainingKm   float64         `json:"distance_remaining_km"`
}

type DriverLocation struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

type AdminRepository struct {
	db  *database.DB
	log *logger.Logger
}

func NewAdminRepository(db *database.DB, log *logger.Logger) *AdminRepository {
	return &AdminRepository{
		db:  db,
		log: log.WithAction("admin_repository"),
	}
}

func (r *AdminRepository) RegisterUserAndDriver(ctx context.Context, user *models.User, driver *models.Driver) error {
	log := r.log.WithAction("RegisterUserAndDriver")

	tx, err := r.db.Pool.Begin(ctx)
	if err != nil {
		r.log.Error("Error to begin transaction", err)
		return fmt.Errorf("could not start transaction: %w", err)
	}

	defer func() {
		if r := recover(); r != nil || err != nil {
			if rbErr := tx.Rollback(ctx); rbErr != nil {
				log.Error("Failed to rollback transaction", rbErr)
			}
		}
	}()

	// Insert user
	queryUser := `INSERT INTO users (email, role, password_hash, status)
		VALUES($1, $2, $3, $4) RETURNING id`

	err = tx.QueryRow(ctx, queryUser, user.Email, user.Role, user.PasswordHash, user.Status).Scan(&user.ID)
	if err != nil {
		log.Error("Error insert user", err, logger.F("email", user.Email))
		return err
	}

	// Use same ID for driver
	driver.ID = user.ID

	// Insert driver
	queryDriver := `
		INSERT INTO drivers(id, license_number, vehicle_type, vehicle_attrs, status, is_verified, rating) 
		VALUES ($1, $2, $3, $4, $5, $6, $7)`

	_, err = tx.Exec(ctx, queryDriver,
		driver.ID,
		driver.LicenseNumber,
		driver.VehicleType,
		driver.VehicleAttrs,
		driver.Status,
		driver.IsVerified,
		driver.Rating,
	)
	if err != nil {
		log.Error("Failed to insert driver", err, logger.F("driver_id", driver.ID))
		return err
	}

	if err = tx.Commit(ctx); err != nil {
		log.Error("Failed to commit transaction", err)
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	log.Info("Successfully registered user and driver via admin", logger.F("driver_id", driver.ID))
	return nil
}

func (r *AdminRepository) VerifyDriver(ctx context.Context, driverID string) error {
	query := `UPDATE drivers SET is_verified = true, updated_at = NOW() WHERE id = $1`

	result, err := r.db.Pool.Exec(ctx, query, driverID)
	if err != nil {
		r.log.Error("Failed to verify driver", err, logger.F("driver_id", driverID))
		return err
	}

	rowsAffected := result.RowsAffected()
	if rowsAffected == 0 {
		return fmt.Errorf("driver with ID %s not found", driverID)
	}

	r.log.Info("Driver successfully verified", logger.F("driver_id", driverID))
	return nil
}

func (r *AdminRepository) GetDriverByID(ctx context.Context, driverID string) (*models.Driver, error) {
	query := `
		SELECT id, created_at, updated_at, license_number, vehicle_type, vehicle_attrs, 
			   rating, total_rides, total_earnings, status, is_verified
		FROM drivers 
		WHERE id = $1`

	var driver models.Driver
	err := r.db.Pool.QueryRow(ctx, query, driverID).Scan(
		&driver.ID,
		&driver.CreatedAt,
		&driver.UpdatedAt,
		&driver.LicenseNumber,
		&driver.VehicleType,
		&driver.VehicleAttrs,
		&driver.Rating,
		&driver.TotalRides,
		&driver.TotalEarnings,
		&driver.Status,
		&driver.IsVerified,
	)
	if err != nil {
		r.log.Error("Failed to get driver by ID", err, logger.F("driver_id", driverID))
		return nil, fmt.Errorf("driver with ID %s not found: %w", driverID, err)
	}

	return &driver, nil
}

func (r *AdminRepository) GetAllDrivers(ctx context.Context) ([]*models.Driver, error) {
	query := `
		SELECT d.id, d.created_at, d.updated_at, d.license_number, d.vehicle_type, d.vehicle_attrs,
			   d.rating, d.total_rides, d.total_earnings, d.status, d.is_verified,
			   u.email
		FROM drivers d
		JOIN users u ON d.id = u.id
		ORDER BY d.created_at DESC`

	rows, err := r.db.Pool.Query(ctx, query)
	if err != nil {
		r.log.Error("Failed to get all drivers", err)
		return nil, err
	}
	defer rows.Close()

	var drivers []*models.Driver
	for rows.Next() {
		var driver models.Driver
		var email string

		err := rows.Scan(
			&driver.ID,
			&driver.CreatedAt,
			&driver.UpdatedAt,
			&driver.LicenseNumber,
			&driver.VehicleType,
			&driver.VehicleAttrs,
			&driver.Rating,
			&driver.TotalRides,
			&driver.TotalEarnings,
			&driver.Status,
			&driver.IsVerified,
			&email,
		)
		if err != nil {
			r.log.Error("Failed to scan driver row", err)
			continue
		}

		drivers = append(drivers, &driver)
	}

	if err = rows.Err(); err != nil {
		r.log.Error("Error iterating over driver rows", err)
		return nil, err
	}

	r.log.Info("Successfully retrieved all drivers", logger.F("count", len(drivers)))
	return drivers, nil
}

func (r *AdminRepository) GetUserByDriverID(ctx context.Context, driverID string) (*models.User, error) {
	query := `
		SELECT id, created_at, updated_at, email, role, status, password_hash, attrs
		FROM users 
		WHERE id = $1`

	var user models.User
	err := r.db.Pool.QueryRow(ctx, query, driverID).Scan(
		&user.ID,
		&user.CreatedAt,
		&user.UpdatedAt,
		&user.Email,
		&user.Role,
		&user.Status,
		&user.PasswordHash,
		&user.Attrs,
	)
	if err != nil {
		r.log.Error("Failed to get user by driver ID", err, logger.F("driver_id", driverID))
		return nil, fmt.Errorf("user with driver ID %s not found: %w", driverID, err)
	}

	return &user, nil
}

// GetDriverByUserID retrieves driver by user ID
func (r *AdminRepository) GetDriverByUserID(ctx context.Context, userID string) (*models.Driver, error) {
	query := `
		SELECT id, created_at, updated_at, license_number, vehicle_type, vehicle_attrs, 
			   rating, total_rides, total_earnings, status, is_verified
		FROM drivers 
		WHERE id = $1`

	var driver models.Driver
	err := r.db.Pool.QueryRow(ctx, query, userID).Scan(
		&driver.ID,
		&driver.CreatedAt,
		&driver.UpdatedAt,
		&driver.LicenseNumber,
		&driver.VehicleType,
		&driver.VehicleAttrs,
		&driver.Rating,
		&driver.TotalRides,
		&driver.TotalEarnings,
		&driver.Status,
		&driver.IsVerified,
	)
	if err != nil {
		r.log.Error("Failed to get driver by user ID", err, logger.F("user_id", userID))
		return nil, fmt.Errorf("driver with user ID %s not found: %w", userID, err)
	}

	return &driver, nil
}

func (r *AdminRepository) GetSystemStatistics(ctx context.Context) (*SystemMetrics, error) {
	r.log.Info("Getting system statistics")

	query := `
	WITH driver_stats AS (
		SELECT 
			COUNT(*) FILTER (WHERE status = 'AVAILABLE') as available_drivers,
			COUNT(*) FILTER (WHERE status = 'BUSY') as busy_drivers
		FROM drivers
	),
	ride_stats AS (
		SELECT 
			COUNT(*) FILTER (WHERE status IN ('REQUESTED', 'MATCHED', 'EN_ROUTE', 'IN_PROGRESS')) as active_rides,
			COUNT(*) FILTER (WHERE status IN ('REQUESTED', 'MATCHED', 'EN_ROUTE', 'IN_PROGRESS', 'COMPLETED') 
				AND created_at >= CURRENT_DATE) as total_rides_today,
			COALESCE(SUM(COALESCE(final_fare, estimated_fare)) FILTER (WHERE status = 'COMPLETED' 
				AND completed_at >= CURRENT_DATE), 0) as total_revenue_today,
			COALESCE(AVG(EXTRACT(EPOCH FROM (completed_at - started_at))/60) FILTER (WHERE status = 'COMPLETED' 
				AND completed_at >= CURRENT_DATE), 0) as avg_ride_duration,
			CASE WHEN COUNT(*) FILTER (WHERE created_at >= CURRENT_DATE) > 0 
				THEN (COUNT(*) FILTER (WHERE status = 'CANCELLED' AND created_at >= CURRENT_DATE)::float / 
					  COUNT(*) FILTER (WHERE created_at >= CURRENT_DATE)::float)
				ELSE 0 
			END as cancellation_rate
		FROM rides
	)
	SELECT 
		COALESCE(rs.active_rides, 0),
		COALESCE(ds.available_drivers, 0),
		COALESCE(ds.busy_drivers, 0),
		COALESCE(rs.total_rides_today, 0),
		COALESCE(rs.total_revenue_today, 0),
		5.0, -- placeholder for average wait time
		COALESCE(rs.avg_ride_duration, 0),
		COALESCE(rs.cancellation_rate, 0)
	FROM driver_stats ds, ride_stats rs;`

	var metrics SystemMetrics
	err := r.db.Pool.QueryRow(ctx, query).Scan(
		&metrics.ActiveRides,
		&metrics.AvailableDrivers,
		&metrics.BusyDrivers,
		&metrics.TotalRidesToday,
		&metrics.TotalRevenueToday,
		&metrics.AverageWaitTimeMinutes,
		&metrics.AverageRideDurationMinutes,
		&metrics.CancellationRate,
	)

	if err != nil {
		r.log.Error("Failed to get system statistics", err)
		return nil, fmt.Errorf("failed to query system statistics: %w", err)
	}

	return &metrics, nil
}

func (r *AdminRepository) GetDriverDistribution(ctx context.Context) (map[string]int, error) {
	r.log.Info("Getting driver distribution")

	query := `
	SELECT vehicle_type, COUNT(*) as count
	FROM drivers
	GROUP BY vehicle_type;`

	rows, err := r.db.Pool.Query(ctx, query)
	if err != nil {
		r.log.Error("Failed to query driver distribution", err)
		return nil, fmt.Errorf("failed to query driver distribution: %w", err)
	}
	defer rows.Close()

	distribution := make(map[string]int)
	// Инициализируем нулевыми значениями
	distribution["ECONOMY"] = 0
	distribution["PREMIUM"] = 0
	distribution["XL"] = 0

	for rows.Next() {
		var vehicleType string
		var count int
		if err := rows.Scan(&vehicleType, &count); err != nil {
			r.log.Error("Failed to scan driver distribution row", err)
			continue
		}
		distribution[vehicleType] = count
	}

	if err := rows.Err(); err != nil {
		r.log.Error("Error iterating driver distribution rows", err)
		return nil, fmt.Errorf("error iterating driver distribution: %w", err)
	}

	return distribution, nil
}

func (r *AdminRepository) GetLocationHotspots(ctx context.Context, limit int) ([]LocationHotspot, error) {
	r.log.Info("Getting location hotspots", logger.F("limit", limit))

	// Get popular pickup locations from coordinate data
	query := `
	SELECT 
		c.address as location,
		COUNT(*) FILTER (WHERE r.status IN ('REQUESTED', 'MATCHED', 'EN_ROUTE', 'IN_PROGRESS')) as active_rides,
		COUNT(DISTINCT dr.id) FILTER (WHERE dr.status = 'AVAILABLE') as waiting_drivers
	FROM coordinates c
	JOIN rides r ON r.pickup_coordinate_id = c.id
	LEFT JOIN drivers dr ON ST_DWithin(
		(SELECT geom FROM coordinates dc WHERE dc.entity_id = dr.id AND dc.entity_type = 'driver' AND dc.is_current = true),
		c.geom,
		1000 -- 1км радиус
	) AND dr.status = 'AVAILABLE'
	WHERE c.address IS NOT NULL 
		AND c.address != ''
		AND r.created_at >= CURRENT_DATE - INTERVAL '7 days'
	GROUP BY c.address
	HAVING COUNT(*) > 0
	ORDER BY active_rides DESC, waiting_drivers DESC
	LIMIT $1;`

	rows, err := r.db.Pool.Query(ctx, query, limit)
	if err != nil {
		r.log.Error("Failed to query location hotspots", err)
		return nil, fmt.Errorf("failed to query location hotspots: %w", err)
	}
	defer rows.Close()

	var hotspots []LocationHotspot
	for rows.Next() {
		var hotspot LocationHotspot
		if err := rows.Scan(&hotspot.Location, &hotspot.ActiveRides, &hotspot.WaitingDrivers); err != nil {
			r.log.Error("Failed to scan hotspot row", err)
			continue
		}
		hotspots = append(hotspots, hotspot)
	}

	if err := rows.Err(); err != nil {
		r.log.Error("Error iterating hotspot rows", err)
		return nil, fmt.Errorf("error iterating hotspots: %w", err)
	}

	// Если нет данных, возвращаем пустой массив
	if len(hotspots) == 0 {
		return []LocationHotspot{}, nil
	}

	return hotspots, nil
}

func (r *AdminRepository) GetActiveRides(ctx context.Context, limit, offset int) ([]ActiveRide, int, error) {
	r.log.Info("Getting active rides", logger.F("limit", limit), logger.F("offset", offset))

	// Сначала получаем общее количество
	countQuery := `
	SELECT COUNT(*) 
	FROM rides r
	WHERE r.status IN ('REQUESTED', 'MATCHED', 'EN_ROUTE', 'IN_PROGRESS');`

	var totalCount int
	err := r.db.Pool.QueryRow(ctx, countQuery).Scan(&totalCount)
	if err != nil {
		r.log.Error("Failed to count active rides", err)
		return nil, 0, fmt.Errorf("failed to count active rides: %w", err)
	}

	// Если нет активных поездок, возвращаем пустой список
	if totalCount == 0 {
		return []ActiveRide{}, 0, nil
	}

	// Get active rides with proper coordinate joins and PostGIS distance calculations
	query := `
	SELECT 
		r.id as ride_id,
		r.ride_number,
		r.status,
		r.passenger_id,
		COALESCE(r.driver_id::text, '') as driver_id,
		COALESCE(pc.address, '') as pickup_address,
		COALESCE(dc.address, '') as destination_address,
		COALESCE(r.started_at, r.created_at) as started_at,
		COALESCE(r.created_at + INTERVAL '15 minutes', NOW() + INTERVAL '15 minutes') as estimated_completion,
		COALESCE(drc.latitude, pc.latitude) as current_lat,
		COALESCE(drc.longitude, pc.longitude) as current_lng,
		COALESCE(
			ST_Distance(
				pc.geom::geography,
				drc.geom::geography
			) / 1000.0,
			0
		) as distance_completed_km,
		COALESCE(
			ST_Distance(
				drc.geom::geography,
				dc.geom::geography
			) / 1000.0,
			0
		) as distance_remaining_km
	FROM rides r
	LEFT JOIN coordinates pc ON pc.id = r.pickup_coordinate_id
	LEFT JOIN coordinates dc ON dc.id = r.destination_coordinate_id
	LEFT JOIN coordinates drc ON drc.entity_id = r.driver_id 
		AND drc.entity_type = 'driver' 
		AND drc.is_current = true
	WHERE r.status IN ('REQUESTED', 'MATCHED', 'EN_ROUTE', 'IN_PROGRESS')
	ORDER BY r.created_at DESC
	LIMIT $1 OFFSET $2;`

	rows, err := r.db.Pool.Query(ctx, query, limit, offset)
	if err != nil {
		r.log.Error("Failed to query active rides", err)
		return nil, totalCount, fmt.Errorf("failed to query active rides: %w", err)
	}
	defer rows.Close()

	var rides []ActiveRide
	for rows.Next() {
		var ride ActiveRide
		var currentLat, currentLng float64
		var startedAt, estimatedCompletion interface{} // time.Time или string

		err := rows.Scan(
			&ride.RideID,
			&ride.RideNumber,
			&ride.Status,
			&ride.PassengerID,
			&ride.DriverID,
			&ride.PickupAddress,
			&ride.DestinationAddress,
			&startedAt,
			&estimatedCompletion,
			&currentLat,
			&currentLng,
			&ride.DistanceCompletedKm,
			&ride.DistanceRemainingKm,
		)

		if err != nil {
			r.log.Error("Failed to scan active ride row", err)
			continue
		}

		// Конвертируем времена в строки
		ride.StartedAt = fmt.Sprintf("%v", startedAt)
		ride.EstimatedCompletion = fmt.Sprintf("%v", estimatedCompletion)

		// Добавляем текущую локацию водителя если есть
		if currentLat != 0 && currentLng != 0 {
			ride.CurrentDriverLocation = &DriverLocation{
				Latitude:  currentLat,
				Longitude: currentLng,
			}
		}

		rides = append(rides, ride)
	}

	if err := rows.Err(); err != nil {
		r.log.Error("Error iterating active rides rows", err)
		return nil, totalCount, fmt.Errorf("error iterating active rides: %w", err)
	}

	return rides, totalCount, nil
}

// CreateUser creates a new user in the database
func (r *AdminRepository) CreateUser(ctx context.Context, user *models.User) error {
	r.log.Info("Creating new user", logger.F("email", user.Email))

	query := `
		INSERT INTO users (email, role, status, password_hash, attrs)
		VALUES ($1, $2, $3, $4, $5) RETURNING id
	`

	err := r.db.Pool.QueryRow(ctx, query,
		user.Email,
		string(user.Role),
		string(user.Status),
		user.PasswordHash,
		user.Attrs,
	).Scan(&user.ID)

	if err != nil {
		r.log.Error("Failed to create user", err, logger.F("email", user.Email))
		return fmt.Errorf("failed to create user: %w", err)
	}

	r.log.Info("User created successfully", logger.F("user_id", user.ID))
	return nil
}

// GetUserByEmail retrieves user by email
func (r *AdminRepository) GetUserByEmail(ctx context.Context, email string) (*models.User, error) {
	r.log.Info("Getting user by email", logger.F("email", email))

	query := `
		SELECT id, created_at, updated_at, email, role, status, password_hash, attrs
		FROM users
		WHERE email = $1
	`

	user := &models.User{}
	err := r.db.Pool.QueryRow(ctx, query, email).Scan(
		&user.ID,
		&user.CreatedAt,
		&user.UpdatedAt,
		&user.Email,
		&user.Role,
		&user.Status,
		&user.PasswordHash,
		&user.Attrs,
	)

	if err != nil {
		r.log.Error("Failed to get user by email", err, logger.F("email", email))
		return nil, fmt.Errorf("user not found: %w", err)
	}

	return user, nil
}

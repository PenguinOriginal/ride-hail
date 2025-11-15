package driveRepo

import (
	"context"
	"fmt"

	"ride-hail/internal/database"
	"ride-hail/internal/logger"
	"ride-hail/internal/models"
)

type DriverRepositoryInterface interface {
	UpdateDriverStatus(ctx context.Context, driverID string, status models.DriverStatus) error
	UpdateCurrentCoordinate(ctx context.Context, driverID string, coordinat *models.Coordinate) error
	InsertLocationHistory(ctx context.Context, driverID string, history *models.LocationHistory) error
	FindNearbyDrivers(ctx context.Context, lat, lng float64, vehicleType models.VehicleType, radiusKM float64) ([]*models.NearbyDriver, error)
	StartDriverSession(ctx context.Context, driverID string) (*models.DriverSession, error)
	EndDriverSession(ctx context.Context, sessionID, driverID string) (*models.DriverSession, error)
	GetDriverByID(ctx context.Context, driverID string) (*models.Driver, error)
	GetUserAndDriverByEmail(ctx context.Context, email string) (*models.User, *models.Driver, error)
	VerifyDriver(ctx context.Context, driverID string) error
	UpdateRideStatus(ctx context.Context, rideID string, status models.RideStatus) error
	CompleteRide(ctx context.Context, rideID string, finalFare float64) error
}

type DriverRepository struct {
	db  *database.DB
	log *logger.Logger
}

func NewDriverRepository(db *database.DB, log *logger.Logger) *DriverRepository {
	return &DriverRepository{
		db:  db,
		log: log.WithAction("driver_repository"),
	}
}

func (r *DriverRepository) RegisterUserAndDriver(ctx context.Context, user *models.User, driver *models.Driver) error {
	log := r.log.WithAction("RegisterUserAndDriver")

	tx, err := r.db.Pool.Begin(ctx)
	if err != nil {
		r.log.Error("Error to begin transaction", err)
		return fmt.Errorf("could not start transaction: %w", err)
	}

	
	queryUser := `INSERT INTO users (email, role, password_hash, status)
	VALUES($1, $2, $3, $4) RETURNING id
	`

	err = tx.QueryRow(ctx, queryUser, user.Email, user.Role, user.PasswordHash, user.Status).Scan(&user.ID)
	if err != nil {
		log.Error("Erorr insert user %w", err, logger.F("email", user.Email))
		return err
	}

	driver.ID = user.ID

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

	log.Info("Successfully registered user and driver", logger.F("driver_id", driver.ID))
	return nil
}

func (r *DriverRepository) UpdateDriverStatus(ctx context.Context, driverID string, status models.DriverStatus) error {
	queryStatus := `UPDATE drivers SET status = $1, updated_at = NOW() WHERE id = $2 `

	result, err := r.db.Pool.Exec(ctx, queryStatus, status, driverID)
	if err != nil {
		r.log.Error("Failed to update driver status", err, logger.F("driver_id", driverID), logger.F("status", status))
		return err
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("driver not found or status already set for ID: %s", driverID)
	}
	r.log.Debug("Driver status Updated", logger.F("driver_status", status), logger.F("driver_id", driverID))
	return nil
}

func (r *DriverRepository) UpdateCurrentCoordinate(ctx context.Context, driverID string, coordinat *models.Coordinate) error {
	query := `INSERT INTO coordinates (entity_id, entity_type, address, latitude, longitude, is_current)
	VALUES ($1, $2, $3, $4, $5, $6)
	ON CONFLICT (entity_id, entity_type) WHERE is_current = true
	DO UPDATE SET 
		address = EXCLUDED.address, 
		latitude = EXCLUDED.latitude,
		longitude = EXCLUDED.longitude,
		updated_at = NOW()
	RETURNING id, updated_at 
	`

	err := r.db.Pool.QueryRow(ctx, query, coordinat.EntityID, "driver", coordinat.Address, coordinat.Latitude, coordinat.Longitude, true).Scan(&coordinat.ID, &coordinat.UpdatedAt)
	if err != nil {
		r.log.Error("Failed to perform UPSERT for current coordinate", err, logger.F("entity_id", coordinat.EntityID))
		return err
	}
	return nil
}

func (r *DriverRepository) InsertLocationHistory(ctx context.Context, driverID string, history *models.LocationHistory) error {
	query := `
			INSERT INTO location_history(driver_id, latitude, longitude, recorded_at, accuracy_meters, speed_kmh, heading_degrees, ride_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id
		`

	// Convert empty string to nil for ride_id (nullable UUID)
	var rideID interface{}
	if history.RideID == "" {
		rideID = nil
	} else {
		rideID = history.RideID
	}

	err := r.db.Pool.QueryRow(ctx, query, history.DriverID, history.Latitude, history.Longitude, history.RecordedAt,
		history.AccuracyMeters, history.SpeedKMH, history.HeadingDegrees, rideID).Scan(&history.ID)
	if err != nil {
		r.log.Error("Failed to insert location history", err, logger.F("driver_id", history.DriverID))
		return err
	}
	return nil
}

func (r *DriverRepository) FindNearbyDrivers(ctx context.Context, lat, lng float64, vehicleType models.VehicleType, radiusKM float64) ([]*models.NearbyDriver, error) {
	query := `
SELECT d.id, d.license_number, d.vehicle_type, c.latitude, c.longitude, 
       d.status, d.is_verified, d.rating,
       ST_Distance(
         c.geom::geography,
         ST_SetSRID(ST_MakePoint($2, $1), 4326)::geography
       ) / 1000 as distance_km
FROM drivers d
INNER JOIN coordinates c ON c.entity_id = d.id 
  AND c.entity_type = 'driver' 
  AND c.is_current = true
WHERE d.status = $4
  AND d.vehicle_type = $3
  AND d.is_verified = true
  AND ST_DWithin(
        c.geom::geography,
        ST_SetSRID(ST_MakePoint($2, $1), 4326)::geography,
        $5 * 1000
      )
ORDER BY distance_km ASC, d.rating DESC
LIMIT 10;`

	rows, err := r.db.Pool.Query(ctx, query,
		lat,                          // $1
		lng,                          // $2
		vehicleType,                  // $3
		models.DriverStatusAvailable, // $4
		radiusKM)                     // $5
	if err != nil {
		r.log.Error("Failed to find nearby drivers", err)
		return nil, err
	}
	defer rows.Close()

	var drivers []*models.NearbyDriver
	for rows.Next() {
		var driver models.NearbyDriver
		if err := rows.Scan(&driver.ID, &driver.LicenseNumber, &driver.VehicleType,
			&driver.Latitude, &driver.Longitude, &driver.Status, &driver.IsVerified,
			&driver.Rating, &driver.DistanceKM); err != nil {
			r.log.Error("Failed to scan nearby driver row", err)
			return nil, err
		}
		drivers = append(drivers, &driver)
	}

	r.log.Debug("Found nearby drivers", logger.F("count", len(drivers)),
		logger.F("vehicle_type", vehicleType), logger.F("radius_km", radiusKM))
	return drivers, nil
}

func (r *DriverRepository) GetDriverByID(ctx context.Context, driverID string) (*models.Driver, error) {
	query := `
		SELECT id, created_at, updated_at, license_number, vehicle_type, vehicle_attrs, 
		       rating, total_rides, total_earnings, status, is_verified
		FROM drivers
		WHERE id = $1
	`

	var driver models.Driver
	err := r.db.Pool.QueryRow(ctx, query, driverID).Scan(&driver.ID, &driver.CreatedAt,
		&driver.UpdatedAt, &driver.LicenseNumber, &driver.VehicleType, &driver.VehicleAttrs,
		&driver.Rating, &driver.TotalRides, &driver.TotalEarnings, &driver.Status, &driver.IsVerified)
	if err != nil {
		r.log.Error("Failed to get driver by ID", err, logger.F("driver_id", driverID))
		return nil, err
	}

	return &driver, nil
}

func (r *DriverRepository) StartDriverSession(ctx context.Context, driverID string) (*models.DriverSession, error) {
	log := r.log.WithAction("StartDriverSession")

	query := `
		INSERT INTO driver_sessions (driver_id, started_at)
		VALUES ($1, NOW())
		RETURNING id, driver_id, started_at, ended_at, total_rides, total_earnings
	`

	var session models.DriverSession
	err := r.db.Pool.QueryRow(ctx, query, driverID).Scan(&session.ID, &session.DriverID,
		&session.StartedAt, &session.EndedAt, &session.TotalRides, &session.TotalEarnings)
	if err != nil {
		log.Error("Failed to start driver session", err, logger.F("driver_id", driverID))
		return nil, err
	}

	log.Info("Driver session started", logger.F("session_id", session.ID), logger.F("driver_id", driverID))
	return &session, nil
}

func (r *DriverRepository) EndDriverSession(ctx context.Context, sessionID, driverID string) (*models.DriverSession, error) {
	log := r.log.WithAction("EndDriverSession")

	query := `
		UPDATE driver_sessions
		SET ended_at = NOW()
		WHERE id = $1 AND driver_id = $2
		RETURNING id, driver_id, started_at, ended_at, total_rides, total_earnings
	`

	var session models.DriverSession
	err := r.db.Pool.QueryRow(ctx, query, sessionID, driverID).Scan(&session.ID, &session.DriverID,
		&session.StartedAt, &session.EndedAt, &session.TotalRides, &session.TotalEarnings)
	if err != nil {
		log.Error("Failed to end driver session", err, logger.F("session_id", sessionID), logger.F("driver_id", driverID))
		return nil, err
	}

	log.Info("Driver session ended", logger.F("session_id", session.ID), logger.F("driver_id", driverID))
	return &session, nil
}

// GetUserAndDriverByEmail получает пользователя и водителя по email
func (r *DriverRepository) GetUserAndDriverByEmail(ctx context.Context, email string) (*models.User, *models.Driver, error) {
	log := r.log.WithAction("GetUserAndDriverByEmail")

	query := `
		SELECT 
			u.id, u.created_at, u.updated_at, u.email, u.role, u.status, u.password_hash, u.attrs,
			d.id, d.created_at, d.updated_at, d.license_number, d.vehicle_type, d.vehicle_attrs,
			d.rating, d.total_rides, d.total_earnings, d.status, d.is_verified
		FROM users u
		INNER JOIN drivers d ON u.id = d.id
		WHERE u.email = $1 AND u.role = 'DRIVER'
	`

	var user models.User
	var driver models.Driver

	err := r.db.Pool.QueryRow(ctx, query, email).Scan(
		&user.ID, &user.CreatedAt, &user.UpdatedAt, &user.Email, &user.Role, &user.Status, &user.PasswordHash, &user.Attrs,
		&driver.ID, &driver.CreatedAt, &driver.UpdatedAt, &driver.LicenseNumber, &driver.VehicleType, &driver.VehicleAttrs,
		&driver.Rating, &driver.TotalRides, &driver.TotalEarnings, &driver.Status, &driver.IsVerified,
	)
	if err != nil {
		log.Error("Failed to get user and driver by email", err, logger.F("email", email))
		return nil, nil, err
	}

	log.Info("Successfully retrieved user and driver", logger.F("user_id", user.ID), logger.F("driver_id", driver.ID))
	return &user, &driver, nil
}

// VerifyDriver устанавливает водителя как верифицированного
func (r *DriverRepository) VerifyDriver(ctx context.Context, driverID string) error {
	log := r.log.WithAction("VerifyDriver")

	query := `UPDATE drivers SET is_verified = true, updated_at = NOW() WHERE id = $1`

	result, err := r.db.Pool.Exec(ctx, query, driverID)
	if err != nil {
		log.Error("Failed to verify driver", err, logger.F("driver_id", driverID))
		return err
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("driver not found: %s", driverID)
	}

	log.Info("Driver verified successfully", logger.F("driver_id", driverID))
	return nil
}
func (r *DriverRepository) UpdateRideStatus(ctx context.Context, rideID string, status models.RideStatus) error {
	query := `UPDATE rides SET status = $1, updated_at = NOW() WHERE id = $2`
	
	// Если статус IN_PROGRESS, обновляем также started_at
	if status == models.RideStatusInProgress {
		query = `UPDATE rides SET status = $1, started_at = NOW(), updated_at = NOW() WHERE id = $2`
	}

	result, err := r.db.Pool.Exec(ctx, query, status, rideID)
	if err != nil {
		r.log.Error("Failed to update ride status", err, logger.F("ride_id", rideID))
		return err
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("ride not found: %s", rideID)
	}
	return nil
}

// NEW: Завершает поездку и записывает финальную стоимость
func (r *DriverRepository) CompleteRide(ctx context.Context, rideID string, finalFare float64) error {
	query := `
		UPDATE rides 
		SET status = 'COMPLETED', 
			completed_at = NOW(), 
			final_fare = $2,
			updated_at = NOW()
		WHERE id = $1
	`
	
	result, err := r.db.Pool.Exec(ctx, query, rideID, finalFare)
	if err != nil {
		r.log.Error("Failed to complete ride", err, logger.F("ride_id", rideID))
		return err
	}
	
	if result.RowsAffected() == 0 {
		return fmt.Errorf("ride not found: %s", rideID)
	}
	return nil
}
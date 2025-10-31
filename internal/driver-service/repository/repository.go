package driverRepository

import (
	"context"
	"fmt"
	"ride-hail/internal/database"
	"ride-hail/internal/logger"
	"ride-hail/internal/models"
)

type DriverRepositoryInterface interface {
	RegisterUserAndDriver(ctx context.Context, user *models.User, driver *models.Driver) error
	UpdateDriverStatus(ctx context.Context, driverID string, status models.DriverStatus) error
	UpdateCurrentCoordinat(ctx context.Context, driverID string, coordinat *models.Coordinate) error
	InsertLocationHistory(ctx context.Context, driverID string, history *models.LocationHistory) error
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

	defer func() {
		if r := recover(); r != nil || err != nil {
			if rbErr := tx.Rollback(ctx); rbErr != nil {
				log.Error("Failed to rollback transaction", rbErr)
			}
		}
	}()

	queryUser := `INSERT INTO users (email, role, password_hash, status)
	VALUES($1, $2, $3, $4) RETURNING = id
	`

	err = tx.QueryRow(ctx, queryUser, user.Email, user.Role, user.Status).Scan(&user.ID)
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
	queryStatus := `UPDATE drivers SET status = $1, updated_at = NOW() WHERE id_$2 `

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

func (r *DriverRepository) UpdateCurrentCoordinat(ctx context.Context, driverID string, coordinat *models.Coordinate) error {
	query := `INSERT INTO coordinates (entity_id, entity_type, address ,latitude, longitude,is_current )
	VALUES ($1, $2, $3, $4, $5, $6)
	ON CONFLICT (entity_id , entity_type)
	DO UPDATE SET 
		adress = EXCLUDED.address, 
		latitude  = EXCLUDED.latitude,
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

func (r *DriverRepository) InsertLocationHistory(ctx context.Context, history *models.LocationHistory) error {
	query := `
			INSERT INTO location_history(driver_id, latitude, longitude, recorded_at, accuracy_meters, speed_kmh, heading_degrees, ride_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id
		`

	err := r.db.Pool.QueryRow(ctx, query, history.DriverID, history.Latitude, history.Longitude, history.RecordedAt,
		history.AccuracyMeters, history.SpeedKMH, history.HeadingDegrees, history.RideID).Scan(&history.ID)
	if err != nil {
		r.log.Error("Failed to insert location histor", err, logger.F("driver_id", history.DriverID))
		return err
	}
	return nil
}

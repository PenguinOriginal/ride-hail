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

package repository

import (
	"context"
	"fmt"
	"log/slog"

	"ride-hail/internal/models"

	"github.com/jackc/pgx/v5/pgxpool"
)

type RideRepository struct {
	db *pgxpool.Pool
}

func NewRideRepository(db *pgxpool.Pool) *RideRepository {
	return &RideRepository{
		db: db,
	}
}

func (r *RideRepository) CreateRide(ride *models.Ride) error {
	ctx := context.Background()

	tx, err := r.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	var pickupExists, destExists bool

	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM coordinates WHERE id = $1)`,
		ride.PickupCoordinateID).Scan(&pickupExists)
	if err != nil || !pickupExists {
		return fmt.Errorf("pickup coordinate not found: %s", ride.PickupCoordinateID)
	}

	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM coordinates WHERE id = $1)`,
		ride.DestinationCoordinateID).Scan(&destExists)
	if err != nil || !destExists {
		return fmt.Errorf("destination coordinate not found: %s", ride.DestinationCoordinateID)
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO rides (
			id, ride_number, passenger_id, vehicle_type, status,
			requested_at, estimated_fare, pickup_coordinate_id, destination_coordinate_id
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		ride.ID, ride.RideNumber, ride.PassengerID, ride.VehicleType, ride.Status,
		ride.RequestedAt, ride.EstimatedFare, ride.PickupCoordinateID, ride.DestinationCoordinateID,
	)
	if err != nil {
		return fmt.Errorf("failed to insert ride: %w", err)
	}

	var pickup, dest models.Coordinate
	err = tx.QueryRow(ctx, `
		SELECT latitude, longitude, address FROM coordinates WHERE id = $1`,
		ride.PickupCoordinateID,
	).Scan(&pickup.Latitude, &pickup.Longitude, &pickup.Address)
	if err != nil {
		return fmt.Errorf("failed to get pickup coordinates: %w", err)
	}

	err = tx.QueryRow(ctx, `
		SELECT latitude, longitude, address FROM coordinates WHERE id = $1`,
		ride.DestinationCoordinateID,
	).Scan(&dest.Latitude, &dest.Longitude, &dest.Address)
	if err != nil {
		return fmt.Errorf("failed to get destination coordinates: %w", err)
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO ride_events (ride_id, event_type, event_data)
		VALUES ($1, $2, $3)`,
		ride.ID, "RIDE_REQUESTED", map[string]interface{}{
			"passenger_id":   ride.PassengerID,
			"pickup_coord":   pickup,
			"dest_coord":     dest,
			"estimated_fare": ride.EstimatedFare,
			"requested_at":   ride.RequestedAt,
		},
	)
	if err != nil {
		return fmt.Errorf("failed to insert ride event: %w", err)
	}

	return tx.Commit(ctx)
}

func (r *RideRepository) UpdateRide(ride *models.Ride) error {
	ctx := context.Background()

	tx, err := r.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	_, err = tx.Exec(ctx, `
		UPDATE rides SET
			status = $1,
			driver_id = $2,
			matched_at = $3,
			started_at = $4,
			completed_at = $5,
			cancelled_at = $6,
			cancellation_reason = $7,
			final_fare = $8,
			updated_at = NOW()
		WHERE id = $9`,
		ride.Status, ride.DriverID, ride.MatchedAt, ride.StartedAt,
		ride.CompletedAt, ride.CancelledAt, ride.CancellationReason,
		ride.FinalFare, ride.ID,
	)
	if err != nil {
		return fmt.Errorf("failed to update ride: %w", err)
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO ride_events (ride_id, event_type, event_data)
		VALUES ($1, $2, $3)`,
		ride.ID, "STATUS_CHANGED", map[string]interface{}{
			"new_status": ride.Status,
			"timestamp":  ride.UpdatedAt,
		},
	)
	if err != nil {
		return fmt.Errorf("failed to insert ride event: %w", err)
	}

	return tx.Commit(ctx)
}

func (r *RideRepository) GetRide(rideID string) (*models.Ride, error) {
	ctx := context.Background()

	ride := &models.Ride{}
	err := r.db.QueryRow(ctx, `
		SELECT 
			r.id, r.ride_number, r.passenger_id, r.driver_id,
			r.vehicle_type, r.status, r.requested_at, r.matched_at,
			r.started_at, r.completed_at, r.cancelled_at,
			r.cancellation_reason, r.estimated_fare, r.final_fare,
			r.pickup_coordinate_id, r.destination_coordinate_id,
			r.created_at, r.updated_at
		FROM rides r
		WHERE r.id = $1`,
		rideID,
	).Scan(
		&ride.ID, &ride.RideNumber, &ride.PassengerID, &ride.DriverID,
		&ride.VehicleType, &ride.Status, &ride.RequestedAt, &ride.MatchedAt,
		&ride.StartedAt, &ride.CompletedAt, &ride.CancelledAt,
		&ride.CancellationReason, &ride.EstimatedFare, &ride.FinalFare,
		&ride.PickupCoordinateID, &ride.DestinationCoordinateID,
		&ride.CreatedAt, &ride.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to get ride: %w", err)
	}

	return ride, nil
}

func (r *RideRepository) CreateCoordinate(coord *models.Coordinate) error {
	ctx := context.Background()

	_, err := r.db.Exec(ctx, `
		INSERT INTO coordinates (
			id, entity_id, entity_type, latitude, longitude, address,
			fare_amount, distance_km, duration_minutes, is_current
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		coord.ID,
		coord.EntityID,
		coord.EntityType,
		coord.Latitude,
		coord.Longitude,
		coord.Address,
		coord.FareAmount,
		coord.DistanceKM,
		coord.DurationMinutes,
		coord.IsCurrent,
	)
	if err != nil {
		return fmt.Errorf("failed to create coordinate: %w", err)
	}
	return nil
}

// ✅ ДОБАВЛЕНО: Метод для получения координаты по ID
func (r *RideRepository) GetCoordinate(coordinateID string) (*models.Coordinate, error) {
	ctx := context.Background()

	coord := &models.Coordinate{}
	err := r.db.QueryRow(ctx, `
		SELECT id, entity_id, entity_type, latitude, longitude, address,
		       fare_amount, distance_km, duration_minutes, is_current, created_at, updated_at
		FROM coordinates
		WHERE id = $1`,
		coordinateID,
	).Scan(
		&coord.ID, &coord.EntityID, &coord.EntityType, &coord.Latitude, &coord.Longitude,
		&coord.Address, &coord.FareAmount, &coord.DistanceKM, &coord.DurationMinutes,
		&coord.IsCurrent, &coord.CreatedAt, &coord.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to get coordinate: %w", err)
	}

	return coord, nil
}

func (r *RideRepository) GetActiveRideByDriver(driverID string) (*models.Ride, error) {
	query := `
		SELECT id, created_at, updated_at, ride_number, passenger_id, driver_id,
		       vehicle_type, status, priority, requested_at, matched_at, arrived_at,
		       started_at, completed_at, cancelled_at, cancellation_reason,
		       estimated_fare, final_fare, pickup_coordinate_id, destination_coordinate_id
		FROM rides
		WHERE driver_id = $1
		  AND status IN ('MATCHED', 'EN_ROUTE', 'ARRIVED', 'IN_PROGRESS')
		ORDER BY matched_at DESC
		LIMIT 1
	`

	var ride models.Ride
	err := r.db.QueryRow(context.Background(), query, driverID).Scan(
		&ride.ID, &ride.CreatedAt, &ride.UpdatedAt, &ride.RideNumber,
		&ride.PassengerID, &ride.DriverID, &ride.VehicleType, &ride.Status,
		&ride.Priority, &ride.RequestedAt, &ride.MatchedAt, &ride.ArrivedAt,
		&ride.StartedAt, &ride.CompletedAt, &ride.CancelledAt,
		&ride.CancellationReason, &ride.EstimatedFare, &ride.FinalFare,
		&ride.PickupCoordinateID, &ride.DestinationCoordinateID,
	)
	if err != nil {
		if err.Error() == "no rows in result set" {
			return nil, nil
		}
		slog.Error("Failed to get active ride by driver")
		return nil, err
	}

	return &ride, nil
}

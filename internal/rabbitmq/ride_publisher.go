package rabbitmq

import (
	"context"
	"encoding/json"
	"fmt"

	"ride-hail/internal/models"
)

// PublishRideRequest publishes a ride request to RabbitMQ
func (r *RabbitMQService) PublishRideRequest(ride *models.Ride) error {
	// Get coordinates from database
	pickupCoord, err := r.getCoordinate(ride.PickupCoordinateID)
	if err != nil {
		r.log.Error("Failed to get pickup coordinates", err)
		return fmt.Errorf("failed to get pickup coordinates: %w", err)
	}

	destCoord, err := r.getCoordinate(ride.DestinationCoordinateID)
	if err != nil {
		r.log.Error("Failed to get destination coordinates", err)
		return fmt.Errorf("failed to get destination coordinates: %w", err)
	}

	routingKey := fmt.Sprintf("ride.request.%s", ride.VehicleType)

	payload := map[string]interface{}{
		"ride_id":     ride.ID,
		"ride_number": ride.RideNumber,
		"pickup_location": map[string]interface{}{
			"lat":     pickupCoord.Latitude,
			"lng":     pickupCoord.Longitude,
			"address": pickupCoord.Address,
		},
		"destination_location": map[string]interface{}{
			"lat":     destCoord.Latitude,
			"lng":     destCoord.Longitude,
			"address": destCoord.Address,
		},
		"ride_type":       ride.VehicleType,
		"estimated_fare":  ride.EstimatedFare,
		"max_distance_km": 5.0,
		"timeout_seconds": 30,
	}

	body, err := json.Marshal(payload)
	if err != nil {
		r.log.Error("Failed to marshal ride request", err)
		return err
	}

	return r.Publish("ride_topic", routingKey, body)
}

// PublishRideStatus publishes a ride status update to RabbitMQ
func (r *RabbitMQService) PublishRideStatus(ride *models.Ride) error {
	routingKey := fmt.Sprintf("ride.status.%s", ride.Status)

	payload := map[string]interface{}{
		"ride_id":    ride.ID,
		"status":     ride.Status,
		"timestamp":  ride.UpdatedAt,
		"driver_id":  ride.DriverID,
		"final_fare": ride.FinalFare,
	}

	body, err := json.Marshal(payload)
	if err != nil {
		r.log.Error("Failed to marshal ride status", err)
		return err
	}

	return r.Publish("ride_topic", routingKey, body)
}

// getCoordinate retrieves coordinate from database
func (r *RabbitMQService) getCoordinate(coordID string) (*models.Coordinate, error) {
	// Need to pass DB pool from outside
	// This is a temporary solution - should be refactored
	if r.db == nil {
		return nil, fmt.Errorf("database pool not initialized")
	}

	var coord models.Coordinate
	err := r.db.QueryRow(context.Background(), `
		SELECT id, entity_id, entity_type, latitude, longitude, address
		FROM coordinates 
		WHERE id = $1`,
		coordID,
	).Scan(
		&coord.ID, &coord.EntityID, &coord.EntityType,
		&coord.Latitude, &coord.Longitude, &coord.Address,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to get coordinate: %w", err)
	}
	return &coord, nil
}

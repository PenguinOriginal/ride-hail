package rabbitmq

import (
	"encoding/json"
	"ride-hail/internal/models"
)

// PublishRideRequest publishes a ride request to RabbitMQ
func (r *RabbitMQService) PublishRideRequest(ride *models.Ride) error {
	body, err := json.Marshal(ride)
	if err != nil {
		r.log.Error("Failed to marshal ride request", err)
		return err
	}

	return r.Publish("ride_topic", "ride.request", body)
}

// PublishRideStatus publishes a ride status update to RabbitMQ
func (r *RabbitMQService) PublishRideStatus(ride *models.Ride) error {
	body, err := json.Marshal(ride)
	if err != nil {
		r.log.Error("Failed to marshal ride status", err)
		return err
	}

	return r.Publish("ride_topic", "ride.status", body)
}
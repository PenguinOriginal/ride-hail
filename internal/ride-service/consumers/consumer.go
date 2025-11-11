package consumers

import (
	"encoding/json"
	"ride-hail/internal/logger"
	"ride-hail/internal/rabbitmq"
)

type RideService interface {
	HandleDriverResponse(rideID string, driverID string, accepted bool) error
	HandleLocationUpdate(rideID, driverID string, lat, lng float64) error
}

type DriverResponseConsumer struct {
	rabbit      *rabbitmq.RabbitMQService
	rideService RideService
	log         *logger.Logger
}

func NewDriverResponseConsumer(rabbit *rabbitmq.RabbitMQService, service RideService, log *logger.Logger) *DriverResponseConsumer {
	return &DriverResponseConsumer{
		rabbit:      rabbit,
		rideService: service,
		log:         log.WithAction("driver_response_consumer"),
	}
}

func (c *DriverResponseConsumer) Start() error {
	msgs, err := c.rabbit.ConsumeMessages("driver_responses", "", false, false, false, false, nil)
	if err != nil {
		return err
	}

	go func() {
		c.log.Info("Started consuming driver responses")
		for d := range msgs {
			var response struct {
				RideID   string `json:"ride_id"`
				DriverID string `json:"driver_id"`
				Accepted bool   `json:"accepted"`
			}

			if err := json.Unmarshal(d.Body, &response); err != nil {
				c.log.Error("Failed to unmarshal driver response", err)
				d.Reject(false)
				continue
			}

			c.log.Info("Processing driver response",
				logger.F("ride_id", response.RideID),
				logger.F("driver_id", response.DriverID),
				logger.F("accepted", response.Accepted))

			err := c.rideService.HandleDriverResponse(
				response.RideID,
				response.DriverID,
				response.Accepted,
			)
			if err != nil {
				c.log.Error("Failed to handle driver response", err,
					logger.F("ride_id", response.RideID),
					logger.F("driver_id", response.DriverID))
				d.Reject(true)
				continue
			}

			d.Ack(false)
		}
	}()

	return nil
}

type LocationUpdateConsumer struct {
	rabbit      *rabbitmq.RabbitMQService
	rideService RideService
	log         *logger.Logger
}

func NewLocationUpdateConsumer(rabbit *rabbitmq.RabbitMQService, service RideService, log *logger.Logger) *LocationUpdateConsumer {
	return &LocationUpdateConsumer{
		rabbit:      rabbit,
		rideService: service,
		log:         log.WithAction("location_update_consumer"),
	}
}

func (c *LocationUpdateConsumer) Start() error {
	msgs, err := c.rabbit.ConsumeMessages("location_updates_ride", "", false, false, false, false, nil)
	if err != nil {
		return err
	}

	go func() {
		c.log.Info("Started consuming location updates")
		for d := range msgs {
			var update struct {
				DriverID string `json:"driver_id"`
				RideID   string `json:"ride_id"`
				Location struct {
					Lat float64 `json:"lat"`
					Lng float64 `json:"lng"`
				} `json:"location"`
			}

			if err := json.Unmarshal(d.Body, &update); err != nil {
				c.log.Error("Failed to unmarshal location update", err)
				d.Reject(false)
				continue
			}

			err := c.rideService.HandleLocationUpdate(
				update.RideID,
				update.DriverID,
				update.Location.Lat,
				update.Location.Lng,
			)
			if err != nil {
				c.log.Error("Failed to handle location update", err,
					logger.F("ride_id", update.RideID),
					logger.F("driver_id", update.DriverID))
			}

			d.Ack(false)
		}
	}()

	return nil
}

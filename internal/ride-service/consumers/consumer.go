package consumers

import (
	"context"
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

func (c *DriverResponseConsumer) Start(ctx context.Context) error {
	// Declare queue if not exists
	if err := c.rabbit.DeclareQueue("driver_responses", true, false, false, false, nil); err != nil {
		c.log.Error("Failed to declare driver_responses queue", err)
		return err
	}

	// Bind queue to driver_topic exchange
	if err := c.rabbit.BindQueue("driver_responses", "driver.response.*", "driver_topic", false, nil); err != nil {
		c.log.Error("Failed to bind driver_responses queue", err)
		return err
	}

	msgs, err := c.rabbit.ConsumeMessages("driver_responses", "", false, false, false, false, nil)
	if err != nil {
		return err
	}

	go func() {
		c.log.Info("Started consuming driver responses")
		for {
			select {
			case <-ctx.Done():
				c.log.Info("Stopping driver response consumer")
				return
			case d, ok := <-msgs:
				if !ok {
					c.log.Error("Driver responses channel closed", nil)
					return
				}

				var response struct {
					RideID     string `json:"ride_id"`
					DriverID   string `json:"driver_id"`
					Accepted   bool   `json:"accepted"`
					DriverInfo struct {
						Name   string  `json:"name"`
						Rating float64 `json:"rating"`
					} `json:"driver_info"`
					EstimatedArrivalMinutes int `json:"estimated_arrival_minutes"`
				}

				if err := json.Unmarshal(d.Body, &response); err != nil {
					c.log.Error("Failed to unmarshal driver response", err)
					d.Nack(false, false)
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
					d.Nack(false, true) // Requeue on error
					continue
				}

				d.Ack(false)
			}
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

func (c *LocationUpdateConsumer) Start(ctx context.Context) error {
	// Declare queue for location updates
	if err := c.rabbit.DeclareQueue("location_updates_ride", true, false, false, false, nil); err != nil {
		c.log.Error("Failed to declare location_updates_ride queue", err)
		return err
	}

	// Bind to location_fanout exchange
	if err := c.rabbit.BindQueue("location_updates_ride", "", "location_fanout", false, nil); err != nil {
		c.log.Error("Failed to bind location_updates_ride queue", err)
		return err
	}

	msgs, err := c.rabbit.ConsumeMessages("location_updates_ride", "", false, false, false, false, nil)
	if err != nil {
		return err
	}

	go func() {
		c.log.Info("Started consuming location updates")
		for {
			select {
			case <-ctx.Done():
				c.log.Info("Stopping location update consumer")
				return
			case d, ok := <-msgs:
				if !ok {
					c.log.Error("Location updates channel closed", nil)
					return
				}

				var update struct {
					DriverID string  `json:"driver_id"`
					RideID   string  `json:"ride_id,omitempty"` // Может отсутствовать
					Lat      float64 `json:"lat"`
					Lon      float64 `json:"lon"`
					SpeedKMH float64 `json:"speed_kmh,omitempty"`
					Heading  float64 `json:"heading_degrees,omitempty"`
				}

				if err := json.Unmarshal(d.Body, &update); err != nil {
					c.log.Error("Failed to unmarshal location update", err)
					d.Nack(false, false)
					continue
				}

				// ВАЖНО: Обрабатываем локацию даже если ride_id не передан
				// Ride Service сам определит активный ride для этого водителя
				err := c.rideService.HandleLocationUpdate(
					update.RideID,
					update.DriverID,
					update.Lat,
					update.Lon,
				)
				if err != nil {
					c.log.Error("Failed to handle location update", err,
						logger.F("driver_id", update.DriverID))
					// Не реквеим, т.к. это может быть просто отсутствие активного ride
				}

				d.Ack(false)
			}
		}
	}()

	return nil
}

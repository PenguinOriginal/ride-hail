package messaging

import (
	"context"
	"encoding/json"
	"fmt"
	driverService "ride-hail/internal/driver-service/service"
	"ride-hail/internal/logger"
	"ride-hail/internal/models"
	"ride-hail/internal/rabbitmq"
)

type RideRequestConsumer struct {
	mq      *rabbitmq.RabbitMQService
	service driverService.DriverServiceInterface
	log     *logger.Logger
}

func NewRideRequestConsumer(mq *rabbitmq.RabbitMQService, service driverService.DriverServiceInterface, log *logger.Logger) *RideRequestConsumer {
	return &RideRequestConsumer{
		mq:      mq,
		service: service,
		log:     log.WithAction("ride_request_consumer"),
	}
}

// RideRequest представляет входящий запрос на поездку
type RideRequest struct {
	RideID              string             `json:"ride_id"`
	PickupLocation      models.Coordinate  `json:"pickup_location"`
	DestinationLocation models.Coordinate  `json:"destination_location"`
	RideType            models.VehicleType `json:"ride_type"`
	EstimatedFare       float64            `json:"estimated_fare"`
	MaxDistanceKM       float64            `json:"max_distance_km"`
	TimeoutSeconds      int                `json:"timeout_seconds"`
}

// StartConsuming запускает потребление сообщений о запросах поездок
func (c *RideRequestConsumer) StartConsuming(ctx context.Context) error {
	queueName := "driver_matching"
	exchange := "ride_topic"
	routingKey := "ride.request.*"

	// Настраиваем очередь
	if err := c.mq.DeclareQueue(queueName, true, false, false, false, nil); err != nil {
		return fmt.Errorf("failed to declare queue: %w", err)
	}

	// Привязываем очередь к exchange
	if err := c.mq.BindQueue(queueName, routingKey, exchange, false, nil); err != nil {
		return fmt.Errorf("failed to bind queue: %w", err)
	}

	msgs, err := c.mq.ConsumeMessages(queueName, "", false, false, false, false, nil)
	if err != nil {
		return fmt.Errorf("failed to start consuming: %w", err)
	}

	c.log.Info("Started consuming ride requests",
		logger.F("queue", queueName),
		logger.F("routing_key", routingKey))

	for {
		select {
		case <-ctx.Done():
			c.log.Info("Stopping ride request consumer")
			return nil
		case msg := <-msgs:
			if err := c.handleRideRequest(msg.Body, msg.RoutingKey); err != nil {
				c.log.Error("Failed to handle ride request", err)
				msg.Nack(false, false) // Не возвращаем в очередь при ошибке
			} else {
				msg.Ack(false)
			}
		}
	}
}

// handleRideRequest обрабатывает входящий запрос на поездку
func (c *RideRequestConsumer) handleRideRequest(body []byte, routingKey string) error {
	var request RideRequest
	if err := json.Unmarshal(body, &request); err != nil {
		return fmt.Errorf("failed to unmarshal ride request: %w", err)
	}

	c.log.Info("Processing ride request",
		logger.F("ride_id", request.RideID),
		logger.F("ride_type", request.RideType),
		logger.F("pickup_lat", request.PickupLocation.Latitude),
		logger.F("pickup_lng", request.PickupLocation.Longitude))

	// TODO: Здесь должна быть логика матчинга водителей
	// 1. Найти ближайших доступных водителей
	// 2. Отправить им предложение через WebSocket
	// 3. Ждать ответ в течение timeout_seconds
	// 4. Отправить результат обратно в driver_topic

	c.log.Info("Ride request processed", logger.F("ride_id", request.RideID))
	return nil
}

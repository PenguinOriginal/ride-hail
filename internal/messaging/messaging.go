package messaging

import (
	"encoding/json"
	"fmt"

	"ride-hail/internal/logger"
	"ride-hail/internal/models"
	"ride-hail/internal/rabbitmq"
)

type RidePublisher struct {
	mq  *rabbitmq.RabbitMQService
	log *logger.Logger
}

func NewRidePublisher(mq *rabbitmq.RabbitMQService, log *logger.Logger) *RidePublisher {
	return &RidePublisher{
		mq:  mq,
		log: log.WithAction("ride_publisher"),
	}
}

// ✅ ИСПРАВЛЕНО: Добавлена структура координат для RabbitMQ
type CoordinateForPublish struct {
	Lat     float64 `json:"lat"`
	Lng     float64 `json:"lng"`
	Address string  `json:"address"`
}

type RideRequestMessage struct {
	RideID              string               `json:"ride_id"`
	RideNumber          string               `json:"ride_number"`
	PickupLocation      CoordinateForPublish `json:"pickup_location"`      // ✅ ИСПРАВЛЕНО
	DestinationLocation CoordinateForPublish `json:"destination_location"` // ✅ ИСПРАВЛЕНО
	RideType            models.VehicleType   `json:"ride_type"`
	EstimatedFare       float64              `json:"estimated_fare"`
	MaxDistanceKM       float64              `json:"max_distance_km"`
	TimeoutSeconds      int                  `json:"timeout_seconds"`
	CorrelationID       string               `json:"correlation_id"`
}

// Repository interface для получения координат
type CoordinateRepository interface {
	GetCoordinate(coordinateID string) (*models.Coordinate, error)
}

type RidePublisherWithRepo struct {
	*RidePublisher
	coordRepo CoordinateRepository
}

func NewRidePublisherWithRepo(mq *rabbitmq.RabbitMQService, coordRepo CoordinateRepository, log *logger.Logger) *RidePublisherWithRepo {
	return &RidePublisherWithRepo{
		RidePublisher: NewRidePublisher(mq, log),
		coordRepo:     coordRepo,
	}
}

// PublishRideRequest отправляет запрос на поиск водителя
func (p *RidePublisherWithRepo) PublishRideRequest(ride *models.Ride) error {
	// ✅ ИСПРАВЛЕНО: Получаем координаты из БД
	pickupCoord, err := p.coordRepo.GetCoordinate(ride.PickupCoordinateID)
	if err != nil {
		p.log.Error("Failed to get pickup coordinate", err, logger.F("ride_id", ride.ID))
		return fmt.Errorf("failed to get pickup coordinate: %w", err)
	}

	destCoord, err := p.coordRepo.GetCoordinate(ride.DestinationCoordinateID)
	if err != nil {
		p.log.Error("Failed to get destination coordinate", err, logger.F("ride_id", ride.ID))
		return fmt.Errorf("failed to get destination coordinate: %w", err)
	}

	message := RideRequestMessage{
		RideID:     ride.ID,
		RideNumber: ride.RideNumber,
		PickupLocation: CoordinateForPublish{
			Lat:     pickupCoord.Latitude,
			Lng:     pickupCoord.Longitude,
			Address: pickupCoord.Address,
		},
		DestinationLocation: CoordinateForPublish{
			Lat:     destCoord.Latitude,
			Lng:     destCoord.Longitude,
			Address: destCoord.Address,
		},
		RideType:       ride.VehicleType,
		EstimatedFare:  ride.EstimatedFare,
		MaxDistanceKM:  5.0, // Default radius
		TimeoutSeconds: 30,  // Timeout per driver
		CorrelationID:  ride.ID,
	}

	data, err := json.Marshal(message)
	if err != nil {
		p.log.Error("Failed to marshal ride request", err, logger.F("ride_id", ride.ID))
		return fmt.Errorf("failed to marshal ride request: %w", err)
	}

	routingKey := fmt.Sprintf("ride.request.%s", ride.VehicleType)
	if err := p.mq.Publish("ride_topic", routingKey, data); err != nil {
		p.log.Error("Failed to publish ride request", err,
			logger.F("ride_id", ride.ID),
			logger.F("routing_key", routingKey))
		return fmt.Errorf("failed to publish: %w", err)
	}

	p.log.Info("Published ride request to RabbitMQ",
		logger.F("ride_id", ride.ID),
		logger.F("ride_number", ride.RideNumber),
		logger.F("vehicle_type", ride.VehicleType),
		logger.F("routing_key", routingKey))

	return nil
}

// PublishRideStatus отправляет обновление статуса поездки
func (p *RidePublisher) PublishRideStatus(ride *models.Ride) error {
	statusMessage := map[string]interface{}{
		"ride_id":      ride.ID,
		"status":       ride.Status,
		"driver_id":    ride.DriverID,
		"passenger_id": ride.PassengerID,
		"updated_at":   ride.UpdatedAt,
	}

	data, err := json.Marshal(statusMessage)
	if err != nil {
		return fmt.Errorf("failed to marshal status update: %w", err)
	}

	routingKey := fmt.Sprintf("ride.status.%s", ride.Status)
	if err := p.mq.Publish("ride_topic", routingKey, data); err != nil {
		p.log.Error("Failed to publish ride status", err,
			logger.F("ride_id", ride.ID),
			logger.F("status", ride.Status))
		return fmt.Errorf("failed to publish: %w", err)
	}

	p.log.Info("Published ride status update",
		logger.F("ride_id", ride.ID),
		logger.F("status", ride.Status))

	return nil
}

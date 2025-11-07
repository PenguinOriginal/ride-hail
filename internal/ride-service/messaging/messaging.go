package messaging

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	amqp "github.com/rabbitmq/amqp091-go"
	"ride-hail/internal/models"
)

type RidePublisher struct {
	ch       *amqp.Channel
	exchange string
	db       *pgxpool.Pool // Database connection for coordinate lookup
}

func NewRidePublisher(ch *amqp.Channel, db *pgxpool.Pool) (*RidePublisher, error) {
	// Declare exchanges
	err := ch.ExchangeDeclare(
		"ride_topic", // name
		"topic",      // type
		true,         // durable
		false,        // auto-deleted
		false,        // internal
		false,        // no-wait
		nil,          // arguments
	)
	if err != nil {
		return nil, fmt.Errorf("failed to declare exchange: %w", err)
	}

	return &RidePublisher{
		ch:       ch,
		db:       db,
		exchange: "ride_topic",
	}, nil
}

func (p *RidePublisher) getCoordinate(coordID string) (*models.Coordinate, error) {
	var coord models.Coordinate
	err := p.db.QueryRow(context.Background(), `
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

func (p *RidePublisher) PublishRideRequest(ride *models.Ride) error {
	routingKey := fmt.Sprintf("ride.request.%s", ride.VehicleType)

	// Get pickup and destination coordinates
	pickupCoord, err := p.getCoordinate(ride.PickupCoordinateID)
	if err != nil {
		return fmt.Errorf("failed to get pickup coordinates: %w", err)
	}

	destCoord, err := p.getCoordinate(ride.DestinationCoordinateID)
	if err != nil {
		return fmt.Errorf("failed to get destination coordinates: %w", err)
	}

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
		"ride_type":      ride.VehicleType,
		"estimated_fare": ride.EstimatedFare,
		"max_distance_km": 5.0,
		"timeout_seconds": 30,
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal ride request: %w", err)
	}

	err = p.ch.Publish(
		p.exchange,  // exchange
		routingKey,  // routing key
		false,       // mandatory
		false,       // immediate
		amqp.Publishing{
			ContentType:  "application/json",
			Body:         body,
			DeliveryMode: amqp.Persistent,
		},
	)
	if err != nil {
		return fmt.Errorf("failed to publish ride request: %w", err)
	}

	return nil
}

func (p *RidePublisher) PublishRideStatus(ride *models.Ride) error {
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
		return fmt.Errorf("failed to marshal ride status: %w", err)
	}

	err = p.ch.Publish(
		p.exchange,  // exchange
		routingKey,  // routing key
		false,       // mandatory
		false,       // immediate
		amqp.Publishing{
			ContentType:  "application/json",
			Body:         body,
			DeliveryMode: amqp.Persistent,
		},
	)
	if err != nil {
		return fmt.Errorf("failed to publish ride status: %w", err)
	}

	return nil
}

type DriverResponseConsumer struct {
	ch          *amqp.Channel
	rideService RideService
}

type RideService interface {
	HandleDriverResponse(rideID string, driverID string, accepted bool) error
}

func NewDriverResponseConsumer(ch *amqp.Channel, service RideService) (*DriverResponseConsumer, error) {
	consumer := &DriverResponseConsumer{
		ch:          ch,
		rideService: service,
	}

	// Declare queue
	q, err := ch.QueueDeclare(
		"driver_responses", // name
		true,              // durable
		false,             // delete when unused
		false,             // exclusive
		false,             // no-wait
		nil,               // arguments
	)
	if err != nil {
		return nil, fmt.Errorf("failed to declare queue: %w", err)
	}

	// Bind queue to driver_topic exchange
	err = ch.QueueBind(
		q.Name,        // queue name
		"driver.response.*", // routing key
		"driver_topic",      // exchange
		false,
		nil,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to bind queue: %w", err)
	}

	return consumer, nil
}

func (c *DriverResponseConsumer) Start() error {
	msgs, err := c.ch.Consume(
		"driver_responses", // queue
		"",                // consumer
		false,             // auto-ack
		false,             // exclusive
		false,             // no-local
		false,             // no-wait
		nil,               // args
	)
	if err != nil {
		return fmt.Errorf("failed to register consumer: %w", err)
	}

	go func() {
		for d := range msgs {
			var response struct {
				RideID   string `json:"ride_id"`
				DriverID string `json:"driver_id"`
				Accepted bool   `json:"accepted"`
			}

			if err := json.Unmarshal(d.Body, &response); err != nil {
				// Log error and reject message
				d.Reject(false)
				continue
			}

			err := c.rideService.HandleDriverResponse(
				response.RideID,
				response.DriverID,
				response.Accepted,
			)
			if err != nil {
				// Log error and requeue message
				d.Reject(true)
				continue
			}

			d.Ack(false)
		}
	}()

	return nil
}
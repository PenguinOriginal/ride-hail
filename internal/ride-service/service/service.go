package service

import (
	"fmt"
	"time"

	"ride-hail/internal/models"
	"ride-hail/internal/ride-service/utils"
)

type RideRepository interface {
	CreateRide(ride *models.Ride) error
	UpdateRide(ride *models.Ride) error
	GetRide(rideID string) (*models.Ride, error)
	CreateCoordinate(coord *models.Coordinate) error
}

type MessagePublisher interface {
	PublishRideRequest(ride *models.Ride) error
	PublishRideStatus(ride *models.Ride) error
}

type RideService struct {
	repo      RideRepository
	publisher MessagePublisher
}

func NewRideService(repo RideRepository, publisher MessagePublisher) *RideService {
	return &RideService{
		repo:      repo,
		publisher: publisher,
	}
}

func (s *RideService) CreateRide(req *models.RideRequest) (*models.Ride, error) {
	// Calculate estimated fare
	fare := s.calculateFare(req)

	now := time.Now()

	// Create pickup coordinate (ride-specific, not current location)
	pickupCoord := &models.Coordinate{
		ID:         utils.GenerateID(),
		CreatedAt:  now,
		UpdatedAt:  now,
		EntityType: "passenger",
		EntityID:   req.PassengerID,
		Address:    req.PickupAddress,
		Latitude:   req.PickupLatitude,
		Longitude:  req.PickupLongitude,
		IsCurrent:  false, // This is ride-specific coordinate, not current location
	}

	// Create destination coordinate (ride-specific, not current location)
	destCoord := &models.Coordinate{
		ID:         utils.GenerateID(),
		CreatedAt:  now,
		UpdatedAt:  now,
		EntityType: "passenger",
		EntityID:   req.PassengerID,
		Address:    req.DestinationAddress,
		Latitude:   req.DestinationLatitude,
		Longitude:  req.DestinationLongitude,
		IsCurrent:  false, // This is ride-specific coordinate, not current location
	}
	// Insert coordinates into database
	if err := s.repo.CreateCoordinate(pickupCoord); err != nil {
		return nil, fmt.Errorf("failed to create pickup coordinate: %w", err)
	}
	if err := s.repo.CreateCoordinate(destCoord); err != nil {
		return nil, fmt.Errorf("failed to create destination coordinate: %w", err)
	}

	ride := &models.Ride{
		ID:                      utils.GenerateID(),
		CreatedAt:               now,
		UpdatedAt:               now,
		RideNumber:              fmt.Sprintf("RIDE_%s_%03d", now.Format("20060102"), 1), // TODO: implement sequence
		PassengerID:             req.PassengerID,
		Status:                  models.RideStatusRequested,
		VehicleType:             models.VehicleType(req.RideType),
		Priority:                1,
		RequestedAt:             now,
		EstimatedFare:           fare,
		PickupCoordinateID:      pickupCoord.ID,
		DestinationCoordinateID: destCoord.ID,
	}

	// Save to database
	if err := s.repo.CreateRide(ride); err != nil {
		return nil, fmt.Errorf("failed to create ride: %w", err)
	}

	// Publish to message queue
	if err := s.publisher.PublishRideRequest(ride); err != nil {
		return nil, fmt.Errorf("failed to publish ride request: %w", err)
	}

	return ride, nil
}

func (s *RideService) CancelRide(rideID string, reason string) error {
	ride, err := s.repo.GetRide(rideID)
	if err != nil {
		return fmt.Errorf("failed to get ride: %w", err)
	}

	if ride.Status == models.RideStatusCompleted {
		return fmt.Errorf("cannot cancel completed ride")
	}

	now := time.Now()
	ride.Status = models.RideStatusCancelled
	ride.CancellationReason = &reason
	ride.CancelledAt = &now
	ride.UpdatedAt = now

	if err := s.repo.UpdateRide(ride); err != nil {
		return fmt.Errorf("failed to update ride: %w", err)
	}

	if err := s.publisher.PublishRideStatus(ride); err != nil {
		return fmt.Errorf("failed to publish ride status: %w", err)
	}

	return nil
}

func (s *RideService) GetRideStatus(rideID string) (*models.Ride, error) {
	return s.repo.GetRide(rideID)
}

func (s *RideService) calculateFare(req *models.RideRequest) float64 {
	// Base rates
	var baseFare, ratePerKm, ratePerMin float64

	switch req.RideType {
	case "ECONOMY":
		baseFare = 500
		ratePerKm = 100
		ratePerMin = 50
	case "PREMIUM":
		baseFare = 800
		ratePerKm = 120
		ratePerMin = 60
	case "XL":
		baseFare = 1000
		ratePerKm = 150
		ratePerMin = 75
	}

	// Calculate distance and duration (simplified)
	distance := calculateDistance(
		req.PickupLatitude, req.PickupLongitude,
		req.DestinationLatitude, req.DestinationLongitude,
	)
	estimatedMinutes := estimateDuration(distance)

	fare := baseFare + (distance * ratePerKm) + (float64(estimatedMinutes) * ratePerMin)
	return fare
}

func calculateDistance(lat1, lon1, lat2, lon2 float64) float64 {
	// TODO: Implement proper distance calculation using Haversine formula
	return 5.0 // Simplified return for now
}

func estimateDuration(distanceKm float64) int {
	// Simplified duration estimation: 3 minutes per kilometer
	return int(distanceKm * 3)
}

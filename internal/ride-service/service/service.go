package service

import (
	"fmt"
	"math"
	"strings"
	"time"

	"ride-hail/internal/logger"
	"ride-hail/internal/models"
	"ride-hail/internal/ride-service/utils"
	"ride-hail/internal/shared/validation"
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

type WebSocketHub interface {
	SendToClient(clientID string, message interface{}) error
}

type RideService struct {
	repo      RideRepository
	publisher MessagePublisher
	wsHub     WebSocketHub
	log       *logger.Logger
}

func NewRideService(repo RideRepository, publisher MessagePublisher, wsHub WebSocketHub, log *logger.Logger) *RideService {
	return &RideService{
		repo:      repo,
		publisher: publisher,
		wsHub:     wsHub,
		log:       log.WithAction("ride_service"),
	}
}

func (s *RideService) CreateRide(req *models.RideRequest) (*models.Ride, error) {
	// Support both new and legacy request formats
	var pickupLat, pickupLng, destLat, destLng float64
	var pickupAddr, destAddr, vehicleType string

	// Check if new format is used
	if req.PickupLocation.Latitude != 0 && req.PickupLocation.Longitude != 0 {
		pickupLat = req.PickupLocation.Latitude
		pickupLng = req.PickupLocation.Longitude
		pickupAddr = req.PickupLocation.Address
		destLat = req.Destination.Latitude
		destLng = req.Destination.Longitude
		destAddr = req.Destination.Address
		vehicleType = req.VehicleType
	} else {
		// Legacy format
		pickupLat = req.PickupLatitude
		pickupLng = req.PickupLongitude
		pickupAddr = req.PickupAddress
		destLat = req.DestinationLatitude
		destLng = req.DestinationLongitude
		destAddr = req.DestinationAddress
		vehicleType = req.RideType
		if vehicleType == "" {
			vehicleType = req.VehicleType
		}
	}

	// Validate coordinates
	if err := validation.ValidateCoordinates(pickupLat, pickupLng); err != nil {
		s.log.Error("Invalid pickup coordinates", err,
			logger.F("passenger_id", req.PassengerID))
		return nil, fmt.Errorf("invalid pickup coordinates: %w", err)
	}

	if err := validation.ValidateCoordinates(destLat, destLng); err != nil {
		s.log.Error("Invalid destination coordinates", err,
			logger.F("passenger_id", req.PassengerID))
		return nil, fmt.Errorf("invalid destination coordinates: %w", err)
	}

	// Validate addresses
	if strings.TrimSpace(pickupAddr) == "" {
		return nil, fmt.Errorf("pickup address cannot be empty")
	}

	if strings.TrimSpace(destAddr) == "" {
		return nil, fmt.Errorf("destination address cannot be empty")
	}

	// Validate vehicle_type
	if vehicleType != "ECONOMY" && vehicleType != "PREMIUM" && vehicleType != "XL" {
		return nil, fmt.Errorf("invalid vehicle_type: must be ECONOMY, PREMIUM, or XL")
	}

	// Calculate fare
	distance := calculateDistance(pickupLat, pickupLng, destLat, destLng)
	duration := estimateDuration(distance)
	fare := s.calculateFare(vehicleType, distance, duration)

	now := time.Now()

	// Create pickup coordinate
	pickupCoord := &models.Coordinate{
		ID:         utils.GenerateID(),
		CreatedAt:  now,
		UpdatedAt:  now,
		EntityType: "passenger",
		EntityID:   req.PassengerID,
		Address:    pickupAddr,
		Latitude:   pickupLat,
		Longitude:  pickupLng,
		IsCurrent:  false,
	}

	// Create destination coordinate
	destCoord := &models.Coordinate{
		ID:         utils.GenerateID(),
		CreatedAt:  now,
		UpdatedAt:  now,
		EntityType: "passenger",
		EntityID:   req.PassengerID,
		Address:    destAddr,
		Latitude:   destLat,
		Longitude:  destLng,
		IsCurrent:  false,
	}

	// Insert coordinates into database
	if err := s.repo.CreateCoordinate(pickupCoord); err != nil {
		s.log.Error("Failed to create pickup coordinate", err)
		return nil, fmt.Errorf("failed to create pickup coordinate: %w", err)
	}
	if err := s.repo.CreateCoordinate(destCoord); err != nil {
		s.log.Error("Failed to create destination coordinate", err)
		return nil, fmt.Errorf("failed to create destination coordinate: %w", err)
	}

	rideID := utils.GenerateID()
	ride := &models.Ride{
		ID:                      rideID,
		CreatedAt:               now,
		UpdatedAt:               now,
		RideNumber:              fmt.Sprintf("RIDE_%s_%03d", now.Format("20060102"), now.Unix()%1000),
		PassengerID:             req.PassengerID,
		Status:                  models.RideStatusRequested,
		VehicleType:             models.VehicleType(vehicleType),
		Priority:                1,
		RequestedAt:             now,
		EstimatedFare:           fare,
		PickupCoordinateID:      pickupCoord.ID,
		DestinationCoordinateID: destCoord.ID,
	}

	// Save to database
	if err := s.repo.CreateRide(ride); err != nil {
		s.log.Error("Failed to create ride", err, logger.F("ride_id", rideID))
		return nil, fmt.Errorf("failed to create ride: %w", err)
	}

	s.log.Info("Ride created successfully",
		logger.F("ride_id", rideID),
		logger.F("ride_number", ride.RideNumber),
		logger.F("passenger_id", req.PassengerID))

	// Publish to message queue
	if err := s.publisher.PublishRideRequest(ride); err != nil {
		s.log.Error("Failed to publish ride request", err, logger.F("ride_id", rideID))
		return nil, fmt.Errorf("failed to publish ride request: %w", err)
	}

	return ride, nil
}

func (s *RideService) CancelRide(rideID string, reason string) error {
	ride, err := s.repo.GetRide(rideID)
	if err != nil {
		s.log.Error("Failed to get ride for cancellation", err, logger.F("ride_id", rideID))
		return fmt.Errorf("failed to get ride: %w", err)
	}

	if ride.Status == models.RideStatusCompleted {
		return fmt.Errorf("cannot cancel completed ride")
	}

	if ride.Status == models.RideStatusCancelled {
		return fmt.Errorf("ride is already cancelled")
	}

	now := time.Now()
	ride.Status = models.RideStatusCancelled
	ride.CancellationReason = &reason
	ride.CancelledAt = &now
	ride.UpdatedAt = now

	if err := s.repo.UpdateRide(ride); err != nil {
		s.log.Error("Failed to update ride status to cancelled", err, logger.F("ride_id", rideID))
		return fmt.Errorf("failed to update ride: %w", err)
	}

	s.log.Info("Ride cancelled successfully",
		logger.F("ride_id", rideID),
		logger.F("reason", reason))

	// Publish status update
	if err := s.publisher.PublishRideStatus(ride); err != nil {
		s.log.Error("Failed to publish ride cancellation", err, logger.F("ride_id", rideID))
		return fmt.Errorf("failed to publish ride status: %w", err)
	}

	// Notify passenger via WebSocket
	s.notifyPassenger(ride.PassengerID, "ride_status_update", map[string]interface{}{
		"ride_id": rideID,
		"status":  "CANCELLED",
		"message": "Ride has been cancelled",
		"reason":  reason,
	})

	return nil
}

func (s *RideService) GetRideStatus(rideID string) (*models.Ride, error) {
	return s.repo.GetRide(rideID)
}

// HandleDriverResponse processes driver acceptance/rejection
func (s *RideService) HandleDriverResponse(rideID string, driverID string, accepted bool) error {
	ride, err := s.repo.GetRide(rideID)
	if err != nil {
		s.log.Error("Failed to get ride for driver response", err,
			logger.F("ride_id", rideID),
			logger.F("driver_id", driverID))
		return fmt.Errorf("failed to get ride: %w", err)
	}

	if ride.Status != models.RideStatusRequested {
		s.log.Info("Driver response ignored - ride no longer in REQUESTED state",
			logger.F("ride_id", rideID),
			logger.F("driver_id", driverID),
			logger.F("current_status", ride.Status))
		return nil
	}

	if !accepted {
		s.log.Info("Driver rejected ride offer, finding another driver",
			logger.F("ride_id", rideID),
			logger.F("driver_id", driverID))

		// Повторно опубликовать ride request для поиска другого водителя
		if err := s.publisher.PublishRideRequest(ride); err != nil {
			s.log.Error("Failed to re-publish ride request after rejection", err,
				logger.F("ride_id", rideID))
			return fmt.Errorf("failed to re-publish ride request: %w", err)
		}

		return nil
	}

	// Update ride with matched driver
	now := time.Now()
	ride.Status = models.RideStatusMatched
	ride.DriverID = &driverID
	ride.MatchedAt = &now
	ride.UpdatedAt = now

	if err := s.repo.UpdateRide(ride); err != nil {
		s.log.Error("Failed to update ride with matched driver", err,
			logger.F("ride_id", rideID),
			logger.F("driver_id", driverID))
		return fmt.Errorf("failed to update ride: %w", err)
	}

	s.log.Info("Driver matched to ride successfully",
		logger.F("ride_id", rideID),
		logger.F("driver_id", driverID))

	// Publish status update
	if err := s.publisher.PublishRideStatus(ride); err != nil {
		s.log.Error("Failed to publish ride match status", err, logger.F("ride_id", rideID))
	}

	// Notify passenger via WebSocket
	s.notifyPassenger(ride.PassengerID, "ride_status_update", map[string]interface{}{
		"ride_id": rideID,
		"status":  "MATCHED",
		"driver_info": map[string]interface{}{
			"driver_id": driverID,
		},
		"message": "Driver has been matched to your ride",
	})

	return nil
}

// HandleLocationUpdate processes location updates from drivers
func (s *RideService) HandleLocationUpdate(rideID, driverID string, lat, lng float64) error {
	// Notify passenger via WebSocket
	s.notifyPassenger("", "driver_location_update", map[string]interface{}{
		"ride_id": rideID,
		"driver_location": map[string]float64{
			"lat": lat,
			"lng": lng,
		},
	})
	return nil
}

func (s *RideService) notifyPassenger(passengerID, msgType string, data map[string]interface{}) {
	if s.wsHub == nil {
		return
	}

	msg := map[string]interface{}{
		"type":      msgType,
		"timestamp": time.Now().Format(time.RFC3339),
	}
	for k, v := range data {
		msg[k] = v
	}

	if err := s.wsHub.SendToClient(passengerID, msg); err != nil {
		s.log.Error("Failed to send WebSocket message to passenger", err,
			logger.F("passenger_id", passengerID),
			logger.F("message_type", msgType))
	}
}

func (s *RideService) calculateFare(rideType string, distance float64, durationMin int) float64 {
	var baseFare, ratePerKm, ratePerMin float64

	switch rideType {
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

	fare := baseFare + (distance * ratePerKm) + (float64(durationMin) * ratePerMin)
	return fare
}

func calculateDistance(lat1, lon1, lat2, lon2 float64) float64 {
	const R = 6371.0 // Радиус Земли в км

	// Преобразование в радианы
	lat1Rad := lat1 * math.Pi / 180
	lat2Rad := lat2 * math.Pi / 180
	deltaLat := (lat2 - lat1) * math.Pi / 180
	deltaLon := (lon2 - lon1) * math.Pi / 180

	// Haversine formula
	a := math.Sin(deltaLat/2)*math.Sin(deltaLat/2) +
		math.Cos(lat1Rad)*math.Cos(lat2Rad)*
			math.Sin(deltaLon/2)*math.Sin(deltaLon/2)

	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))

	return R * c
}

func estimateDuration(distanceKm float64) int {
	// Estimate: 30 km/h average speed
	return int(distanceKm * 2)
}

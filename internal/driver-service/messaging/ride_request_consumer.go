package messaging

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	driverService "ride-hail/internal/driver-service/service"
	"ride-hail/internal/logger"
	"ride-hail/internal/models"
	"ride-hail/internal/rabbitmq"
)

func generateOfferID(rideID string) string {
	bytes := make([]byte, 4)
	rand.Read(bytes)
	randomHex := hex.EncodeToString(bytes)
	return fmt.Sprintf("offer_%s_%s", rideID, randomHex)
}

type RideRequestConsumer struct {
	mq            *rabbitmq.RabbitMQService
	service       driverService.DriverServiceInterface
	log           *logger.Logger
	pendingOffers sync.Map
	hub           HubInterface
}

type HubInterface interface {
	SendToDriver(driverID string, message interface{}) error
	IsDriverConnected(driverID string) bool
}

type PendingOffer struct {
	OfferID      string
	RideID       string
	DriverID     string
	ExpiresAt    time.Time
	ResponseChan chan *models.DriverResponse
	CancelFunc   context.CancelFunc
}

func NewRideRequestConsumer(
	mq *rabbitmq.RabbitMQService,
	service driverService.DriverServiceInterface,
	hub HubInterface,
	log *logger.Logger,
) *RideRequestConsumer {
	return &RideRequestConsumer{
		mq:      mq,
		service: service,
		hub:     hub,
		log:     log.WithAction("ride_request_consumer"),
	}
}

type RideRequest struct {
	RideID              string             `json:"ride_id"`
	RideNumber          string             `json:"ride_number"`
	PickupLocation      LocationData       `json:"pickup_location"`
	DestinationLocation LocationData       `json:"destination_location"`
	RideType            models.VehicleType `json:"ride_type"`
	EstimatedFare       float64            `json:"estimated_fare"`
	MaxDistanceKM       float64            `json:"max_distance_km"`
	TimeoutSeconds      int                `json:"timeout_seconds"`
	CorrelationID       string             `json:"correlation_id"`
}

type LocationData struct {
	Lat     float64 `json:"lat"`
	Lng     float64 `json:"lng"`
	Address string  `json:"address"`
}

func (c *RideRequestConsumer) StartConsuming(ctx context.Context) error {
	queueName := "driver_matching"
	exchange := "ride_topic"
	routingKey := "ride.request.*"

	if err := c.mq.DeclareQueue(queueName, true, false, false, false, nil); err != nil {
		return fmt.Errorf("failed to declare queue: %w", err)
	}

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
		case msg, ok := <-msgs:
			if !ok {
				c.log.Error("RabbitMQ message channel closed", nil)
				return fmt.Errorf("RabbitMQ message channel closed")
			}

			if len(msg.Body) == 0 {
				c.log.Debug("Received empty message, skipping")
				continue
			}

			if err := c.handleRideRequest(ctx, msg.Body, msg.RoutingKey); err != nil {
				c.log.Error("Failed to handle ride request", err)
				msg.Nack(false, false)
			} else {
				msg.Ack(false)
			}
		}
	}
}

func (c *RideRequestConsumer) handleRideRequest(ctx context.Context, body []byte, routingKey string) error {
	if len(body) == 0 {
		return fmt.Errorf("received empty message")
	}

	var request RideRequest
	if err := json.Unmarshal(body, &request); err != nil {
		return fmt.Errorf("failed to unmarshal ride request: %w", err)
	}

	c.log.Info("Processing ride request",
		logger.F("ride_id", request.RideID),
		logger.F("ride_number", request.RideNumber),
		logger.F("ride_type", request.RideType),
		logger.F("correlation_id", request.CorrelationID))

	radiusKM := request.MaxDistanceKM
	if radiusKM == 0 {
		radiusKM = 5.0
	}

	nearbyDrivers, err := c.service.FindNearbyDrivers(
		ctx,
		request.PickupLocation.Lat,
		request.PickupLocation.Lng,
		request.RideType,
		radiusKM,
	)
	if err != nil {
		c.log.Error("Failed to find nearby drivers", err, logger.F("ride_id", request.RideID))
		return c.publishNoDriversAvailable(request)
	}

	if len(nearbyDrivers) == 0 {
		c.log.Info("No drivers available for ride", logger.F("ride_id", request.RideID))
		return c.publishNoDriversAvailable(request)
	}

	c.log.Info("Found nearby drivers",
		logger.F("ride_id", request.RideID),
		logger.F("count", len(nearbyDrivers)))

	maxDriversToTry := 5
	if len(nearbyDrivers) < maxDriversToTry {
		maxDriversToTry = len(nearbyDrivers)
	}

	timeoutPerDriver := time.Duration(request.TimeoutSeconds) * time.Second
	if timeoutPerDriver == 0 {
		timeoutPerDriver = 30 * time.Second
	}

	for i := 0; i < maxDriversToTry; i++ {
		driver := nearbyDrivers[i]

		if !c.hub.IsDriverConnected(driver.ID) {
			c.log.Debug("Driver not connected via WebSocket, skipping",
				logger.F("driver_id", driver.ID))
			continue
		}

		c.log.Info("Sending ride offer to driver",
			logger.F("ride_id", request.RideID),
			logger.F("driver_id", driver.ID),
			logger.F("driver_distance_km", driver.DistanceKM))

		accepted, driverResponse, err := c.sendOfferAndWait(ctx, request, driver, timeoutPerDriver)
		if err != nil {
			c.log.Error("Failed to send offer to driver", err,
				logger.F("driver_id", driver.ID),
				logger.F("ride_id", request.RideID))
			continue
		}

		if accepted {
			c.log.Info("Driver accepted ride",
				logger.F("ride_id", request.RideID),
				logger.F("driver_id", driver.ID))

			return c.publishDriverAccepted(request, driver, driverResponse)
		}

		c.log.Info("Driver rejected ride, trying next",
			logger.F("ride_id", request.RideID),
			logger.F("driver_id", driver.ID))
	}

	c.log.Info("No driver accepted the ride", logger.F("ride_id", request.RideID))
	return c.publishNoDriversAvailable(request)
}

func (c *RideRequestConsumer) sendOfferAndWait(
	ctx context.Context,
	request RideRequest,
	driver *models.NearbyDriver,
	timeout time.Duration,
) (bool, *models.DriverResponse, error) {
	offerID := generateOfferID(request.RideID)

	offerCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	responseChan := make(chan *models.DriverResponse, 1)
	// defer close(responseChan) // ❌ ЭТО СТРОКА ВЫЗЫВАЕТ ПАНИКУ (УДАЛЕНО)

	pendingOffer := &PendingOffer{
		OfferID:      offerID,
		RideID:       request.RideID,
		DriverID:     driver.ID,
		ExpiresAt:    time.Now().Add(timeout),
		ResponseChan: responseChan,
		CancelFunc:   cancel,
	}

	c.pendingOffers.Store(offerID, pendingOffer)

	defer func() {
		c.pendingOffers.Delete(offerID)
	}()

	driverEarnings := request.EstimatedFare * 0.8

	rideOffer := models.RideOffer{
		OfferID:             offerID,
		RideID:              request.RideID,
		RideNumber:          request.RideNumber,
		PickupLocation:      convertLocationDataToModelLocationData(request.PickupLocation),
		DestinationLocation: convertLocationDataToModelLocationData(request.DestinationLocation),
		DriverEarnings:      driverEarnings,
		DistanceToPickupKM:  driver.DistanceKM,
		EstimatedDuration:   15,
		ExpiresAt:           pendingOffer.ExpiresAt,
	}

	message := models.WebSocketMessage{
		Type:      models.WSMsgTypeRideOffer,
		Data:      rideOffer,
		Timestamp: time.Now(),
	}

	if err := c.hub.SendToDriver(driver.ID, message); err != nil {
		return false, nil, fmt.Errorf("failed to send offer via WebSocket: %w", err)
	}

	c.log.Info("Ride offer sent, waiting for response",
		logger.F("offer_id", offerID),
		logger.F("driver_id", driver.ID),
		logger.F("timeout_seconds", timeout.Seconds()))

	select {
	case response := <-responseChan:
		return response.Accepted, response, nil
	case <-offerCtx.Done():
		c.log.Info("Ride offer timed out",
			logger.F("offer_id", offerID),
			logger.F("driver_id", driver.ID))
		return false, nil, nil
	}
}

// HandleDriverResponse теперь публичный метод
func (c *RideRequestConsumer) HandleDriverResponse(offerID string, response *models.DriverResponse) error {
	value, exists := c.pendingOffers.Load(offerID)
	if !exists {
		return fmt.Errorf("offer not found or expired: %s", offerID)
	}

	pendingOffer, ok := value.(*PendingOffer)
	if !ok {
		return fmt.Errorf("invalid offer data for: %s", offerID)
	}

	if pendingOffer.DriverID != response.DriverID {
		return fmt.Errorf("driver_id mismatch for offer %s", offerID)
	}

	c.log.Info("Received driver response",
		logger.F("offer_id", offerID),
		logger.F("driver_id", response.DriverID),
		logger.F("accepted", response.Accepted))

	// ✅ ИСПРАВЛЕНИЕ: Безопасная отправка в канал
	// Используем select+default, чтобы не блокироваться и не паниковать,
	// если канал (теоретически) закрыт.
	select {
	case pendingOffer.ResponseChan <- response:
		return nil
	default:
		// Это может случиться, если sendOfferAndWait уже вышел по таймауту,
		// но HandleDriverResponse успел получить offer до его удаления из sync.Map.
		// Канал responseChan (буферизованный) может быть еще не закрыт, но уже никто не слушает.
		c.log.Error("Failed to send response to internal channel",
			fmt.Errorf("channel full or closed"),
			logger.F("offer_id", offerID))
		return fmt.Errorf("failed to send response to channel (timeout or closed)")
	}
}

func (c *RideRequestConsumer) publishDriverAccepted(
	request RideRequest,
	driver *models.NearbyDriver,
	response *models.DriverResponse,
) error {
	matchResponse := map[string]interface{}{
		"ride_id":                   request.RideID,
		"driver_id":                 driver.ID,
		"accepted":                  true,
		"estimated_arrival_minutes": 3,
		"driver_location": map[string]float64{
			"latitude":  response.Location.Latitude,
			"longitude": response.Location.Longitude,
		},
		"driver_info": map[string]interface{}{
			"name":   "Driver Name",
			"rating": driver.Rating,
			"vehicle": map[string]string{
				"make":  "Toyota",
				"model": "Camry",
				"color": "White",
				"plate": driver.LicenseNumber,
			},
		},
		"correlation_id": request.CorrelationID,
	}

	responseData, err := json.Marshal(matchResponse)
	if err != nil {
		return fmt.Errorf("failed to marshal match response: %w", err)
	}

	routingKey := fmt.Sprintf("driver.response.%s", request.RideID)
	if err := c.mq.Publish("driver_topic", routingKey, responseData); err != nil {
		c.log.Error("Failed to publish driver acceptance", err)
		return err
	}

	c.log.Info("Published driver acceptance",
		logger.F("ride_id", request.RideID),
		logger.F("driver_id", driver.ID),
		logger.F("routing_key", routingKey))

	return nil
}

func (c *RideRequestConsumer) publishNoDriversAvailable(request RideRequest) error {
	noDriversResponse := map[string]interface{}{
		"ride_id":        request.RideID,
		"accepted":       false,
		"error":          "no_drivers_available",
		"message":        "No available drivers found for this ride",
		"correlation_id": request.CorrelationID,
	}

	responseData, err := json.Marshal(noDriversResponse)
	if err != nil {
		return fmt.Errorf("failed to marshal no drivers response: %w", err)
	}

	routingKey := fmt.Sprintf("driver.response.%s", request.RideID)
	if err := c.mq.Publish("driver_topic", routingKey, responseData); err != nil {
		c.log.Error("Failed to publish no drivers available", err)
		return err
	}

	c.log.Info("Published no drivers available",
		logger.F("ride_id", request.RideID),
		logger.F("routing_key", routingKey))

	return nil
}

func convertLocationDataToModelLocationData(coord LocationData) models.LocationData {
	return models.LocationData{
		Latitude:  coord.Lat,
		Longitude: coord.Lng,
		Address:   coord.Address,
	}
}

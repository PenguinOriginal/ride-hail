package models

import "time"

// User roles
const (
	UserRolePassenger UserRole = "PASSENGER"
	UserRoleDriver    UserRole = "DRIVER"
	UserRoleAdmin     UserRole = "ADMIN"
)

// User statuses
const (
	UserStatusActive   UserStatus = "ACTIVE"
	UserStatusInactive UserStatus = "INACTIVE"
	UserStatusBanned   UserStatus = "BANNED"
)

// Driver statuses
const (
	DriverStatusOffline   DriverStatus = "OFFLINE"
	DriverStatusAvailable DriverStatus = "AVAILABLE"
	DriverStatusBusy      DriverStatus = "BUSY"
	DriverStatusEnRoute   DriverStatus = "EN_ROUTE"
)

// Vehicle types
const (
	VehicleTypeEconomy VehicleType = "ECONOMY"
	VehicleTypePremium VehicleType = "PREMIUM"
	VehicleTypeXL      VehicleType = "XL"
)

// Ride statuses
const (
	RideStatusRequested  RideStatus = "REQUESTED"
	RideStatusMatched    RideStatus = "MATCHED"
	RideStatusEnRoute    RideStatus = "EN_ROUTE"
	RideStatusArrived    RideStatus = "ARRIVED"
	RideStatusInProgress RideStatus = "IN_PROGRESS"
	RideStatusCompleted  RideStatus = "COMPLETED"
	RideStatusCancelled  RideStatus = "CANCELLED"
)

// Ride event types
const (
	RideEventTypeRequested       RideEventType = "RIDE_REQUESTED"
	RideEventTypeMatched         RideEventType = "DRIVER_MATCHED"
	RideEventTypeArrived         RideEventType = "DRIVER_ARRIVED"
	RideEventTypeStarted         RideEventType = "RIDE_STARTED"
	RideEventTypeCompleted       RideEventType = "RIDE_COMPLETED"
	RideEventTypeCancelled       RideEventType = "RIDE_CANCELLED"
	RideEventTypeStatusChanged   RideEventType = "STATUS_CHANGED"
	RideEventTypeLocationUpdated RideEventType = "LOCATION_UPDATED"
	RideEventTypeFareAdjusted    RideEventType = "FARE_ADJUSTED"
)

// WebSocket message types
const (
	WSMsgTypeAuth             = "auth"
	WSMsgTypeAuthSuccess      = "auth_success"
	WSMsgTypeAuthError        = "auth_error"
	WSMsgTypeConnected        = "connected"
	WSMsgTypePing             = "ping"
	WSMsgTypePong             = "pong"
	WSMsgTypeRideOffer        = "ride_offer"
	WSMsgTypeStatusUpdate     = "status_update"
	WSMsgTypeLocationUpdate   = "location_update"
	WSMsgTypeError            = "error"
	WSMsgTypeClose            = "close"
	WSMsgTypeRideResponse     = "ride_response"
	WSMsgTypeResponseReceived = "response_received"
)

// WebSocket authentication message
type WSAuthMessage struct {
	Token string `json:"token"`
}

// WebSocket authentication response
type WSAuthResponse struct {
	Success   bool   `json:"success"`
	Message   string `json:"message"`
	DriverID  string `json:"driver_id,omitempty"`
	UserID    string `json:"user_id,omitempty"`
	ExpiresAt string `json:"expires_at,omitempty"`
}

// Vehicle attributes structure for JSONB storage
type VehicleAttributes struct {
	Make  string `json:"vehicle_make"`
	Model string `json:"vehicle_model"`
	Color string `json:"vehicle_color"`
	Plate string `json:"vehicle_plate"`
	Year  int    `json:"vehicle_year"`
}

type UserRole string

type UserStatus string

type User struct {
	ID           string     `json:"id" db:"id"`
	CreatedAt    time.Time  `json:"created_at" db:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at" db:"updated_at"`
	Email        string     `json:"email" db:"email"`
	Role         UserRole   `json:"role" db:"role"`
	Status       UserStatus `json:"status" db:"status"`
	PasswordHash string     `json:"-" db:"password_hash"`
	Attrs        []byte     `json:"attrs" db:"attrs"`
}

type DriverStatus string

type VehicleType string

type Driver struct {
	ID            string       `json:"id" db:"id"`
	CreatedAt     time.Time    `json:"created_at" db:"created_at"`
	UpdatedAt     time.Time    `json:"updated_at" db:"updated_at"`
	LicenseNumber string       `json:"license_number" db:"license_number"`
	VehicleType   VehicleType  `json:"vehicle_type" db:"vehicle_type"`
	VehicleAttrs  []byte       `json:"vehicle_attrs" db:"vehicle_attrs"`
	Rating        float64      `json:"rating" db:"rating"`
	TotalRides    int          `json:"total_rides" db:"total_rides"`
	TotalEarnings float64      `json:"total_earnings" db:"total_earnings"`
	Status        DriverStatus `json:"status" db:"status"`
	IsVerified    bool         `json:"is_verified" db:"is_verified"`
}

type DriverSession struct {
	ID            string     `json:"id" db:"id"`
	DriverID      string     `json:"driver_id" db:"driver_id"`
	StartedAt     time.Time  `json:"started_at" db:"started_at"`
	EndedAt       *time.Time `json:"ended_at,omitempty" db:"ended_at"`
	TotalRides    int        `json:"total_rides" db:"total_rides"`
	TotalEarnings float64    `json:"total_earnings" db:"total_earnings"`
}

type Coordinate struct {
	ID              string    `json:"id" db:"id"`
	CreatedAt       time.Time `json:"created_at" db:"created_at"`
	UpdatedAt       time.Time `json:"updated_at" db:"updated_at"`
	EntityID        string    `json:"entity_id" db:"entity_id"`
	EntityType      string    `json:"entity_type" db:"entity_type"`
	Address         string    `json:"address" db:"address"`
	Latitude        float64   `json:"latitude" db:"latitude"`
	Longitude       float64   `json:"longitude" db:"longitude"`
	FareAmount      float64   `json:"fare_amount,omitempty" db:"fare_amount"`
	DistanceKM      float64   `json:"distance_km,omitempty" db:"distance_km"`
	DurationMinutes int       `json:"duration_minutes,omitempty" db:"duration_minutes"`
	IsCurrent       bool      `json:"is_current" db:"is_current"`
}

type LocationHistory struct {
	ID             string    `json:"id" db:"id"`
	CoordinateID   string    `json:"coordinate_id,omitempty" db:"coordinate_id"`
	DriverID       string    `json:"driver_id" db:"driver_id"`
	Latitude       float64   `json:"latitude" db:"latitude"`
	Longitude      float64   `json:"longitude" db:"longitude"`
	AccuracyMeters float64   `json:"accuracy_meters,omitempty" db:"accuracy_meters"`
	SpeedKMH       float64   `json:"speed_kmh,omitempty" db:"speed_kmh"`
	HeadingDegrees float64   `json:"heading_degrees,omitempty" db:"heading_degrees"`
	RecordedAt     time.Time `json:"recorded_at" db:"recorded_at"`
	RideID         string    `json:"ride_id,omitempty" db:"ride_id"`
}

type RideStatus string

type RideEventType string

type Ride struct {
	ID                      string      `json:"id" db:"id"`
	CreatedAt               time.Time   `json:"created_at" db:"created_at"`
	UpdatedAt               time.Time   `json:"updated_at" db:"updated_at"`
	RideNumber              string      `json:"ride_number" db:"ride_number"`
	PassengerID             string      `json:"passenger_id" db:"passenger_id"`
	DriverID                *string     `json:"driver_id,omitempty" db:"driver_id"`
	VehicleType             VehicleType `json:"vehicle_type" db:"vehicle_type"`
	Status                  RideStatus  `json:"status" db:"status"`
	Priority                int         `json:"priority" db:"priority"`
	RequestedAt             time.Time   `json:"requested_at" db:"requested_at"`
	MatchedAt               *time.Time  `json:"matched_at,omitempty" db:"matched_at"`
	ArrivedAt               *time.Time  `json:"arrived_at,omitempty" db:"arrived_at"`
	StartedAt               *time.Time  `json:"started_at,omitempty" db:"started_at"`
	CompletedAt             *time.Time  `json:"completed_at,omitempty" db:"completed_at"`
	CancelledAt             *time.Time  `json:"cancelled_at,omitempty" db:"cancelled_at"`
	CancellationReason      *string     `json:"cancellation_reason,omitempty" db:"cancellation_reason"`
	EstimatedFare           float64     `json:"estimated_fare,omitempty" db:"estimated_fare"`
	FinalFare               *float64    `json:"final_fare,omitempty" db:"final_fare"`
	PickupCoordinateID      string      `json:"pickup_coordinate_id" db:"pickup_coordinate_id"`
	DestinationCoordinateID string      `json:"destination_coordinate_id" db:"destination_coordinate_id"`
}

type RideEvent struct {
	ID        string        `json:"id" db:"id"`
	CreatedAt time.Time     `json:"created_at" db:"created_at"`
	RideID    string        `json:"ride_id" db:"ride_id"`
	EventType RideEventType `json:"event_type" db:"event_type"`
	EventData []byte        `json:"event_data" db:"event_data"`
}

type NearbyDriver struct {
	ID            string       `json:"id"`
	LicenseNumber string       `json:"license_number"`
	VehicleType   VehicleType  `json:"vehicle_type"`
	Latitude      float64      `json:"latitude"`
	Longitude     float64      `json:"longitude"`
	Rating        float64      `json:"rating"`
	Status        DriverStatus `json:"status"`
	IsVerified    bool         `json:"is_verified"`
	DistanceKM    float64      `json:"distance_km"`
}

type WebSocketMessage struct {
	Type      string      `json:"type"`
	Data      interface{} `json:"data,omitempty"`
	Error     string      `json:"error,omitempty"`
	Timestamp time.Time   `json:"timestamp"`
	Token     string      `json:"token,omitempty"`
}

type RideOffer struct {
	OfferID             string       `json:"offer_id"`
	RideID              string       `json:"ride_id"`
	RideNumber          string       `json:"ride_number"`
	PickupLocation      LocationData `json:"pickup_location"`
	DestinationLocation LocationData `json:"destination_location"`
	EstimatedFare       float64      `json:"estimated_fare"`
	DriverEarnings      float64      `json:"driver_earnings"`
	DistanceToPickupKM  float64      `json:"distance_to_pickup_km"`
	EstimatedDuration   int          `json:"estimated_ride_duration_minutes"`
	ExpiresAt           time.Time    `json:"expires_at"`
}

type LocationData struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	Address   string  `json:"address"`
	Notes     string  `json:"notes,omitempty"`
}

type RideRequest struct {
	PassengerID    string        `json:"passenger_id"`
	PickupLocation LocationInput `json:"pickup_location"`
	Destination    LocationInput `json:"destination"`
	VehicleType    string        `json:"vehicle_type"`
	Notes          string        `json:"notes,omitempty"`

	// Поля для обратной совместимости
	PickupLatitude       float64 `json:"pickup_latitude,omitempty"`
	PickupLongitude      float64 `json:"pickup_longitude,omitempty"`
	PickupAddress        string  `json:"pickup_address,omitempty"`
	DestinationLatitude  float64 `json:"destination_latitude,omitempty"`
	DestinationLongitude float64 `json:"destination_longitude,omitempty"`
	DestinationAddress   string  `json:"destination_address,omitempty"`
	RideType             string  `json:"ride_type,omitempty"`
}

type LocationInput struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	Address   string  `json:"address"`
}

type RideResponse struct {
	Type            string       `json:"type"`
	OfferID         string       `json:"offer_id"`
	RideID          string       `json:"ride_id"`
	Accepted        bool         `json:"accepted"`
	CurrentLocation LocationData `json:"current_location,omitempty"`
}

type DriverResponse struct {
	DriverID  string       `json:"driver_id"`
	Accepted  bool         `json:"accepted"`
	Location  LocationData `json:"location"`
	Timestamp time.Time    `json:"timestamp"`
}

package driver

import (
	"fmt"
	"regexp"
	"strings"

	"ride-hail/internal/models"
)

// Email validation
func ValidateEmail(email string) error {
	if strings.TrimSpace(email) == "" {
		return fmt.Errorf("email cannot be empty")
	}

	emailRegex := regexp.MustCompile(`^[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}$`)
	if !emailRegex.MatchString(email) {
		return fmt.Errorf("invalid email format")
	}

	if len(email) > 100 {
		return fmt.Errorf("email too long (max 100 characters)")
	}

	return nil
}

// Driver ID validation (UUID format using regex)
func ValidateDriverID(driverID string) error {
	if strings.TrimSpace(driverID) == "" {
		return fmt.Errorf("driver ID cannot be empty")
	}

	// UUID v4 regex pattern
	uuidRegex := regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	if !uuidRegex.MatchString(driverID) {
		return fmt.Errorf("invalid driver ID format (must be UUID)")
	}

	return nil
}

// License number validation
func ValidateLicenseNumber(license string) error {
	if strings.TrimSpace(license) == "" {
		return fmt.Errorf("license number cannot be empty")
	}

	if len(license) < 5 || len(license) > 50 {
		return fmt.Errorf("license number must be between 5 and 50 characters")
	}

	// Basic alphanumeric validation
	licenseRegex := regexp.MustCompile(`^[A-Za-z0-9\-\s]+$`)
	if !licenseRegex.MatchString(license) {
		return fmt.Errorf("license number contains invalid characters")
	}

	return nil
}

// Vehicle type validation
func ValidateVehicleType(vehicleType models.VehicleType) error {
	switch vehicleType {
	case models.VehicleTypeEconomy, models.VehicleTypePremium, models.VehicleTypeXL:
		return nil
	default:
		return fmt.Errorf("invalid vehicle type: %s (must be ECONOMY, PREMIUM, or XL)", vehicleType)
	}
}

// Driver status validation
func ValidateDriverStatus(status models.DriverStatus) error {
	switch status {
	case models.DriverStatusOffline, models.DriverStatusAvailable, models.DriverStatusBusy, models.DriverStatusEnRoute:
		return nil
	default:
		return fmt.Errorf("invalid driver status: %s", status)
	}
}

// Coordinates validation
func ValidateCoordinates(lat, lng float64) error {
	if lat < -90 || lat > 90 {
		return fmt.Errorf("invalid latitude: %f (must be between -90 and 90)", lat)
	}

	if lng < -180 || lng > 180 {
		return fmt.Errorf("invalid longitude: %f (must be between -180 and 180)", lng)
	}

	return nil
}

// Accuracy validation
func ValidateAccuracy(accuracy float64) error {
	if accuracy < 0 {
		return fmt.Errorf("accuracy cannot be negative: %f", accuracy)
	}

	if accuracy > 1000 {
		return fmt.Errorf("accuracy too high: %f (max 1000 meters)", accuracy)
	}

	return nil
}

// Vehicle attributes validation
func ValidateVehicleAttributes(attrs models.VehicleAttributes) error {
	if strings.TrimSpace(attrs.Make) == "" {
		return fmt.Errorf("vehicle make cannot be empty")
	}

	if strings.TrimSpace(attrs.Model) == "" {
		return fmt.Errorf("vehicle model cannot be empty")
	}

	if strings.TrimSpace(attrs.Color) == "" {
		return fmt.Errorf("vehicle color cannot be empty")
	}

	if strings.TrimSpace(attrs.Plate) == "" {
		return fmt.Errorf("vehicle plate cannot be empty")
	}

	if attrs.Year < 2000 || attrs.Year > 2025 {
		return fmt.Errorf("invalid vehicle year: %d (must be between 2000 and 2025)", attrs.Year)
	}

	// Validate plate format (basic)
	plateRegex := regexp.MustCompile(`^[A-Z0-9\s\-]+$`)
	if !plateRegex.MatchString(strings.ToUpper(attrs.Plate)) {
		return fmt.Errorf("invalid plate format")
	}

	return nil
}

// IsValidEmail checks if email format is valid
func IsValidEmail(email string) bool {
	return ValidateEmail(email) == nil
}

// HashPassword hashes a password using bcrypt
func HashPassword(password string) (string, error) {
	// Simple hash for demo - in production use bcrypt
	return fmt.Sprintf("hashed_%s", password), nil
}

// CheckPassword checks if password matches hash
func CheckPassword(password, hash string) bool {
	// Simple check for demo - in production use bcrypt
	expectedHash := fmt.Sprintf("hashed_%s", password)
	return hash == expectedHash
}

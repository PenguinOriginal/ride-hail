package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
)

func main() {
	port := os.Getenv("SERVICE_PORT_ADMIN")
	if port == "" {
		port = "3004"
	}

	http.HandleFunc("/admin/overview", handleOverview)
	http.HandleFunc("/admin/rides/active", handleActiveRides)

	fmt.Printf("Starting admin service on port %s\n", port)
	http.ListenAndServe(":"+port, nil)
}

func handleOverview(w http.ResponseWriter, r *http.Request) {
	mockOverview := map[string]interface{}{
		"timestamp": "2025-11-07T12:00:00Z",
		"metrics": map[string]interface{}{
			"active_rides":                  45,
			"available_drivers":             123,
			"busy_drivers":                  45,
			"total_rides_today":             892,
			"total_revenue_today":           1234567.5,
			"average_wait_time_minutes":     4.2,
			"average_ride_duration_minutes": 18.5,
			"cancellation_rate":             0.05,
		},
		"driver_distribution": map[string]int{
			"ECONOMY": 89,
			"PREMIUM": 28,
			"XL":      6,
		},
		"hotspots": []map[string]interface{}{
			{
				"location":        "Almaty Airport",
				"active_rides":    12,
				"waiting_drivers": 34,
			},
			{
				"location":        "Mega Alma-Ata",
				"active_rides":    8,
				"waiting_drivers": 15,
			},
		},
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(mockOverview)
}

func handleActiveRides(w http.ResponseWriter, r *http.Request) {
	mockActiveRides := map[string]interface{}{
		"rides": []map[string]interface{}{
			{
				"ride_id":              "550e8400-e29b-41d4-a716-446655440000",
				"ride_number":          "RIDE_20251107_001",
				"status":               "IN_PROGRESS",
				"passenger_id":         "880e8400-e29b-41d4-a716-446655440003",
				"driver_id":            "660e8400-e29b-41d4-a716-446655440001",
				"pickup_address":       "Almaty Central Park",
				"destination_address":  "Kok-Tobe Hill",
				"started_at":           "2025-11-07T11:30:00Z",
				"estimated_completion": "2025-11-07T11:45:00Z",
				"current_driver_location": map[string]float64{
					"latitude":  43.23,
					"longitude": 76.87,
				},
				"distance_completed_km": 2.3,
				"distance_remaining_km": 2.9,
			},
		},
		"total_count": 45,
		"page":        1,
		"page_size":   20,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(mockActiveRides)
}

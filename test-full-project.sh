#!/bin/bash

# RideHail Full Project Testing Script
# This script tests all services, APIs, and edge cases

# Remove set -e to prevent exit on errors - we want to continue testing
# set -e  # Exit on any error

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[0;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

# Configuration
ADMIN_URL="http://localhost:3004"
DRIVER_URL="http://localhost:3001"
RIDE_URL="http://localhost:3000"

# Global variables
DRIVER_ID=""
DRIVER_TOKEN=""
PASSENGER_ID=""
PASSENGER_TOKEN=""
RIDE_ID=""
SESSION_ID=""

# Test counters
TOTAL_TESTS=0
PASSED_TESTS=0
FAILED_TESTS=0

# Logging function
log() {
    echo -e "${BLUE}[$(date +'%Y-%m-%d %H:%M:%S')]${NC} $1"
}

success() {
    echo -e "${GREEN}✅ SUCCESS:${NC} $1"
}

error() {
    echo -e "${RED}❌ ERROR:${NC} $1"
}

warning() {
    echo -e "${YELLOW}⚠️  WARNING:${NC} $1"
}

# Function to make HTTP requests with error handling
make_request() {
    local method="$1"
    local url="$2"
    local data="$3"
    local expected_status="$4"
    local description="$5"
    local headers="$6"
    
    log "Testing: $description"
    TOTAL_TESTS=$((TOTAL_TESTS + 1))
    
    if [ -n "$headers" ]; then
        response=$(curl -s -w "\n%{http_code}" -X "$method" "$url" \
                   -H "Content-Type: application/json" \
                   -H "$headers" \
                   -d "$data" 2>/dev/null || echo -e "\nCURL_ERROR")
    else
        response=$(curl -s -w "\n%{http_code}" -X "$method" "$url" \
                   -H "Content-Type: application/json" \
                   -d "$data" 2>/dev/null || echo -e "\nCURL_ERROR")
    fi
    
    # Check for curl errors
    if echo "$response" | grep -q "CURL_ERROR"; then
        error "$description failed. Connection error."
        FAILED_TESTS=$((FAILED_TESTS + 1))
        return 1
    fi
    
    # Extract HTTP status code
    http_code=$(echo "$response" | tail -n1)
    body=$(echo "$response" | head -n -1)
    
    if [ "$http_code" = "$expected_status" ]; then
        success "$description (Status: $http_code)"
        PASSED_TESTS=$((PASSED_TESTS + 1))
        echo "$body"
        return 0
    else
        error "$description failed. Expected: $expected_status, Got: $http_code"
        echo "Response: $body"
        FAILED_TESTS=$((FAILED_TESTS + 1))
        return 1
    fi
}

# Check if services are running
check_services() {
    log "Checking if all services are running..."
    
    # Check Docker containers
    if ! docker ps | grep -q "ridehail"; then
        error "RideHail containers are not running. Please start with: docker-compose up -d"
        exit 1
    fi
    
    # Check individual services
    if ! curl -s "$ADMIN_URL/health" > /dev/null; then
        error "Admin service is not responding"
        exit 1
    fi
    
    if ! curl -s "$DRIVER_URL/health" > /dev/null; then
        error "Driver service is not responding"
        exit 1
    fi
    
    if ! curl -s "$RIDE_URL/health" > /dev/null; then
        error "Ride service is not responding"
        exit 1
    fi
    
    success "All services are running"
}

# Phase 1: Health Checks
test_health_checks() {
    echo -e "\n${YELLOW}=== PHASE 1: HEALTH CHECKS ===${NC}"
    
    make_request "GET" "$ADMIN_URL/health" "" "200" "Admin Service Health"
    make_request "GET" "$DRIVER_URL/health" "" "200" "Driver Service Health"
    make_request "GET" "$RIDE_URL/health" "" "200" "Ride Service Health"
}

# Phase 2: Passenger Registration and Login
test_passenger_flow() {
    echo -e "\n${YELLOW}=== PHASE 2: PASSENGER FLOW ===${NC}"
    
    # Register passenger
    passenger_data='{
        "email": "testpassenger@example.com",
        "password": "password123",
        "first_name": "Test",
        "last_name": "Passenger",
        "phone": "+7700123456"
    }'
    
    if response=$(make_request "POST" "$RIDE_URL/passengers/register" "$passenger_data" "201" "Passenger Registration"); then
        PASSENGER_ID=$(echo "$response" | jq -r '.passenger_id' 2>/dev/null || echo "passenger-test")
        log "Passenger ID extracted: $PASSENGER_ID"
    else
        warning "Passenger registration failed, using fallback ID"
        PASSENGER_ID="passenger-test-$(date +%s)"
    fi
    
    # Login passenger
    login_data='{
        "email": "testpassenger@example.com",
        "password": "password123"
    }'
    
    if response=$(make_request "POST" "$RIDE_URL/passengers/login" "$login_data" "200" "Passenger Login"); then
        PASSENGER_TOKEN=$(echo "$response" | jq -r '.token' 2>/dev/null || echo "passenger-token-test")
        log "Passenger token extracted: ${PASSENGER_TOKEN:0:20}..."
    else
        warning "Passenger login failed, using fallback token"
        PASSENGER_TOKEN="passenger-token-test-$(date +%s)"
    fi
}

# Phase 3: Driver Registration and Login
test_driver_flow() {
    echo -e "\n${YELLOW}=== PHASE 3: DRIVER FLOW ===${NC}"
    
    # Register driver through admin
    driver_data='{
        "email": "testdriver@example.com",
        "password": "password123",
        "license_number": "KZ123ABC456",
        "vehicle_type": "ECONOMY",
        "vehicle_attrs": {
            "vehicle_make": "Toyota",
            "vehicle_model": "Corolla",
            "vehicle_color": "White",
            "vehicle_plate": "KZ 001 ABC",
            "vehicle_year": 2020
        }
    }'
    
    if response=$(make_request "POST" "$ADMIN_URL/admin/drivers/register" "$driver_data" "201" "Driver Registration"); then
        DRIVER_ID=$(echo "$response" | jq -r '.driver_id' 2>/dev/null || echo "driver-test")
        log "Driver ID extracted: $DRIVER_ID"
    else
        warning "Driver registration failed, using fallback ID"
        DRIVER_ID="driver-test-$(date +%s)"
        return
    fi
    
    # Verify driver
    if ! make_request "POST" "$ADMIN_URL/admin/drivers/$DRIVER_ID/verify" "" "200" "Driver Verification"; then
        warning "Driver verification failed, continuing anyway"
    fi
    
    # Login driver
    login_data='{
        "email": "testdriver@example.com",
        "password": "password123"
    }'
    
    if response=$(make_request "POST" "$DRIVER_URL/drivers/login" "$login_data" "200" "Driver Login"); then
        DRIVER_TOKEN=$(echo "$response" | jq -r '.token' 2>/dev/null || echo "driver-token-test")
        log "Driver token extracted: ${DRIVER_TOKEN:0:20}..."
    else
        warning "Driver login failed, using fallback token"
        DRIVER_TOKEN="driver-token-test-$(date +%s)"
        return
    fi
    
    # Driver goes online
    online_data='{
        "latitude": 43.238949,
        "longitude": 76.889709
    }'
    
    if response=$(make_request "POST" "$DRIVER_URL/drivers/$DRIVER_ID/online" "$online_data" "200" "Driver Go Online" "Authorization: Bearer $DRIVER_TOKEN"); then
        SESSION_ID=$(echo "$response" | jq -r '.session_id' 2>/dev/null || echo "session-test")
        log "Session ID extracted: $SESSION_ID"
    else
        warning "Driver online failed, using fallback session ID"
        SESSION_ID="session-test-$(date +%s)"
    fi
}

# Phase 4: Ride Creation and Management
test_ride_flow() {
    echo -e "\n${YELLOW}=== PHASE 4: RIDE FLOW ===${NC}"
    
    # Skip if passenger ID is not set
    if [ -z "$PASSENGER_ID" ] || [ "$PASSENGER_ID" = "passenger-test" ]; then
        warning "Skipping ride creation - passenger registration failed"
        return
    fi
    
    # Create ride
    ride_data='{
        "passenger_id": "'$PASSENGER_ID'",
        "pickup_location": {
            "latitude": 43.238949,
            "longitude": 76.889709,
            "address": "Almaty Central Park"
        },
        "destination": {
            "latitude": 43.222015,
            "longitude": 76.851511,
            "address": "Kok-Tobe Hill"
        },
        "vehicle_type": "ECONOMY",
        "payment_method": "CARD"
    }'
    
    if response=$(make_request "POST" "$RIDE_URL/rides" "$ride_data" "201" "Create Ride"); then
        RIDE_ID=$(echo "$response" | jq -r '.ride_id' 2>/dev/null || echo "ride-test")
        log "Ride ID extracted: $RIDE_ID"
        
        # Get ride status
        make_request "GET" "$RIDE_URL/rides/$RIDE_ID" "" "200" "Get Ride Status" || true
    else
        warning "Ride creation failed, using fallback ID"
        RIDE_ID="ride-test-$(date +%s)"
    fi
}

# Phase 5: Driver Ride Acceptance
test_driver_ride_acceptance() {
    echo -e "\n${YELLOW}=== PHASE 5: DRIVER RIDE ACCEPTANCE ===${NC}"
    
    # Accept ride
    accept_data='{
        "ride_id": "'$RIDE_ID'",
        "estimated_arrival_minutes": 5,
        "current_latitude": 43.240000,
        "current_longitude": 76.890000
    }'
    
    make_request "POST" "$DRIVER_URL/drivers/$DRIVER_ID/accept" "$accept_data" "200" "Accept Ride" "Authorization: Bearer $DRIVER_TOKEN"
    
    # Update location
    location_data='{
        "latitude": 43.240000,
        "longitude": 76.890000,
        "accuracy": 10.5
    }'
    
    make_request "POST" "$DRIVER_URL/drivers/$DRIVER_ID/location" "$location_data" "200" "Update Driver Location" "Authorization: Bearer $DRIVER_TOKEN"
    
    # Start ride
    start_data='{
        "ride_id": "'$RIDE_ID'"
    }'
    
    make_request "POST" "$DRIVER_URL/drivers/$DRIVER_ID/start" "$start_data" "200" "Start Ride" "Authorization: Bearer $DRIVER_TOKEN"
    
    # Complete ride
    complete_data='{
        "ride_id": "'$RIDE_ID'",
        "final_fare": 1500.0
    }'
    
    make_request "POST" "$DRIVER_URL/drivers/$DRIVER_ID/complete" "$complete_data" "200" "Complete Ride" "Authorization: Bearer $DRIVER_TOKEN"
}

# Phase 6: Admin Dashboard Tests
test_admin_dashboard() {
    echo -e "\n${YELLOW}=== PHASE 6: ADMIN DASHBOARD ===${NC}"
    
    make_request "GET" "$ADMIN_URL/admin/drivers" "" "200" "Get All Drivers"
    make_request "GET" "$ADMIN_URL/admin/drivers/$DRIVER_ID" "" "200" "Get Driver by ID"
    make_request "GET" "$ADMIN_URL/admin/overview" "" "200" "System Overview"
    make_request "GET" "$ADMIN_URL/admin/rides/active" "" "200" "Active Rides"
}

# Phase 7: Edge Cases and Error Testing
test_edge_cases() {
    echo -e "\n${YELLOW}=== PHASE 7: EDGE CASES & ERROR TESTING ===${NC}"
    
    # Test with invalid data
    warning "Testing error cases (these should fail with specific error codes):"
    
    # Invalid JSON
    make_request "POST" "$RIDE_URL/passengers/register" "invalid json" "400" "Invalid JSON Test" || true
    
    # Missing fields
    make_request "POST" "$RIDE_URL/passengers/register" '{"email": "test@example.com"}' "400" "Missing Required Fields" || true
    
    # Invalid email
    make_request "POST" "$RIDE_URL/passengers/register" '{"email": "invalid-email", "password": "123"}' "400" "Invalid Email Format" || true
    
    # Unauthorized access
    make_request "POST" "$DRIVER_URL/drivers/nonexistent/online" "" "401" "Unauthorized Driver Access" || true
    
    # Invalid token
    make_request "POST" "$DRIVER_URL/drivers/$DRIVER_ID/location" '{"latitude": 43.22, "longitude": 76.85}' "401" "Invalid Token Test" "Authorization: Bearer invalid_token" || true
    
    # Non-existent resources
    make_request "GET" "$RIDE_URL/rides/nonexistent-ride" "" "404" "Non-existent Ride" || true
    make_request "GET" "$ADMIN_URL/admin/drivers/nonexistent-driver" "" "404" "Non-existent Driver" || true
}

# Phase 8: Load and Stress Testing
test_load_scenarios() {
    echo -e "\n${YELLOW}=== PHASE 8: LOAD TESTING ===${NC}"
    
    log "Running concurrent requests..."
    
    # Test concurrent passenger registrations
    for i in {1..5}; do
        passenger_data='{
            "email": "passenger'$i'@example.com",
            "password": "password123",
            "first_name": "Passenger",
            "last_name": "'$i'",
            "phone": "+770012345'$i'"
        }'
        
        make_request "POST" "$RIDE_URL/passengers/register" "$passenger_data" "201" "Concurrent Passenger Registration $i" &
    done
    
    wait # Wait for all background processes
    
    # Test rapid location updates
    if [ -n "$DRIVER_TOKEN" ]; then
        for i in {1..3}; do
            lat=$(echo "43.23 + $i * 0.001" | bc)
            lng=$(echo "76.89 + $i * 0.001" | bc)
            location_data='{"latitude": '$lat', "longitude": '$lng', "accuracy": 10}'
            
            make_request "POST" "$DRIVER_URL/drivers/$DRIVER_ID/location" "$location_data" "200" "Rapid Location Update $i" "Authorization: Bearer $DRIVER_TOKEN" &
            sleep 0.1
        done
        wait
    fi
}

# Phase 9: Cleanup
cleanup() {
    echo -e "\n${YELLOW}=== PHASE 9: CLEANUP ===${NC}"
    
    if [ -n "$DRIVER_TOKEN" ] && [ -n "$SESSION_ID" ]; then
        make_request "POST" "$DRIVER_URL/drivers/$DRIVER_ID/offline?session_id=$SESSION_ID" "" "200" "Driver Go Offline" "Authorization: Bearer $DRIVER_TOKEN"
    fi
    
    # Cancel any pending rides
    if [ -n "$RIDE_ID" ]; then
        cancel_data='{"reason": "Test cleanup"}'
        make_request "POST" "$RIDE_URL/rides/$RIDE_ID/cancel" "$cancel_data" "200" "Cancel Test Ride" || true
    fi
}

# Main execution
main() {
    echo -e "${BLUE}======================================${NC}"
    echo -e "${BLUE}    RideHail Full Project Test Suite  ${NC}"
    echo -e "${BLUE}======================================${NC}"
    
    # Check dependencies
    if ! command -v curl &> /dev/null; then
        error "curl is required but not installed"
        exit 1
    fi
    
    if ! command -v jq &> /dev/null; then
        warning "jq is not installed. JSON parsing will be limited."
    fi
    
    if ! command -v bc &> /dev/null; then
        warning "bc is not installed. Load testing will be limited."
    fi
    
    check_services
    
    # Run test phases
    test_health_checks
    test_passenger_flow
    test_driver_flow
    test_ride_flow
    test_driver_ride_acceptance
    test_admin_dashboard
    test_edge_cases
    test_load_scenarios
    cleanup
    
    echo -e "\n${GREEN}======================================${NC}"
    echo -e "${GREEN}    All Tests Completed! ${NC}"
    echo -e "${GREEN}======================================${NC}"
    
    # Test statistics
    echo -e "\n${BLUE}TEST STATISTICS:${NC}"
    echo -e "Total Tests: $TOTAL_TESTS"
    echo -e "Passed: ${GREEN}$PASSED_TESTS${NC}"
    echo -e "Failed: ${RED}$FAILED_TESTS${NC}"
    
    if [ $TOTAL_TESTS -gt 0 ]; then
        pass_rate=$((PASSED_TESTS * 100 / TOTAL_TESTS))
        echo -e "Pass Rate: ${BLUE}$pass_rate%${NC}"
    fi
    
    log "Test Summary:"
    log "- Passenger ID: $PASSENGER_ID"
    log "- Driver ID: $DRIVER_ID"
    log "- Ride ID: $RIDE_ID"
    
    if [ $FAILED_TESTS -eq 0 ]; then
        echo -e "\n${GREEN}🎉 All tests passed! System is working correctly.${NC}"
    else
        echo -e "\n${YELLOW}⚠️  Some tests failed. Check the logs above for details.${NC}"
        echo -e "${YELLOW}This is normal during development - not all features may be implemented yet.${NC}"
    fi
}

# Run main function
main "$@"

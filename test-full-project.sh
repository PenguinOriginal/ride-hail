#!/bin/bash

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

# Configuration
RIDE_SERVICE_URL="${RIDE_SERVICE_URL:-http://localhost:3000}"
DRIVER_SERVICE_URL="${DRIVER_SERVICE_URL:-http://localhost:3001}"
ADMIN_SERVICE_URL="${ADMIN_SERVICE_URL:-http://localhost:3004}"
DRIVER_WS_URL="${DRIVER_WS_URL:-ws://localhost:3001}"

# Test counters
TESTS_PASSED=0
TESTS_FAILED=0
TESTS_TOTAL=0

# Temporary files
TEMP_DIR=$(mktemp -d)
trap "rm -rf $TEMP_DIR" EXIT

# Helper functions
log_info() {
    echo -e "${BLUE}[INFO]${NC} $1"
}

log_success() {
    echo -e "${GREEN}[✓]${NC} $1"
    ((TESTS_PASSED++))
    ((TESTS_TOTAL++))
}

log_error() {
    echo -e "${RED}[✗]${NC} $1"
    ((TESTS_FAILED++))
    ((TESTS_TOTAL++))
}

log_warning() {
    echo -e "${YELLOW}[!]${NC} $1"
}

# Wait for service to be ready
wait_for_service() {
    local url=$1
    local service_name=$2
    local max_attempts=30
    local attempt=0
    
    log_info "Waiting for $service_name to be ready..."
    
    while [ $attempt -lt $max_attempts ]; do
        if curl -s -f "$url/health" > /dev/null 2>&1; then
            log_success "$service_name is ready"
            return 0
        fi
        ((attempt++))
        sleep 1
    done
    
    log_error "$service_name failed to start within $max_attempts seconds"
    return 1
}

# Test health endpoints
test_health_endpoints() {
    log_info "Testing health endpoints..."
    
    # Ride Service
    response=$(curl -s -w "\n%{http_code}" "$RIDE_SERVICE_URL/health")
    http_code=$(echo "$response" | tail -n1)
    body=$(echo "$response" | head -n-1)
    
    if [ "$http_code" = "200" ] && echo "$body" | grep -q "ride-service"; then
        log_success "Ride Service health check passed"
    else
        log_error "Ride Service health check failed (HTTP $http_code)"
    fi
    
    # Driver Service
    response=$(curl -s -w "\n%{http_code}" "$DRIVER_SERVICE_URL/health")
    http_code=$(echo "$response" | tail -n1)
    body=$(echo "$response" | head -n-1)
    
    if [ "$http_code" = "200" ] && echo "$body" | grep -q "driver-service"; then
        log_success "Driver Service health check passed"
    else
        log_error "Driver Service health check failed (HTTP $http_code)"
    fi
    
    # Admin Service
    response=$(curl -s -w "\n%{http_code}" "$ADMIN_SERVICE_URL/health")
    http_code=$(echo "$response" | tail -n1)
    body=$(echo "$response" | head -n-1)
    
    if [ "$http_code" = "200" ] && echo "$body" | grep -q "admin-service"; then
        log_success "Admin Service health check passed"
    else
        log_error "Admin Service health check failed (HTTP $http_code)"
    fi
}

# Test driver registration via admin service
test_driver_registration() {
    log_info "Testing driver registration..."
    
    local request='{
        "email": "test.driver@example.com",
        "password": "password123",
        "license_number": "TEST123456",
        "vehicle_type": "ECONOMY",
        "vehicle_attrs": {
            "vehicle_make": "Toyota",
            "vehicle_model": "Camry",
            "vehicle_color": "White",
            "vehicle_plate": "KZ 777 TST",
            "vehicle_year": 2020
        }
    }'
    
    response=$(curl -s -w "\n%{http_code}" -X POST "$ADMIN_SERVICE_URL/admin/drivers/register" \
        -H "Content-Type: application/json" \
        -d "$request")
    
    http_code=$(echo "$response" | tail -n1)
    body=$(echo "$response" | head -n-1)
    
    if [ "$http_code" = "201" ]; then
        driver_id=$(echo "$body" | grep -o '"driver_id":"[^"]*"' | cut -d'"' -f4)
        if [ -n "$driver_id" ]; then
            echo "$driver_id" > "$TEMP_DIR/driver_id"
            log_success "Driver registration successful (ID: $driver_id)"
        else
            log_error "Driver registration returned 201 but no driver_id"
        fi
    else
        log_error "Driver registration failed (HTTP $http_code): $body"
    fi
}

# Test driver login
test_driver_login() {
    log_info "Testing driver login..."
    
    local request='{
        "email": "test.driver@example.com",
        "password": "password123"
    }'
    
    response=$(curl -s -w "\n%{http_code}" -X POST "$DRIVER_SERVICE_URL/drivers/login" \
        -H "Content-Type: application/json" \
        -d "$request")
    
    http_code=$(echo "$response" | tail -n1)
    body=$(echo "$response" | head -n-1)
    
    if [ "$http_code" = "200" ]; then
        token=$(echo "$body" | grep -o '"token":"[^"]*"' | cut -d'"' -f4)
        driver_id=$(echo "$body" | grep -o '"driver_id":"[^"]*"' | cut -d'"' -f4)
        
        if [ -n "$token" ] && [ -n "$driver_id" ]; then
            echo "$token" > "$TEMP_DIR/driver_token"
            echo "$driver_id" > "$TEMP_DIR/driver_id"
            log_success "Driver login successful"
        else
            log_error "Driver login returned 200 but missing token or driver_id"
        fi
    else
        log_error "Driver login failed (HTTP $http_code): $body"
    fi
}

# Test driver verification
test_driver_verification() {
    log_info "Testing driver verification..."
    
    if [ ! -f "$TEMP_DIR/driver_id" ]; then
        log_warning "Skipping driver verification - no driver_id available"
        return
    fi
    
    driver_id=$(cat "$TEMP_DIR/driver_id")
    
    response=$(curl -s -w "\n%{http_code}" -X POST "$ADMIN_SERVICE_URL/admin/drivers/$driver_id/verify")
    
    http_code=$(echo "$response" | tail -n1)
    body=$(echo "$response" | head -n-1)
    
    if [ "$http_code" = "200" ]; then
        log_success "Driver verification successful"
    else
        log_error "Driver verification failed (HTTP $http_code): $body"
    fi
}

# Test driver going online
test_driver_go_online() {
    log_info "Testing driver going online..."
    
    if [ ! -f "$TEMP_DIR/driver_id" ] || [ ! -f "$TEMP_DIR/driver_token" ]; then
        log_warning "Skipping driver online - no credentials available"
        return
    fi
    
    driver_id=$(cat "$TEMP_DIR/driver_id")
    token=$(cat "$TEMP_DIR/driver_token")
    
    response=$(curl -s -w "\n%{http_code}" -X POST "$DRIVER_SERVICE_URL/drivers/$driver_id/online" \
        -H "Content-Type: application/json" \
        -H "Authorization: Bearer $token")
    
    http_code=$(echo "$response" | tail -n1)
    body=$(echo "$response" | head -n-1)
    
    if [ "$http_code" = "200" ]; then
        session_id=$(echo "$body" | grep -o '"session_id":"[^"]*"' | cut -d'"' -f4)
        if [ -n "$session_id" ]; then
            echo "$session_id" > "$TEMP_DIR/session_id"
            log_success "Driver went online (Session: $session_id)"
        else
            log_error "Driver online returned 200 but no session_id"
        fi
    else
        log_error "Driver go online failed (HTTP $http_code): $body"
    fi
}

# Test driver location update
test_driver_location_update() {
    log_info "Testing driver location update..."
    
    if [ ! -f "$TEMP_DIR/driver_id" ] || [ ! -f "$TEMP_DIR/driver_token" ]; then
        log_warning "Skipping location update - no credentials available"
        return
    fi
    
    driver_id=$(cat "$TEMP_DIR/driver_id")
    token=$(cat "$TEMP_DIR/driver_token")
    
    local request='{
        "latitude": 43.238949,
        "longitude": 76.889709,
        "accuracy": 5.0
    }'
    
    response=$(curl -s -w "\n%{http_code}" -X POST "$DRIVER_SERVICE_URL/drivers/$driver_id/location" \
        -H "Content-Type: application/json" \
        -H "Authorization: Bearer $token" \
        -d "$request")
    
    http_code=$(echo "$response" | tail -n1)
    body=$(echo "$response" | head -n-1)
    
    if [ "$http_code" = "200" ]; then
        log_success "Driver location updated successfully"
    else
        log_error "Driver location update failed (HTTP $http_code): $body"
    fi
}

# Test passenger registration
test_passenger_registration() {
    log_info "Testing passenger registration..."
    
    local request='{
        "email": "test.passenger@example.com",
        "password": "password123",
        "first_name": "Test",
        "last_name": "Passenger",
        "phone": "+77001234567"
    }'
    
    response=$(curl -s -w "\n%{http_code}" -X POST "$RIDE_SERVICE_URL/passengers/register" \
        -H "Content-Type: application/json" \
        -d "$request")
    
    http_code=$(echo "$response" | tail -n1)
    body=$(echo "$response" | head -n-1)
    
    if [ "$http_code" = "201" ]; then
        passenger_id=$(echo "$body" | grep -o '"passenger_id":"[^"]*"' | cut -d'"' -f4)
        if [ -n "$passenger_id" ]; then
            echo "$passenger_id" > "$TEMP_DIR/passenger_id"
            log_success "Passenger registration successful (ID: $passenger_id)"
        else
            log_error "Passenger registration returned 201 but no passenger_id"
        fi
    else
        log_error "Passenger registration failed (HTTP $http_code): $body"
    fi
}

# Test ride creation
test_ride_creation() {
    log_info "Testing ride creation..."
    
    if [ ! -f "$TEMP_DIR/passenger_id" ]; then
        log_warning "Skipping ride creation - no passenger_id available"
        return
    fi
    
    passenger_id=$(cat "$TEMP_DIR/passenger_id")
    
    local request="{
        \"passenger_id\": \"$passenger_id\",
        \"pickup_latitude\": 43.238949,
        \"pickup_longitude\": 76.889709,
        \"pickup_address\": \"Almaty Central Park\",
        \"destination_latitude\": 43.222015,
        \"destination_longitude\": 76.851511,
        \"destination_address\": \"Kok-Tobe Hill\",
        \"ride_type\": \"ECONOMY\"
    }"
    
    response=$(curl -s -w "\n%{http_code}" -X POST "$RIDE_SERVICE_URL/rides" \
        -H "Content-Type: application/json" \
        -d "$request")
    
    http_code=$(echo "$response" | tail -n1)
    body=$(echo "$response" | head -n-1)
    
    if [ "$http_code" = "201" ]; then
        ride_id=$(echo "$body" | grep -o '"ride_id":"[^"]*"' | cut -d'"' -f4)
        if [ -n "$ride_id" ]; then
            echo "$ride_id" > "$TEMP_DIR/ride_id"
            log_success "Ride created successfully (ID: $ride_id)"
            echo "$body" | python3 -m json.tool 2>/dev/null || echo "$body"
        else
            log_error "Ride creation returned 201 but no ride_id"
        fi
    else
        log_error "Ride creation failed (HTTP $http_code): $body"
    fi
}

# Test ride status
test_ride_status() {
    log_info "Testing ride status retrieval..."
    
    if [ ! -f "$TEMP_DIR/ride_id" ]; then
        log_warning "Skipping ride status - no ride_id available"
        return
    fi
    
    ride_id=$(cat "$TEMP_DIR/ride_id")
    
    response=$(curl -s -w "\n%{http_code}" "$RIDE_SERVICE_URL/rides/$ride_id")
    
    http_code=$(echo "$response" | tail -n1)
    body=$(echo "$response" | head -n-1)
    
    if [ "$http_code" = "200" ]; then
        status=$(echo "$body" | grep -o '"status":"[^"]*"' | cut -d'"' -f4)
        if [ -n "$status" ]; then
            log_success "Ride status retrieved: $status"
        else
            log_error "Ride status returned 200 but no status field"
        fi
    else
        log_error "Ride status retrieval failed (HTTP $http_code): $body"
    fi
}

# Test admin overview
test_admin_overview() {
    log_info "Testing admin overview..."
    
    response=$(curl -s -w "\n%{http_code}" "$ADMIN_SERVICE_URL/admin/overview")
    
    http_code=$(echo "$response" | tail -n1)
    body=$(echo "$response" | head -n-1)
    
    if [ "$http_code" = "200" ]; then
        if echo "$body" | grep -q "metrics"; then
            log_success "Admin overview retrieved successfully"
            # Pretty print if python3 is available
            echo "$body" | python3 -m json.tool 2>/dev/null || echo "$body"
        else
            log_error "Admin overview returned 200 but invalid format"
        fi
    else
        log_error "Admin overview failed (HTTP $http_code): $body"
    fi
}

# Test admin active rides
test_admin_active_rides() {
    log_info "Testing admin active rides..."
    
    response=$(curl -s -w "\n%{http_code}" "$ADMIN_SERVICE_URL/admin/rides/active?limit=10")
    
    http_code=$(echo "$response" | tail -n1)
    body=$(echo "$response" | head -n-1)
    
    if [ "$http_code" = "200" ]; then
        if echo "$body" | grep -q "rides"; then
            log_success "Admin active rides retrieved successfully"
        else
            log_error "Admin active rides returned 200 but invalid format"
        fi
    else
        log_error "Admin active rides failed (HTTP $http_code): $body"
    fi
}

# Test driver status update
test_driver_status_update() {
    log_info "Testing driver status update..."
    
    if [ ! -f "$TEMP_DIR/driver_id" ] || [ ! -f "$TEMP_DIR/driver_token" ]; then
        log_warning "Skipping status update - no credentials available"
        return
    fi
    
    driver_id=$(cat "$TEMP_DIR/driver_id")
    token=$(cat "$TEMP_DIR/driver_token")
    
    local request='{
        "status": "AVAILABLE"
    }'
    
    response=$(curl -s -w "\n%{http_code}" -X POST "$DRIVER_SERVICE_URL/drivers/$driver_id/status" \
        -H "Content-Type: application/json" \
        -H "Authorization: Bearer $token" \
        -d "$request")
    
    http_code=$(echo "$response" | tail -n1)
    body=$(echo "$response" | head -n-1)
    
    if [ "$http_code" = "200" ]; then
        log_success "Driver status updated successfully"
    else
        log_error "Driver status update failed (HTTP $http_code): $body"
    fi
}

# Test validation - invalid coordinates
test_invalid_coordinates() {
    log_info "Testing validation with invalid coordinates..."
    
    if [ ! -f "$TEMP_DIR/passenger_id" ]; then
        log_warning "Skipping validation test - no passenger_id available"
        return
    fi
    
    passenger_id=$(cat "$TEMP_DIR/passenger_id")
    
    local request="{
        \"passenger_id\": \"$passenger_id\",
        \"pickup_latitude\": 999.0,
        \"pickup_longitude\": 999.0,
        \"pickup_address\": \"Invalid Location\",
        \"destination_latitude\": 43.222015,
        \"destination_longitude\": 76.851511,
        \"destination_address\": \"Kok-Tobe Hill\",
        \"ride_type\": \"ECONOMY\"
    }"
    
    response=$(curl -s -w "\n%{http_code}" -X POST "$RIDE_SERVICE_URL/rides" \
        -H "Content-Type: application/json" \
        -d "$request")
    
    http_code=$(echo "$response" | tail -n1)
    
    if [ "$http_code" = "400" ]; then
        log_success "Invalid coordinates properly rejected"
    else
        log_error "Invalid coordinates not rejected (HTTP $http_code)"
    fi
}

# Test rate limiting on location updates
test_rate_limiting() {
    log_info "Testing rate limiting on location updates..."
    
    if [ ! -f "$TEMP_DIR/driver_id" ] || [ ! -f "$TEMP_DIR/driver_token" ]; then
        log_warning "Skipping rate limit test - no credentials available"
        return
    fi
    
    driver_id=$(cat "$TEMP_DIR/driver_id")
    token=$(cat "$TEMP_DIR/driver_token")
    
    local request='{
        "latitude": 43.238949,
        "longitude": 76.889709,
        "accuracy": 5.0
    }'
    
    # Send 5 rapid location updates
    local rate_limited=false
    for i in {1..5}; do
        response=$(curl -s -w "\n%{http_code}" -X POST "$DRIVER_SERVICE_URL/drivers/$driver_id/location" \
            -H "Content-Type: application/json" \
            -H "Authorization: Bearer $token" \
            -d "$request")
        
        http_code=$(echo "$response" | tail -n1)
        
        if [ "$http_code" = "429" ]; then
            rate_limited=true
            break
        fi
    done
    
    if [ "$rate_limited" = true ]; then
        log_success "Rate limiting working correctly (429 received)"
    else
        log_warning "Rate limiting might not be working (no 429 received)"
    fi
}

# Cleanup test
test_driver_go_offline() {
    log_info "Testing driver going offline..."
    
    if [ ! -f "$TEMP_DIR/driver_id" ] || [ ! -f "$TEMP_DIR/driver_token" ] || [ ! -f "$TEMP_DIR/session_id" ]; then
        log_warning "Skipping driver offline - no session available"
        return
    fi
    
    driver_id=$(cat "$TEMP_DIR/driver_id")
    token=$(cat "$TEMP_DIR/driver_token")
    session_id=$(cat "$TEMP_DIR/session_id")
    
    response=$(curl -s -w "\n%{http_code}" -X POST "$DRIVER_SERVICE_URL/drivers/$driver_id/offline?session_id=$session_id" \
        -H "Content-Type: application/json" \
        -H "Authorization: Bearer $token")
    
    http_code=$(echo "$response" | tail -n1)
    body=$(echo "$response" | head -n-1)
    
    if [ "$http_code" = "200" ]; then
        log_success "Driver went offline successfully"
    else
        log_error "Driver go offline failed (HTTP $http_code): $body"
    fi
}

# Main test execution
main() {
    echo "=========================================="
    echo "  Ride-Hail System Auto-Test Suite"
    echo "=========================================="
    echo ""
    
    # Wait for all services
    wait_for_service "$RIDE_SERVICE_URL" "Ride Service" || exit 1
    wait_for_service "$DRIVER_SERVICE_URL" "Driver Service" || exit 1
    wait_for_service "$ADMIN_SERVICE_URL" "Admin Service" || exit 1
    
    echo ""
    log_info "Starting test suite..."
    echo ""
    
    # Run all tests
    test_health_endpoints
    echo ""
    
    test_driver_registration
    test_driver_login
    test_driver_verification
    echo ""
    
    test_driver_go_online
    test_driver_location_update
    test_driver_status_update
    echo ""
    
    test_passenger_registration
    test_ride_creation
    test_ride_status
    echo ""
    
    test_admin_overview
    test_admin_active_rides
    echo ""
    
    test_invalid_coordinates
    test_rate_limiting
    echo ""
    
    test_driver_go_offline
    
    # Summary
    echo ""
    echo "=========================================="
    echo "  Test Results Summary"
    echo "=========================================="
    echo -e "Total Tests:  ${BLUE}$TESTS_TOTAL${NC}"
    echo -e "Passed:       ${GREEN}$TESTS_PASSED${NC}"
    echo -e "Failed:       ${RED}$TESTS_FAILED${NC}"
    echo "=========================================="
    
    if [ $TESTS_FAILED -eq 0 ]; then
        echo -e "${GREEN}All tests passed!${NC}"
        exit 0
    else
        echo -e "${RED}Some tests failed!${NC}"
        exit 1
    fi
}

# Run main
main "$@"
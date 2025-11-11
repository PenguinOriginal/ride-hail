# RideHail Full Project Testing Script for Windows PowerShell
# This script tests all services, APIs, and edge cases

param(
    [switch]$Verbose = $false
)

# Configuration
$ADMIN_URL = "http://localhost:3004"
$DRIVER_URL = "http://localhost:3001"
$RIDE_URL = "http://localhost:3000"

# Global variables
$DRIVER_ID = ""
$DRIVER_TOKEN = ""
$PASSENGER_ID = ""
$PASSENGER_TOKEN = ""
$RIDE_ID = ""
$SESSION_ID = ""

# Test counters
$TOTAL_TESTS = 0
$PASSED_TESTS = 0
$FAILED_TESTS = 0

# Logging functions
function Write-Log {
    param([string]$Message)
    $timestamp = Get-Date -Format "yyyy-MM-dd HH:mm:ss"
    Write-Host "[$timestamp] $Message" -ForegroundColor Blue
}

function Write-Success {
    param([string]$Message)
    Write-Host "✅ SUCCESS: $Message" -ForegroundColor Green
}

function Write-Error-Custom {
    param([string]$Message)
    Write-Host "❌ ERROR: $Message" -ForegroundColor Red
}

function Write-Warning-Custom {
    param([string]$Message)
    Write-Host "⚠️  WARNING: $Message" -ForegroundColor Yellow
}

# Function to make HTTP requests with error handling
function Invoke-TestRequest {
    param(
        [string]$Method,
        [string]$Url,
        [object]$Data,
        [int]$ExpectedStatus,
        [string]$Description,
        [hashtable]$Headers = @{}
    )
    
    Write-Log "Testing: $Description"
    $script:TOTAL_TESTS++
    
    try {
        $requestParams = @{
            Uri = $Url
            Method = $Method
            Headers = $Headers
            ContentType = "application/json"
            ErrorAction = "Stop"
        }
        
        if ($Data) {
            if ($Data -is [string]) {
                $requestParams.Body = $Data
            } else {
                $requestParams.Body = $Data | ConvertTo-Json -Depth 10
            }
        }
        
        $response = Invoke-RestMethod @requestParams
        $actualStatus = 200 # RestMethod succeeded, so assume 200
        
        if ($actualStatus -eq $ExpectedStatus) {
            Write-Success "$Description (Status: $actualStatus)"
            $script:PASSED_TESTS++
            if ($Verbose -and $response) {
                Write-Host "Response:" -ForegroundColor Gray
                $response | ConvertTo-Json -Depth 5 | Write-Host
            }
            return $response
        } else {
            Write-Error-Custom "$Description failed. Expected: $ExpectedStatus, Got: $actualStatus"
            $script:FAILED_TESTS++
            return $null
        }
    }
    catch {
        $statusCode = $_.Exception.Response.StatusCode.Value__
        if ($statusCode -eq $ExpectedStatus) {
            Write-Success "$Description (Status: $statusCode - Expected)"
            $script:PASSED_TESTS++
            return "Expected error"
        } else {
            Write-Error-Custom "$Description failed. Expected: $ExpectedStatus, Got: $statusCode"
            Write-Host "Error: $($_.Exception.Message)" -ForegroundColor Gray
            $script:FAILED_TESTS++
            return $null
        }
    }
}

# Check if services are running
function Test-Services {
    Write-Log "Checking if all services are running..."
    
    # Check Docker containers
    try {
        $containers = docker ps --format "table {{.Names}}" 2>$null
        if (-not ($containers -match "ridehail")) {
            Write-Error-Custom "RideHail containers are not running. Please start with: docker-compose up -d"
            return $false
        }
    }
    catch {
        Write-Warning-Custom "Could not check Docker containers. Continuing with health checks..."
    }
    
    # Check individual services
    $services = @(
        @{Url = "$ADMIN_URL/health"; Name = "Admin service"},
        @{Url = "$DRIVER_URL/health"; Name = "Driver service"},
        @{Url = "$RIDE_URL/health"; Name = "Ride service"}
    )
    
    foreach ($service in $services) {
        try {
            Invoke-RestMethod -Uri $service.Url -Method Get -TimeoutSec 5 | Out-Null
        }
        catch {
            Write-Error-Custom "$($service.Name) is not responding"
            return $false
        }
    }
    
    Write-Success "All services are running"
    return $true
}

# Phase 1: Health Checks
function Test-HealthChecks {
    Write-Host "`n=== PHASE 1: HEALTH CHECKS ===" -ForegroundColor Yellow
    
    Invoke-TestRequest "GET" "$ADMIN_URL/health" $null 200 "Admin Service Health"
    Invoke-TestRequest "GET" "$DRIVER_URL/health" $null 200 "Driver Service Health"
    Invoke-TestRequest "GET" "$RIDE_URL/health" $null 200 "Ride Service Health"
}

# Phase 2: Passenger Registration and Login
function Test-PassengerFlow {
    Write-Host "`n=== PHASE 2: PASSENGER FLOW ===" -ForegroundColor Yellow
    
    # Register passenger
    $passengerData = @{
        email = "testpassenger@example.com"
        password = "password123"
        first_name = "Test"
        last_name = "Passenger"
        phone = "+7700123456"
    }
    
    $response = Invoke-TestRequest "POST" "$RIDE_URL/passengers/register" $passengerData 201 "Passenger Registration"
    if ($response) {
        $script:PASSENGER_ID = $response.passenger_id
        Write-Log "Passenger ID extracted: $PASSENGER_ID"
    } else {
        Write-Warning-Custom "Passenger registration failed, using fallback ID"
        $script:PASSENGER_ID = "passenger-test-$(Get-Date -Format 'yyyyMMddHHmmss')"
    }
    
    # Login passenger
    $loginData = @{
        email = "testpassenger@example.com"
        password = "password123"
    }
    
    $response = Invoke-TestRequest "POST" "$RIDE_URL/passengers/login" $loginData 200 "Passenger Login"
    if ($response) {
        $script:PASSENGER_TOKEN = $response.token
        $tokenPreview = $PASSENGER_TOKEN.Substring(0, [Math]::Min(20, $PASSENGER_TOKEN.Length))
        Write-Log "Passenger token extracted: $tokenPreview..."
    } else {
        Write-Warning-Custom "Passenger login failed, using fallback token"
        $script:PASSENGER_TOKEN = "passenger-token-test-$(Get-Date -Format 'yyyyMMddHHmmss')"
    }
}

# Phase 3: Driver Registration and Login
function Test-DriverFlow {
    Write-Host "`n=== PHASE 3: DRIVER FLOW ===" -ForegroundColor Yellow
    
    # Register driver through admin
    $driverData = @{
        email = "testdriver@example.com"
        password = "password123"
        license_number = "KZ123ABC456"
        vehicle_type = "ECONOMY"
        vehicle_attrs = @{
            vehicle_make = "Toyota"
            vehicle_model = "Corolla"
            vehicle_color = "White"
            vehicle_plate = "KZ 001 ABC"
            vehicle_year = 2020
        }
    }
    
    $response = Invoke-TestRequest "POST" "$ADMIN_URL/admin/drivers/register" $driverData 201 "Driver Registration"
    if ($response) {
        $script:DRIVER_ID = $response.driver_id
        Write-Log "Driver ID extracted: $DRIVER_ID"
    } else {
        Write-Warning-Custom "Driver registration failed, using fallback ID"
        $script:DRIVER_ID = "driver-test-$(Get-Date -Format 'yyyyMMddHHmmss')"
        return
    }
    
    # Verify driver
    $verifyResult = Invoke-TestRequest "POST" "$ADMIN_URL/admin/drivers/$DRIVER_ID/verify" $null 200 "Driver Verification"
    if (-not $verifyResult) {
        Write-Warning-Custom "Driver verification failed, continuing anyway"
    }
    
    # Login driver
    $loginData = @{
        email = "testdriver@example.com"
        password = "password123"
    }
    
    $response = Invoke-TestRequest "POST" "$DRIVER_URL/drivers/login" $loginData 200 "Driver Login"
    if ($response) {
        $script:DRIVER_TOKEN = $response.token
        $tokenPreview = $DRIVER_TOKEN.Substring(0, [Math]::Min(20, $DRIVER_TOKEN.Length))
        Write-Log "Driver token extracted: $tokenPreview..."
    } else {
        Write-Warning-Custom "Driver login failed, using fallback token"
        $script:DRIVER_TOKEN = "driver-token-test-$(Get-Date -Format 'yyyyMMddHHmmss')"
        return
    }
    
    # Driver goes online
    $onlineData = @{
        latitude = 43.238949
        longitude = 76.889709
    }
    
    $headers = @{ "Authorization" = "Bearer $DRIVER_TOKEN" }
    $response = Invoke-TestRequest "POST" "$DRIVER_URL/drivers/$DRIVER_ID/online" $onlineData 200 "Driver Go Online" $headers
    if ($response) {
        $script:SESSION_ID = $response.session_id
        Write-Log "Session ID extracted: $SESSION_ID"
    } else {
        Write-Warning-Custom "Driver online failed, using fallback session ID"
        $script:SESSION_ID = "session-test-$(Get-Date -Format 'yyyyMMddHHmmss')"
    }
}

# Phase 4: Ride Creation and Management
function Test-RideFlow {
    Write-Host "`n=== PHASE 4: RIDE FLOW ===" -ForegroundColor Yellow
    
    # Skip if passenger ID is not set
    if ([string]::IsNullOrEmpty($PASSENGER_ID) -or $PASSENGER_ID -eq "passenger-test") {
        Write-Warning-Custom "Skipping ride creation - passenger registration failed"
        return
    }
    
    # Create ride
    $rideData = @{
        passenger_id = $PASSENGER_ID
        pickup_location = @{
            latitude = 43.238949
            longitude = 76.889709
            address = "Almaty Central Park"
        }
        destination = @{
            latitude = 43.222015
            longitude = 76.851511
            address = "Kok-Tobe Hill"
        }
        vehicle_type = "ECONOMY"
        payment_method = "CARD"
    }
    
    $response = Invoke-TestRequest "POST" "$RIDE_URL/rides" $rideData 201 "Create Ride"
    if ($response) {
        $script:RIDE_ID = $response.ride_id
        Write-Log "Ride ID extracted: $RIDE_ID"
        
        # Get ride status
        Invoke-TestRequest "GET" "$RIDE_URL/rides/$RIDE_ID" $null 200 "Get Ride Status" | Out-Null
    } else {
        Write-Warning-Custom "Ride creation failed, using fallback ID"
        $script:RIDE_ID = "ride-test-$(Get-Date -Format 'yyyyMMddHHmmss')"
    }
}

# Phase 5: Driver Ride Acceptance (will fail if ride/driver APIs not implemented)
function Test-DriverRideAcceptance {
    Write-Host "`n=== PHASE 5: DRIVER RIDE ACCEPTANCE ===" -ForegroundColor Yellow
    
    if ([string]::IsNullOrEmpty($DRIVER_TOKEN) -or [string]::IsNullOrEmpty($RIDE_ID)) {
        Write-Warning-Custom "Skipping ride acceptance - driver or ride setup failed"
        return
    }
    
    $headers = @{ "Authorization" = "Bearer $DRIVER_TOKEN" }
    
    # Accept ride
    $acceptData = @{
        ride_id = $RIDE_ID
        estimated_arrival_minutes = 5
        current_latitude = 43.240000
        current_longitude = 76.890000
    }
    
    Invoke-TestRequest "POST" "$DRIVER_URL/drivers/$DRIVER_ID/accept" $acceptData 200 "Accept Ride" $headers | Out-Null
    
    # Update location
    $locationData = @{
        latitude = 43.240000
        longitude = 76.890000
        accuracy = 10.5
    }
    
    Invoke-TestRequest "POST" "$DRIVER_URL/drivers/$DRIVER_ID/location" $locationData 200 "Update Driver Location" $headers | Out-Null
    
    # Start ride
    $startData = @{
        ride_id = $RIDE_ID
    }
    
    Invoke-TestRequest "POST" "$DRIVER_URL/drivers/$DRIVER_ID/start" $startData 200 "Start Ride" $headers | Out-Null
    
    # Complete ride
    $completeData = @{
        ride_id = $RIDE_ID
        final_fare = 1500.0
    }
    
    Invoke-TestRequest "POST" "$DRIVER_URL/drivers/$DRIVER_ID/complete" $completeData 200 "Complete Ride" $headers | Out-Null
}

# Phase 6: Admin Dashboard Tests
function Test-AdminDashboard {
    Write-Host "`n=== PHASE 6: ADMIN DASHBOARD ===" -ForegroundColor Yellow
    
    Invoke-TestRequest "GET" "$ADMIN_URL/admin/drivers" $null 200 "Get All Drivers" | Out-Null
    
    if (-not [string]::IsNullOrEmpty($DRIVER_ID)) {
        Invoke-TestRequest "GET" "$ADMIN_URL/admin/drivers/$DRIVER_ID" $null 200 "Get Driver by ID" | Out-Null
    }
    
    Invoke-TestRequest "GET" "$ADMIN_URL/admin/overview" $null 200 "System Overview" | Out-Null
    Invoke-TestRequest "GET" "$ADMIN_URL/admin/rides/active" $null 200 "Active Rides" | Out-Null
}

# Phase 7: Basic Error Testing
function Test-EdgeCases {
    Write-Host "`n=== PHASE 7: EDGE CASES & ERROR TESTING ===" -ForegroundColor Yellow
    
    Write-Warning-Custom "Testing error cases (these should fail with specific error codes):"
    
    # Invalid JSON
    Invoke-TestRequest "POST" "$RIDE_URL/passengers/register" "invalid json" 400 "Invalid JSON Test" | Out-Null
    
    # Missing fields
    $incompleteData = @{ email = "test@example.com" }
    Invoke-TestRequest "POST" "$RIDE_URL/passengers/register" $incompleteData 400 "Missing Required Fields" | Out-Null
    
    # Unauthorized access
    Invoke-TestRequest "POST" "$DRIVER_URL/drivers/nonexistent/online" $null 401 "Unauthorized Driver Access" | Out-Null
    
    # Invalid token
    $headers = @{ "Authorization" = "Bearer invalid_token" }
    $locationData = @{ latitude = 43.22; longitude = 76.85 }
    Invoke-TestRequest "POST" "$DRIVER_URL/drivers/test/location" $locationData 401 "Invalid Token Test" $headers | Out-Null
}

# Cleanup
function Invoke-Cleanup {
    Write-Host "`n=== CLEANUP ===" -ForegroundColor Yellow
    
    if (-not [string]::IsNullOrEmpty($DRIVER_TOKEN) -and -not [string]::IsNullOrEmpty($SESSION_ID)) {
        $headers = @{ "Authorization" = "Bearer $DRIVER_TOKEN" }
        Invoke-TestRequest "POST" "$DRIVER_URL/drivers/$DRIVER_ID/offline?session_id=$SESSION_ID" $null 200 "Driver Go Offline" $headers | Out-Null
    }
    
    if (-not [string]::IsNullOrEmpty($RIDE_ID)) {
        $cancelData = @{ reason = "Test cleanup" }
        Invoke-TestRequest "POST" "$RIDE_URL/rides/$RIDE_ID/cancel" $cancelData 200 "Cancel Test Ride" | Out-Null
    }
}

# Main execution
function Main {
    Write-Host "======================================" -ForegroundColor Blue
    Write-Host "    RideHail Full Project Test Suite  " -ForegroundColor Blue
    Write-Host "======================================" -ForegroundColor Blue
    
    # Check if services are running
    if (-not (Test-Services)) {
        Write-Error-Custom "Cannot proceed - services are not running"
        return
    }
    
    # Run test phases
    Test-HealthChecks
    Test-PassengerFlow
    Test-DriverFlow
    Test-RideFlow
    Test-DriverRideAcceptance
    Test-AdminDashboard
    Test-EdgeCases
    Invoke-Cleanup
    
    # Final statistics
    Write-Host "`n======================================" -ForegroundColor Green
    Write-Host "    All Tests Completed! " -ForegroundColor Green
    Write-Host "======================================" -ForegroundColor Green
    
    Write-Host "`nTEST STATISTICS:" -ForegroundColor Blue
    Write-Host "Total Tests: $TOTAL_TESTS"
    Write-Host "Passed: " -NoNewline; Write-Host $PASSED_TESTS -ForegroundColor Green
    Write-Host "Failed: " -NoNewline; Write-Host $FAILED_TESTS -ForegroundColor Red
    
    if ($TOTAL_TESTS -gt 0) {
        $passRate = [math]::Round(($PASSED_TESTS * 100 / $TOTAL_TESTS), 1)
        Write-Host "Pass Rate: " -NoNewline; Write-Host "$passRate%" -ForegroundColor Blue
    }
    
    Write-Log "Test Summary:"
    Write-Log "- Passenger ID: $PASSENGER_ID"
    Write-Log "- Driver ID: $DRIVER_ID" 
    Write-Log "- Ride ID: $RIDE_ID"
    
    if ($FAILED_TESTS -eq 0) {
        Write-Host "`n🎉 All tests passed! System is working correctly." -ForegroundColor Green
    } else {
        Write-Host "`n⚠️  Some tests failed. Check the logs above for details." -ForegroundColor Yellow
        Write-Host "This is normal during development - not all features may be implemented yet." -ForegroundColor Yellow
    }
}

# Run main function
Main

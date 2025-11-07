# WebSocket Authentication API

## Connection Flow

### 1. Client connects to WebSocket endpoint
```
GET ws://localhost:3001/ws/drivers
```

### 2. Server responds with connection message
```json
{
  "type": "connected",
  "data": {
    "message": "WebSocket connection established. Please authenticate within 5 seconds."
  },
  "timestamp": "2025-11-07T10:30:00Z"
}
```

### 3. Client sends authentication message within 5 seconds
```json
{
  "type": "auth",
  "data": {
    "token": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9..."
  },
  "timestamp": "2025-11-07T10:30:01Z"
}
```

### 4. Server validates token and responds

#### Success Response:
```json
{
  "type": "auth_success",
  "data": {
    "success": true,
    "message": "Authentication successful",
    "driver_id": "ff772669-dbbe-451a-be14-76d552086698",
    "user_id": "12345678-1234-1234-1234-123456789012",
    "expires_at": "2025-11-07T11:30:00Z"
  },
  "timestamp": "2025-11-07T10:30:01Z"
}
```

#### Error Response:
```json
{
  "type": "auth_error",
  "error": "Invalid or expired token",
  "timestamp": "2025-11-07T10:30:01Z"
}
```

### 5. Authentication Timeout (if no auth within 5 seconds)
```json
{
  "type": "auth_error",
  "error": "Authentication timeout - must authenticate within 5 seconds",
  "timestamp": "2025-11-07T10:30:05Z"
}
```

## Message Types After Authentication

### Ping/Pong for Connection Keep-Alive

#### Server Ping:
```json
{
  "type": "ping",
  "timestamp": "2025-11-07T10:30:30Z"
}
```

#### Client Pong Response:
```json
{
  "type": "pong",
  "timestamp": "2025-11-07T10:30:30Z"
}
```

### Location Updates
```json
{
  "type": "location_update",
  "data": {
    "latitude": 51.5074,
    "longitude": -0.1278,
    "accuracy": 5.0
  },
  "timestamp": "2025-11-07T10:30:45Z"
}
```

### Status Updates
```json
{
  "type": "status_update", 
  "data": {
    "status": "AVAILABLE"
  },
  "timestamp": "2025-11-07T10:31:00Z"
}
```

### Ride Offers (Server to Client)
```json
{
  "type": "ride_offer",
  "data": {
    "offer_id": "offer-123",
    "ride_id": "ride-456", 
    "pickup_location": {
      "latitude": 51.5074,
      "longitude": -0.1278,
      "address": "London, UK"
    },
    "destination_location": {
      "latitude": 51.5155,
      "longitude": -0.0922,
      "address": "Tower Bridge, London"
    },
    "estimated_fare": 25.50,
    "driver_earnings": 22.95,
    "distance_to_pickup_km": 2.3,
    "estimated_ride_duration_minutes": 15
  },
  "timestamp": "2025-11-07T10:32:00Z"
}
```

## Error Handling

### Before Authentication
Any message other than `auth` will result in:
```json
{
  "type": "auth_error",
  "error": "Must authenticate first",
  "timestamp": "2025-11-07T10:30:01Z"
}
```

### Invalid Message Format
```json
{
  "type": "error",
  "error": "Invalid message format",
  "timestamp": "2025-11-07T10:30:01Z"
}
```

## Connection Termination

Either party can close the connection:
- Client closes WebSocket connection
- Server can close connection for:
  - Authentication timeout (5 seconds)
  - Invalid authentication
  - Connection inactivity
  - Token expiration

## Testing

Use the provided `websocket_test_client.html` file to test the WebSocket authentication flow:

1. Open the HTML file in a browser
2. Connect to `ws://localhost:3001/ws/drivers`
3. Get a JWT token by calling `POST /drivers/login`
4. Enter the token and authenticate
5. Send test messages

## JWT Token Requirements

The JWT token must:
- Be valid and not expired
- Contain `role: "DRIVER"`
- Contain valid `driver_id` and `user_id`
- Be obtained from `/drivers/login` endpoint

Example login to get token:
```bash
curl -X POST http://localhost:3001/drivers/login \
  -H "Content-Type: application/json" \
  -d '{"email": "driver@example.com", "password": "password123"}'
```

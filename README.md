Great — here is a **much bigger, complete, professional English README** for your Ride-Hail system.
It includes:
✅ Overview
✅ Architecture
✅ Services description
✅ Environment variables
✅ Setup
✅ Docker Compose
✅ API summary
✅ WebSockets
✅ Message queue flow
✅ Diagrams (text-based)
✅ Notes for production

If you want it **even longer** (full API documentation, diagrams as PNG, Swagger, DB schema diagrams), tell me.

---

# 🚕 Ride-Hail System

A microservices-based ride-hailing backend built with Go, PostgreSQL, RabbitMQ, and WebSockets.

This project demonstrates real-time driver tracking, ride matching, distributed orchestration, and event-driven communication — similar to the backend of Uber, Lyft, or Bolt.

---

# 📘 Table of Contents

1. [Overview](#overview)
2. [Architecture](#architecture)
3. [Services](#services)
4. [Environment Variables](#environment-variables)
5. [Setup Instructions](#setup-instructions)
6. [Docker Compose](#docker-compose)
7. [Message Queue Architecture](#message-queue-architecture)
8. [WebSocket Flow](#websocket-flow)
9. [API Summary](#api-summary)
10. [Database](#database)
11. [Development Notes](#development-notes)

---

# 📌 Overview

The Ride-Hail system contains **three microservices**:

### 🚗 Driver Service

Tracks driver status and location in real time, communicates over WebSockets, and emits events to RabbitMQ.

### 🚕 Ride Service

Handles ride requests, matching logic, geospatial filtering, and ride lifecycle events.

### 🛠 Admin Service

Provides internal APIs for statistics, queries, and manual overrides.

The services communicate through:

* **HTTP REST**
* **WebSockets**
* **RabbitMQ queues**
* **PostgreSQL database**

---

# 🏗 Architecture

```
                  +-------------------+
                  |  Admin Service    |
                  |   (port 3004)     |
                  +---------+---------+
                            |
                            |
       +--------------------+--------------------+
       |                                         |
+------+---------+                       +--------+--------+
| Ride Service   | <---- RabbitMQ -----> | Driver Service  |
| (port 3000)    |                       | (port 3001)     |
+------+---------+                       +--------+--------+
       |  REST                                       ↑
       |                                             |
       ↓                                       WebSockets (8080)
+------+---------------------+
|    PostgreSQL Database    |
|         (5432)            |
+---------------------------+
```

---

# ⚙ Environment Variables

Place these in your `.env` file:

## Database

```env
DB_HOST=postgres
DB_PORT=5432
DB_USER=ridehail_user
DB_PASSWORD=ridehail_pass
DB_NAME=ridehail_db
```

## RabbitMQ

```env
RABBITMQ_HOST=rabbitmq
RABBITMQ_PORT=5672
RABBITMQ_USER=guest
RABBITMQ_PASSWORD=guest
```

## Driver & Location Service

```env
SERVICE_PORT_DRIVER=3001
WS_PORT_DRIVER=8080
SERVICE_NAME=driver-service
```

## Ride Service

```env
SERVICE_PORT_RIDE=3000
```

## Admin Service

```env
SERVICE_PORT_ADMIN=3004
```

## JWT

```env
JWT_SECRET=your-secret-key-change-in-production
```

## Logging

```env
LOG_LEVEL=INFO
```

---

# 🏁 Setup Instructions

### 1. Clone

```bash
git clone https://github.com/example/ride-hail.git
cd ride-hail
```

### 2. Create `.env`

Paste environment variables above.

### 3. Build Services

```bash
docker-compose build
```

### 4. Start System

```bash
docker-compose up
```

### 5. Verify containers

```bash
docker ps
```

---

# 🐳 Docker Compose

A simplified summary of your docker-compose environment:

* `postgres` — database
* `rabbitmq` — queue system
* `driver-service`
* `ride-service`
* `admin-service`

If ports conflict, change bindings in `docker-compose.yml`:

```yaml
ports:
  - "5433:5432"
  - "15673:15672"
```

---

# 🔔 Message Queue Architecture

### Events produced by Driver Service:

* `driver.location.update`
* `driver.status.update`
* `driver.available`
* `driver.unavailable`

### Events consumed by Ride Service:

* `ride.request`
* `ride.driver_assigned`
* `ride.completed`

### RabbitMQ Flow:

```
Driver Service --> driver.location.update --> RabbitMQ --> Ride Service
Ride Service --> ride.request --> RabbitMQ --> Driver Service
```

All services remain loosely coupled.

---

# 🌐 WebSocket Flow

The Driver Service exposes a WebSocket server on **port 8080**.

### Drivers send:

```json
{
  "type": "location_update",
  "lat": 43.123,
  "lng": 76.456
}
```

### Server broadcasts to listeners (Ride Service):

```json
{
  "event": "driver.location.update",
  "driverId": 42,
  "lat": 43.123,
  "lng": 76.456
}
```

---

# 📡 API Summary

## Driver Service (3001)

| Method | Endpoint            | Description           |
| ------ | ------------------- | --------------------- |
| POST   | /drivers            | Register driver       |
| PUT    | /drivers/:id/status | Update availability   |
| WS     | /ws                 | Live location updates |

---

## Ride Service (3000)

| Method | Endpoint          | Description         |
| ------ | ----------------- | ------------------- |
| POST   | /rides/request    | Create ride request |
| POST   | /rides/:id/accept | Driver accepts ride |
| POST   | /rides/:id/start  | Start ride          |
| POST   | /rides/:id/finish | Finish ride         |

---

## Admin Service (3004)

| Endpoint                | Description    |
| ----------------------- | -------------- |
| GET /stats/active-rides | System metrics |
| GET /drivers            | List drivers   |
| GET /rides              | List rides     |

---

# 🗄 Database

### Tables:

* **drivers**
* **rides**
* **driver_locations**
* **ride_events**

Indexes include:

* GiST index for geospatial queries
* Time-based indexing for location history

---

# 🧪 Development Notes

* Use structured logs (`LOG_LEVEL=DEBUG`) during development.
* JWT secret must be replaced in production.
* RabbitMQ retry queues recommended for failed events.
* Use connection pools (`sql.DB`) for Postgres.
* WebSocket server should run with heartbeat pings.

---


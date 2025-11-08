-- 001_initial_schema.sql
-- ИСПРАВЛЕННАЯ ВЕРСИЯ с поддержкой PostGIS

BEGIN;

-- 1. Активируем расширение PostGIS
CREATE EXTENSION IF NOT EXISTS postgis;

-- Роли пользователей
CREATE TABLE "roles" ("value" TEXT NOT NULL PRIMARY KEY);
INSERT INTO "roles" ("value") VALUES ('PASSENGER'), ('DRIVER'), ('ADMIN');

-- Статус пользователя
CREATE TABLE "user_status" ("value" TEXT NOT NULL PRIMARY KEY);
INSERT INTO "user_status" ("value") VALUES ('ACTIVE'), ('INACTIVE'), ('BANNED');

-- Статус водителя
CREATE TABLE "driver_status" ("value" TEXT NOT NULL PRIMARY KEY);
INSERT INTO "driver_status" ("value") VALUES ('OFFLINE'), ('AVAILABLE'), ('BUSY'), ('EN_ROUTE');

-- Типы транспортных средств
CREATE TABLE "vehicle_type" ("value" TEXT NOT NULL PRIMARY KEY);
INSERT INTO "vehicle_type" ("value") VALUES ('ECONOMY'), ('PREMIUM'), ('XL');

-- Статус поездки
CREATE TABLE "ride_status" ("value" TEXT NOT NULL PRIMARY KEY);
INSERT INTO "ride_status" ("value") VALUES ('REQUESTED'), ('MATCHED'), ('EN_ROUTE'), ('ARRIVED'), ('IN_PROGRESS'), ('COMPLETED'), ('CANCELLED');

-- Типы событий поездки
CREATE TABLE "ride_event_type" ("value" TEXT NOT NULL PRIMARY KEY);
INSERT INTO "ride_event_type" ("value") VALUES ('RIDE_REQUESTED'), ('DRIVER_MATCHED'), ('DRIVER_ARRIVED'), ('RIDE_STARTED'), ('RIDE_COMPLETED'), ('RIDE_CANCELLED'), ('STATUS_CHANGED'), ('LOCATION_UPDATED'), ('FARE_ADJUSTED');

--------------------------------------------------------------------------------
-- 2. CORE TABLES (USERS, COORDINATES, DRIVERS)
--------------------------------------------------------------------------------

-- 2.1. Основная таблица пользователей
CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    email VARCHAR(100) UNIQUE NOT NULL,
    role TEXT REFERENCES "roles" (value) NOT NULL,
    status TEXT REFERENCES "user_status" (value) NOT NULL DEFAULT 'ACTIVE',
    password_hash TEXT NOT NULL,
    attrs JSONB DEFAULT '{}'::JSONB
);

-- 2.2. Функция для автоматического создания геометрии (Geospatial)
CREATE OR REPLACE FUNCTION update_coordinates_geom()
RETURNS TRIGGER AS $$
BEGIN
    NEW.geom := ST_SetSRID(ST_MakePoint(NEW.longitude, NEW.latitude), 4326);
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

-- 2.3. Таблица координат (ИСПРАВЛЕНО: добавлено поле geom)
CREATE TABLE coordinates (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    entity_id UUID NOT NULL,
    entity_type VARCHAR(50) NOT NULL CHECK (entity_type IN ('driver', 'passenger')),
    address TEXT NOT NULL DEFAULT 'Unknown',
    latitude DECIMAL(10, 8) NOT NULL CHECK (latitude BETWEEN -90 AND 90),
    longitude DECIMAL(11, 8) NOT NULL CHECK (longitude BETWEEN -180 AND 180),
    fare_amount DECIMAL(10, 2) CHECK (fare_amount >= 0),
    distance_km DECIMAL(8, 2) CHECK (distance_km >= 0),
    duration_minutes INTEGER CHECK (duration_minutes >= 0),
    is_current BOOLEAN DEFAULT TRUE,
    geom GEOMETRY(Point, 4326)
);

-- Триггер для автоматического заполнения поля geom
CREATE TRIGGER trigger_update_coordinates_geom
BEFORE INSERT OR UPDATE OF latitude, longitude ON coordinates
FOR EACH ROW 
EXECUTE FUNCTION update_coordinates_geom(); 

-- Индексы для таблицы координат
-- CREATE INDEX idx_coordinates_entity ON coordinates (entity_id, entity_type);
-- CREATE UNIQUE INDEX idx_coordinates_current ON coordinates (entity_id, entity_type) WHERE is_current = TRUE;
-- CREATE INDEX idx_coordinates_geom ON coordinates USING GIST (geom);

-- 2.4. Основная таблица водителей
CREATE TABLE drivers (
    id UUID PRIMARY KEY REFERENCES users (id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    license_number VARCHAR(50) UNIQUE NOT NULL,
    vehicle_type TEXT REFERENCES "vehicle_type" (value),
    vehicle_attrs JSONB,    
    rating DECIMAL(3, 2) DEFAULT 5.0 CHECK (rating BETWEEN 1.0 AND 5.0),
    total_rides INTEGER DEFAULT 0 CHECK (total_rides >= 0),
    total_earnings DECIMAL(10, 2) DEFAULT 0 CHECK (total_earnings >= 0),
    status TEXT REFERENCES "driver_status" (value),
    is_verified BOOLEAN DEFAULT FALSE
);

CREATE INDEX idx_drivers_status ON drivers (status);
CREATE INDEX idx_drivers_vehicle_type ON drivers (vehicle_type);
CREATE INDEX idx_drivers_status_verified ON drivers (status, is_verified) WHERE is_verified = TRUE;

-- 2.5. Сессии водителей
CREATE TABLE driver_sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    driver_id UUID REFERENCES drivers (id) NOT NULL,
    started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    ended_at TIMESTAMPTZ,
    total_rides INTEGER DEFAULT 0,
    total_earnings DECIMAL(10, 2) DEFAULT 0
);

CREATE INDEX idx_driver_sessions_driver ON driver_sessions (driver_id);
CREATE INDEX idx_driver_sessions_active ON driver_sessions (driver_id) WHERE ended_at IS NULL;

--------------------------------------------------------------------------------
-- 3. RIDE TABLES (зависят от users, drivers, coordinates)
--------------------------------------------------------------------------------

-- 3.1. Основная таблица поездок
CREATE TABLE rides (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    ride_number VARCHAR(50) UNIQUE NOT NULL,
    passenger_id UUID NOT NULL REFERENCES users (id),
    driver_id UUID REFERENCES drivers (id),
    vehicle_type TEXT REFERENCES "vehicle_type" (value),
    status TEXT REFERENCES "ride_status" (value),
    priority INTEGER DEFAULT 1 CHECK (priority BETWEEN 1 AND 10),
    requested_at TIMESTAMPTZ DEFAULT NOW(),
    matched_at TIMESTAMPTZ,
    arrived_at TIMESTAMPTZ,
    started_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    cancelled_at TIMESTAMPTZ,
    cancellation_reason TEXT,
    estimated_fare DECIMAL(10, 2),
    final_fare DECIMAL(10, 2),
    pickup_coordinate_id UUID REFERENCES coordinates (id),
    destination_coordinate_id UUID REFERENCES coordinates (id)
);

CREATE INDEX idx_rides_status ON rides (status);
CREATE INDEX idx_rides_passenger ON rides (passenger_id);
CREATE INDEX idx_rides_driver ON rides (driver_id);

-- 3.2. Журнал событий поездок
CREATE TABLE ride_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    ride_id UUID REFERENCES rides (id) NOT NULL,
    event_type TEXT REFERENCES "ride_event_type" (value),
    event_data JSONB NOT NULL
);

CREATE INDEX idx_ride_events_ride ON ride_events (ride_id);

--------------------------------------------------------------------------------
-- 4. LOCATION HISTORY (зависит от drivers, coordinates, rides)
--------------------------------------------------------------------------------

-- 4.1. История локаций
CREATE TABLE location_history (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    coordinate_id UUID REFERENCES coordinates (id),
    driver_id UUID REFERENCES drivers (id),
    latitude DECIMAL(10, 8) NOT NULL CHECK (latitude BETWEEN -90 AND 90),
    longitude DECIMAL(11, 8) NOT NULL CHECK (longitude BETWEEN -180 AND 180),
    accuracy_meters DECIMAL(6, 2),
    speed_kmh DECIMAL(5, 2),
    heading_degrees DECIMAL(5, 2) CHECK (heading_degrees BETWEEN 0 AND 360),
    recorded_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    ride_id UUID REFERENCES rides (id)
);

CREATE INDEX idx_location_history_driver ON location_history (driver_id, recorded_at);
CREATE INDEX idx_location_history_ride ON location_history (ride_id);

COMMIT;
# Driver Service - План задач для завершения

## Текущее состояние проекта

### ✅ Что уже сделано:
1. **Базовая структура проекта** - папки для всех микросервисов
2. **Конфигурация** - базовый config.go с поддержкой environment variables
3. **База данных** - полная миграция со всеми таблицами (PostgreSQL + PostGIS)
4. **RabbitMQ сервис** - базовое подключение и инфраструктура
5. **Логгер** - структурированное JSON логирование
6. **Модели** - основные структуры данных (User, Driver, Coordinate, etc.)
7. **Driver Service** - частично:
   - main.go с базовой инфраструктурой
   - Repository интерфейс (начат)
   - Graceful shutdown
   - Health check endpoint
   - Database connection pool

### ❌ Что отсутствует/не завершено:

#### Driver Service (ваша часть):
- API endpoints не реализованы (только health check)
- WebSocket сервер для drivers отсутствует
- Бизнес-логика в service слое
- Message consumers/publishers для RabbitMQ
- Алгоритм матчинга водителей

## Пошаговый план для завершения Driver Service

### ФАЗА 1: Завершение Repository слоя (Приоритет: ВЫСОКИЙ)

#### 1.1 Завершить методы в `internal/driver-service/repository/repository.go`
- [x] Базовый интерфейс создан
- [ ] Реализовать метод `FindNearbyDrivers` с PostGIS запросами
- [ ] Добавить метод `GetDriverInfo` для получения информации о водителе
- [ ] Добавить методы для работы с сессиями водителя:
  - `CreateDriverSession`
  - `EndDriverSession`
  - `GetActiveSession`
- [ ] Добавить методы для истории локаций:
  - `GetLocationHistory`
  - `CleanupOldLocations`

#### PostGIS запрос для поиска ближайших водителей:
```sql
SELECT d.id, u.email, d.rating, c.latitude, c.longitude,
       ST_Distance(
         ST_MakePoint(c.longitude, c.latitude)::geography,
         ST_MakePoint($1, $2)::geography
       ) / 1000 as distance_km
FROM drivers d
JOIN users u ON d.id = u.id
JOIN coordinates c ON c.entity_id = d.id
  AND c.entity_type = 'driver'
  AND c.is_current = true
WHERE d.status = 'AVAILABLE'
  AND d.vehicle_type = $3
  AND ST_DWithin(
        ST_MakePoint(c.longitude, c.latitude)::geography,
        ST_MakePoint($1, $2)::geography,
        5000  -- 5km radius
      )
ORDER BY distance_km, d.rating DESC
LIMIT 10;
```

### ФАЗА 2: Service слой (Приоритет: ВЫСОКИЙ)

#### 2.1 Создать `internal/driver-service/service/service.go`
- [ ] Создать интерфейс `DriverServiceInterface`
- [ ] Реализовать структуру `DriverService`
- [ ] Бизнес-логика для смены статуса водителя:
  - `GoOnline(driverID, lat, lng)` - перевод в AVAILABLE
  - `GoOffline(driverID)` - перевод в OFFLINE с завершением сессии
- [ ] Логика обновления локации:
  - `UpdateLocation(driverID, locationData)` - с rate limiting
  - Валидация координат (-90 до 90 lat, -180 до 180 lng)
  - Обновление `is_current=false` для предыдущих координат
- [ ] Логика управления поездками:
  - `StartRide(driverID, rideID)` - статус BUSY
  - `CompleteRide(driverID, rideID, finalData)` - статус AVAILABLE
- [ ] Алгоритм матчинга водителей:
  - Поиск доступных водителей в радиусе 5км
  - Сортировка по расстоянию и рейтингу
  - Обработка timeout'ов (30 секунд на ответ)

### ФАЗА 3: API слой (Приоритет: ВЫСОКИЙ)

#### 3.1 Создать `internal/driver-service/api/handlers.go`
- [ ] Создать HTTP handlers для всех endpoints:

**Обязательные endpoints согласно спецификации:**
- [ ] `POST /drivers/{driver_id}/online` - водитель идет онлайн
- [ ] `POST /drivers/{driver_id}/offline` - водитель идет оффлайн
- [ ] `POST /drivers/{driver_id}/location` - обновление локации
- [ ] `POST /drivers/{driver_id}/start` - начало поездки
- [ ] `POST /drivers/{driver_id}/complete` - завершение поездки

#### 3.2 Добавить middleware
- [ ] JWT аутентификация (проблема: нужен JWT пакет, но он не в списке разрешенных)
- [ ] CORS headers
- [ ] Request logging с correlation ID
- [ ] Rate limiting для location updates
- [ ] Валидация JSON payload

#### 3.3 Интегрировать в main.go
- [ ] Подключить HTTP routes
- [ ] Добавить graceful shutdown для HTTP сервера

### ФАЗА 4: WebSocket сервер (Приоритет: КРИТИЧЕСКИЙ)

#### 4.1 Добавить WebSocket пакет в go.mod
```bash
go get github.com/gorilla/websocket
```

#### 4.2 Создать `internal/websocket/driver_hub.go`
- [ ] Реализовать WebSocket hub для drivers
- [ ] Connection management:
  - `ws://host/ws/drivers/{driver_id}`
  - Аутентификация в течение 5 секунд
  - Keep-alive пинги каждые 30 секунд
- [ ] Message handlers:
  - Входящие: `auth`, `ride_response`, `location_update`
  - Исходящие: `ride_offer`, `ride_details`

#### 4.3 WebSocket events согласно спецификации:

**К водителю (исходящие):**
- [ ] `ride_offer` - предложение поездки с 30-секундным timeout
- [ ] `ride_details` - детали поездки после принятия

**От водителя (входящие):**
- [ ] `auth` - аутентификация JWT токеном
- [ ] `ride_response` - принятие/отклонение поездки
- [ ] `location_update` - обновления GPS координат

### ФАЗА 5: RabbitMQ Integration (Приоритет: КРИТИЧЕСКИЙ)

#### 5.1 Настроить exchanges и queues в `internal/rabbitmq/setup.go`
- [ ] `ride_topic` exchange (topic) для получения `ride.request.*`
- [ ] `driver_topic` exchange (topic) для отправки `driver.response.*`
- [ ] `location_fanout` exchange (fanout) для трансляции локаций
- [ ] Queues:
  - `driver_matching` - привязка к `ride_topic` с `ride.request.*`
  - `driver_responses` - для отправки ответов водителей
  - `location_updates_ride` - для трансляции локаций

#### 5.2 Создать message consumers в `internal/driver-service/messaging/`
- [ ] `ride_request_consumer.go` - обработка `ride.request.*`
- [ ] `ride_status_consumer.go` - обработка `ride.status.*`

#### 5.3 Создать message publishers
- [ ] `driver_response_publisher.go` - отправка `driver.response.{ride_id}`
- [ ] `location_publisher.go` - отправка в `location_fanout`
- [ ] `driver_status_publisher.go` - отправка `driver.status.{driver_id}`

### ФАЗА 6: Message Patterns (Приоритет: ВЫСОКИЙ)

#### 6.1 Incoming Messages (получаемые)
- [ ] **Driver Match Request** из `ride_topic` с routing `ride.request.{ride_type}`:
```json
{
  "ride_id": "550e8400-e29b-41d4-a716-446655440000",
  "pickup_location": {"lat": 43.238949, "lng": 76.889709},
  "destination_location": {"lat": 43.222015, "lng": 76.851511},
  "ride_type": "ECONOMY",
  "estimated_fare": 1450.0,
  "max_distance_km": 5.0,
  "timeout_seconds": 30
}
```

#### 6.2 Outgoing Messages (отправляемые)
- [ ] **Driver Match Response** в `driver_topic` с routing `driver.response.{ride_id}`:
```json
{
  "ride_id": "550e8400-e29b-41d4-a716-446655440000",
  "driver_id": "660e8400-e29b-41d4-a716-446655440001",
  "accepted": true,
  "estimated_arrival_minutes": 3,
  "driver_info": {
    "name": "Aidar Nurlan",
    "rating": 4.8,
    "vehicle": {"make": "Toyota", "model": "Camry"}
  }
}
```

- [ ] **Location Update** в `location_fanout`:
```json
{
  "driver_id": "660e8400-e29b-41d4-a716-446655440001",
  "location": {"lat": 43.236, "lng": 76.886},
  "speed_kmh": 45.0,
  "timestamp": "2024-12-16T10:35:30Z"
}
```

### ФАЗА 7: Интеграция и тестирование (Приоритет: СРЕДНИЙ)

#### 7.1 Обновить main.go
- [ ] Инициализация всех компонентов в правильном порядке
- [ ] Graceful shutdown для всех сервисов
- [ ] Error handling и recovery

#### 7.2 Тестирование компонентов
- [ ] Unit тесты для repository methods
- [ ] Integration тесты с реальной PostgreSQL
- [ ] WebSocket connection тесты
- [ ] RabbitMQ message flow тесты

## Критические замечания по требованиям

### ⚠️ Ограничения из задания:
1. **Только разрешенные пакеты**: pgx/v5, amqp091-go, gorilla/websocket
2. **JWT аутентификация** - проблема: нужен JWT пакет, но не указан в разрешенных
3. **Проект должен компилироваться**: `go build -o ride-hail-system .`
4. **PostGIS функции** - обязательны для геопространственных запросов
5. **Graceful shutdown** - обязательно для всех сервисов
6. **Structured JSON logging** - с обязательными полями

### 🔧 Что нужно исправить немедленно:
1. **Добавить WebSocket пакет в go.mod**:
   ```bash
   go get github.com/gorilla/websocket
   ```

2. **Решить проблему с JWT** - возможно использовать встроенные crypto пакеты

3. **Добавить недостающие поля в модели** - убедиться что все поля из БД покрыты

## Порядок выполнения (рекомендуемый)

1. **Сначала завершите Repository** - это основа для всех других компонентов
2. **Затем Service слой** - бизнес-логика должна быть протестирована
3. **WebSocket и API одновременно** - они взаимозависимы
4. **RabbitMQ в последнюю очередь** - требует работающих WebSocket
5. **Интеграционное тестирование** - после всех компонентов

## Следующие шаги

Выберите с какой фазы начать и создавайте файлы по одному. Рекомендую начать с **Фазы 1** (Repository), так как она является фундаментом для всех остальных компонентов.

**Важно**: Каждый файл должен компилироваться без ошибок перед переходом к следующему этапу.


## 1. ОЧИСТКА КОДА (Удаление лишнего функционала)

### 1.1 API Layer (api/api.go)
- [ ] Удалить `RegisterDriverHandler` - регистрация не нужна
- [ ] Удалить `LoginHandler` - авторизация не нужна  
- [ ] Удалить структуры `RegisterRequest`, `LoginRequest`, `LoginResponse`
- [ ] Удалить неиспользуемые импорты после очистки
- [ ] Оставить только: `GetDriverHandler`, `UpdateLocationHandler`, `UpdateStatusHandler`

### 1.2 Router (router/router.go)
- [ ] Удалить маршруты `/register` и `/login`
- [ ] Упростить middleware - оставить только базовую JWT проверку
- [ ] Убрать verification middleware
- [ ] Оставить маршруты: `GET /driver`, `PUT /location`, `PUT /status`

### 1.3 Service Layer (service/service.go)
- [ ] Удалить `RegisterDriver` метод
- [ ] Удалить `LoginDriver` метод  
- [ ] Удалить `VerifyDriverToken` метод
- [ ] Удалить связанные структуры и интерфейсы
- [ ] Оставить: `GetDriverByID`, `UpdateLocation`, `UpdateStatus`

### 1.4 Repository Layer (repository/repository.go)
- [ ] Удалить `CreateDriver` метод (регистрация)
- [ ] Удалить `GetDriverByEmail` метод (для логина)
- [ ] Удалить `UpdateDriverVerification` метод
- [ ] Оставить: `GetDriverByID`, `UpdateDriverLocation`, `UpdateDriverStatus`
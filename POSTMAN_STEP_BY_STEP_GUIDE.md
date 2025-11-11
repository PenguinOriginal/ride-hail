# Пошаговое руководство создания заказа такси в Postman

## Предварительные условия ✅
- [x] Пассажир зарегистрирован и авторизован
- [x] Водитель зарегистрирован, верифицирован и авторизован
- [x] Все сервисы запущены и работают

## Шаг 1: Водитель выходит в онлайн

### 1.1 Установить статус водителя "ONLINE"
```
POST {{base_url_driver}}/drivers/{{driver_id}}/status
Authorization: Bearer {{driver_token}}
Content-Type: application/json

{
  "status": "ONLINE"
}
```

**Ожидаемый результат:**
```json
{
  "driver_id": "driver-abc123",
  "status": "ONLINE",
  "updated_at": "2025-11-11T12:00:00Z"
}
```

### 1.2 Обновить местоположение водителя
```
POST {{base_url_driver}}/drivers/{{driver_id}}/location
Authorization: Bearer {{driver_token}}
Content-Type: application/json

{
  "latitude": 43.238949,
  "longitude": 76.889709,
  "accuracy": 10.0
}
```

**Ожидаемый результат:**
```json
{
  "driver_id": "driver-abc123",
  "latitude": 43.238949,
  "longitude": 76.889709,
  "accuracy": 10.0,
  "updated_at": "2025-11-11T12:00:00Z"
}
```

**Post-request Script:**
```javascript
pm.test("Driver location updated", function () {
    pm.response.to.have.status(200);
});
```

---

## Шаг 2: Пассажир создает заказ

### 2.1 Создание заказа поездки
```
POST {{base_url_ride}}/rides
Authorization: Bearer {{passenger_token}}
Content-Type: application/json

{
  "passenger_id": "{{passenger_id}}",
  "pickup_location": {
    "latitude": 43.238949,
    "longitude": 76.889709,
    "address": "ул. Достык, 123, Алматы"
  },
  "destination": {
    "latitude": 43.222015,
    "longitude": 76.851511,
    "address": "Аэропорт Алматы"
  },
  "vehicle_type": "ECONOMY",
  "notes": "Прошу подъехать к главному входу"
}
```

**Ожидаемый результат:**
```json
{
  "ride_id": "ride-xyz789",
  "passenger_id": "passenger-passenger",
  "status": "REQUESTED",
  "pickup_location": {
    "latitude": 43.238949,
    "longitude": 76.889709,
    "address": "ул. Достык, 123, Алматы"
  },
  "destination": {
    "latitude": 43.222015,
    "longitude": 76.851511,
    "address": "Аэропорт Алматы"
  },
  "vehicle_type": "ECONOMY",
  "notes": "Прошу подъехать к главному входу",
  "created_at": "2025-11-11T12:01:00Z"
}
```

**Post-request Script:**
```javascript
if (pm.response.code === 201) {
    const response = pm.response.json();
    pm.environment.set("ride_id", response.ride_id);
    console.log("Ride created with ID:", response.ride_id);
    
    pm.test("Ride created successfully", function () {
        pm.expect(response.status).to.eql("REQUESTED");
        pm.expect(response.passenger_id).to.eql(pm.environment.get("passenger_id"));
    });
} else {
    console.log("Failed to create ride:", pm.response.text());
}
```

---

## Шаг 3: Проверка статуса заказа

### 3.1 Пассажир проверяет статус заказа
```
GET {{base_url_ride}}/rides/{{ride_id}}
Authorization: Bearer {{passenger_token}}
```

**Ожидаемый результат:**
```json
{
  "ride_id": "ride-xyz789",
  "passenger_id": "passenger-passenger",
  "driver_id": null,
  "status": "REQUESTED",
  "pickup_location": {
    "latitude": 43.238949,
    "longitude": 76.889709,
    "address": "ул. Достык, 123, Алматы"
  },
  "destination": {
    "latitude": 43.222015,
    "longitude": 76.851511,
    "address": "Аэропорт Алматы"
  },
  "vehicle_type": "ECONOMY",
  "created_at": "2025-11-11T12:01:00Z",
  "estimated_fare": 2500.0
}
```

---

## Шаг 4: Водитель ищет доступные заказы

### 4.1 Получить список доступных заказов
```
GET {{base_url_driver}}/drivers/{{driver_id}}/available-rides
Authorization: Bearer {{driver_token}}
```

**Ожидаемый результат:**
```json
[
  {
    "ride_id": "ride-xyz789",
    "passenger_id": "passenger-passenger",
    "pickup_location": {
      "latitude": 43.238949,
      "longitude": 76.889709,
      "address": "ул. Достык, 123, Алматы"
    },
    "destination": {
      "latitude": 43.222015,
      "longitude": 76.851511,
      "address": "Аэропорт Алматы"
    },
    "vehicle_type": "ECONOMY",
    "distance_to_pickup": 0.5,
    "estimated_fare": 2500.0,
    "created_at": "2025-11-11T12:01:00Z"
  }
]
```

**Tests:**
```javascript
pm.test("Available rides found", function () {
    const rides = pm.response.json();
    pm.expect(rides).to.be.an('array');
    pm.expect(rides.length).to.be.greaterThan(0);
    
    // Проверяем, что наш заказ в списке
    const ourRide = rides.find(ride => ride.ride_id === pm.environment.get("ride_id"));
    pm.expect(ourRide).to.not.be.undefined;
    console.log("Our ride found in available rides:", ourRide.ride_id);
});
```

---

## Шаг 5: Водитель принимает заказ

### 5.1 Принять заказ
```
POST {{base_url_driver}}/drivers/{{driver_id}}/accept
Authorization: Bearer {{driver_token}}
Content-Type: application/json

{
  "ride_id": "{{ride_id}}",
  "estimated_arrival_minutes": 5
}
```

**Ожидаемый результат:**
```json
{
  "ride_id": "ride-xyz789",
  "driver_id": "driver-abc123",
  "status": "ACCEPTED",
  "estimated_arrival": "2025-11-11T12:06:00Z",
  "driver_info": {
    "name": "Водитель Тест",
    "phone": "+77001234567",
    "vehicle": {
      "make": "Toyota",
      "model": "Corolla",
      "color": "White",
      "plate": "KZ 001 ABC"
    }
  }
}
```

**Post-request Script:**
```javascript
if (pm.response.code === 200) {
    const response = pm.response.json();
    console.log("Ride accepted by driver:", response.driver_id);
    
    pm.test("Ride accepted successfully", function () {
        pm.expect(response.status).to.eql("ACCEPTED");
        pm.expect(response.ride_id).to.eql(pm.environment.get("ride_id"));
        pm.expect(response.driver_id).to.eql(pm.environment.get("driver_id"));
    });
} else {
    console.log("Failed to accept ride:", pm.response.text());
}
```

---

## Шаг 6: Проверка обновленного статуса

### 6.1 Пассажир видит, что заказ принят
```
GET {{base_url_ride}}/rides/{{ride_id}}
Authorization: Bearer {{passenger_token}}
```

**Ожидаемый результат:**
```json
{
  "ride_id": "ride-xyz789",
  "passenger_id": "passenger-passenger",
  "driver_id": "driver-abc123",
  "status": "ACCEPTED",
  "pickup_location": {
    "latitude": 43.238949,
    "longitude": 76.889709,
    "address": "ул. Достык, 123, Алматы"
  },
  "destination": {
    "latitude": 43.222015,
    "longitude": 76.851511,
    "address": "Аэропорт Алматы"
  },
  "driver_info": {
    "name": "Водитель Тест",
    "phone": "+77001234567",
    "vehicle": {
      "make": "Toyota",
      "model": "Corolla",
      "color": "White",
      "plate": "KZ 001 ABC"
    }
  },
  "estimated_arrival": "2025-11-11T12:06:00Z",
  "estimated_fare": 2500.0
}
```

**Tests:**
```javascript
pm.test("Ride has been accepted", function () {
    const response = pm.response.json();
    pm.expect(response.status).to.eql("ACCEPTED");
    pm.expect(response.driver_id).to.not.be.null;
    pm.expect(response.driver_info).to.be.an('object');
    console.log("Driver assigned:", response.driver_info);
});
```

---

## Шаг 7: Водитель прибывает к месту подачи

### 7.1 Уведомление о прибытии
```
POST {{base_url_driver}}/drivers/{{driver_id}}/arrived
Authorization: Bearer {{driver_token}}
Content-Type: application/json

{
  "ride_id": "{{ride_id}}"
}
```

**Ожидаемый результат:**
```json
{
  "ride_id": "ride-xyz789",
  "status": "DRIVER_ARRIVED",
  "arrived_at": "2025-11-11T12:06:00Z",
  "message": "Driver has arrived at pickup location"
}
```

---

## Шаг 8: Начало поездки

### 8.1 Водитель начинает поездку
```
POST {{base_url_driver}}/drivers/{{driver_id}}/start-ride
Authorization: Bearer {{driver_token}}
Content-Type: application/json

{
  "ride_id": "{{ride_id}}"
}
```

**Ожидаемый результат:**
```json
{
  "ride_id": "ride-xyz789",
  "status": "IN_PROGRESS",
  "started_at": "2025-11-11T12:07:00Z",
  "message": "Ride has started"
}
```

### 8.2 Обновление местоположения во время поездки
```
POST {{base_url_driver}}/drivers/{{driver_id}}/location
Authorization: Bearer {{driver_token}}
Content-Type: application/json

{
  "latitude": 43.235000,
  "longitude": 76.885000,
  "accuracy": 5.0
}
```

**Примечание:** Повторяйте это действие несколько раз с разными координатами для симуляции движения.

---

## Шаг 9: Завершение поездки

### 9.1 Водитель завершает поездку
```
POST {{base_url_driver}}/drivers/{{driver_id}}/complete
Authorization: Bearer {{driver_token}}
Content-Type: application/json

{
  "ride_id": "{{ride_id}}",
  "final_fare": 2500.0,
  "distance_km": 12.5,
  "duration_minutes": 25
}
```

**Ожидаемый результат:**
```json
{
  "ride_id": "ride-xyz789",
  "status": "COMPLETED",
  "final_fare": 2500.0,
  "distance_km": 12.5,
  "duration_minutes": 25,
  "completed_at": "2025-11-11T12:32:00Z",
  "message": "Ride completed successfully"
}
```

**Post-request Script:**
```javascript
if (pm.response.code === 200) {
    const response = pm.response.json();
    console.log("Ride completed:", response.ride_id);
    
    pm.test("Ride completed successfully", function () {
        pm.expect(response.status).to.eql("COMPLETED");
        pm.expect(response.final_fare).to.be.a('number');
        pm.expect(response.distance_km).to.be.a('number');
        pm.expect(response.duration_minutes).to.be.a('number');
    });
}
```

---

## Шаг 10: Оценка поездки (опционально)

### 10.1 Пассажир оценивает поездку
```
POST {{base_url_ride}}/rides/{{ride_id}}/rate
Authorization: Bearer {{passenger_token}}
Content-Type: application/json

{
  "rating": 5,
  "comment": "Отличный водитель, быстрая подача, комфортная поездка!"
}
```

**Ожидаемый результат:**
```json
{
  "ride_id": "ride-xyz789",
  "rating": 5,
  "comment": "Отличный водитель, быстрая подача, комфортная поездка!",
  "rated_at": "2025-11-11T12:35:00Z",
  "message": "Ride rated successfully"
}
```

---

## Шаг 11: Финальная проверка статуса

### 11.1 Проверить финальный статус поездки
```
GET {{base_url_ride}}/rides/{{ride_id}}
Authorization: Bearer {{passenger_token}}
```

**Ожидаемый результат:**
```json
{
  "ride_id": "ride-xyz789",
  "passenger_id": "passenger-passenger",
  "driver_id": "driver-abc123",
  "status": "COMPLETED",
  "pickup_location": {
    "latitude": 43.238949,
    "longitude": 76.889709,
    "address": "ул. Достык, 123, Алматы"
  },
  "destination": {
    "latitude": 43.222015,
    "longitude": 76.851511,
    "address": "Аэропорт Алматы"
  },
  "driver_info": {
    "name": "Водитель Тест",
    "phone": "+77001234567",
    "vehicle": {
      "make": "Toyota",
      "model": "Corolla",
      "color": "White",
      "plate": "KZ 001 ABC"
    }
  },
  "final_fare": 2500.0,
  "distance_km": 12.5,
  "duration_minutes": 25,
  "rating": 5,
  "comment": "Отличный водитель, быстрая подача, комфортная поездка!",
  "created_at": "2025-11-11T12:01:00Z",
  "started_at": "2025-11-11T12:07:00Z",
  "completed_at": "2025-11-11T12:32:00Z"
}
```

---

## Полная последовательность тестов для Postman Collection

### Создайте коллекцию "RideHail Complete Flow" с папками:

1. **Setup**
   - Health Check All Services
   - Register Passenger
   - Login Passenger
   - Register Driver (Admin)
   - Verify Driver (Admin)
   - Login Driver

2. **Pre-Ride**
   - Driver Go Online
   - Driver Update Location

3. **Create Ride**
   - Passenger Create Ride
   - Check Ride Status
   - Driver Get Available Rides

4. **Accept Ride**
   - Driver Accept Ride
   - Check Updated Ride Status

5. **Complete Ride**
   - Driver Arrived
   - Driver Start Ride
   - Driver Update Location (Multiple)
   - Driver Complete Ride

6. **Post-Ride**
   - Passenger Rate Ride
   - Final Status Check

### Environment переменные для использования:
```json
{
  "base_url_admin": "http://localhost:3004",
  "base_url_driver": "http://localhost:3001",
  "base_url_ride": "http://localhost:3000",
  "passenger_token": "",
  "driver_token": "",
  "passenger_id": "",
  "driver_id": "",
  "ride_id": "",
  "passenger_email": "testpassenger@example.com",
  "driver_email": "testdriver@example.com",
  "test_password": "password123"
}
```

---

## Возможные ошибки и их решения

### Ошибка: "No available drivers"
**Решение:** Убедитесь, что водитель:
1. Зарегистрирован и верифицирован
2. Авторизован (имеет валидный токен)
3. Статус установлен в "ONLINE"
4. Обновил свое местоположение

### Ошибка: "Driver already has an active ride"
**Решение:** Завершите текущую поездку водителя или используйте другого водителя

### Ошибка: "Unauthorized"
**Решение:** Проверьте, что токены не истекли и правильно указаны в заголовках

### Ошибка: "Ride not found"
**Решение:** Проверьте правильность ride_id в переменных среды

Этот полный цикл покрывает весь процесс заказа такси от создания до завершения поездки!

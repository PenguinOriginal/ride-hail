 Ride-Hail: Полный сценарий тестирования
Предварительные требования:

Driver Service: http://localhost:8081
Ride Service: http://localhost:8082
PostgreSQL и RabbitMQ запущены


📝 ЭТАП 1: Регистрация драйвера
1.1 Регистрация драйвера (POST)
httpPOST http://localhost:8081/drivers/register
Content-Type: application/json

{
  "email": "driver1@test.com",
  "password": "password123",
  "license_number": "DL12345",
  "vehicle_type": "ECONOMY",
  "vehicle_attrs": {
    "make": "Toyota",
    "model": "Camry",
    "year": 2020,
    "color": "White",
    "plate": "ABC123"
  }
}
Ожидаемый ответ:
json{
  "user_id": "uuid...",
  "driver_id": "uuid...",
  "status": "OFFLINE",
  "is_verified": false,
  "message": "Driver registered successfully. Awaiting verification."
}

🔐 ЭТАП 2: Аутентификация драйвера
2.1 Логин драйвера (POST)
httpPOST http://localhost:8081/drivers/login
Content-Type: application/json

{
  "email": "driver1@test.com",
  "password": "password123"
}
Ожидаемый ответ:
json{
  "token": "eyJhbGciOiJIUzI1NiIs...",
  "expires_in": 86400,
  "driver_id": "uuid...",
  "status": "OFFLINE",
  "is_verified": false
}
⚠️ Сохраните токен для следующих запросов!

✅ ЭТАП 3: Верификация драйвера (ADMIN)
3.1 Верифицировать драйвера (POST)
httpPOST http://localhost:8081/admin/drivers/{driver_id}/verify
Authorization: Bearer {admin_token}
Ожидаемый ответ:
json{
  "driver_id": "uuid...",
  "is_verified": true,
  "message": "Driver verified successfully"
}

🟢 ЭТАП 4: Драйвер выходит онлайн
4.1 Выйти онлайн (POST)
httpPOST http://localhost:8081/drivers/{driver_id}/online
Authorization: Bearer {driver_token}
Ожидаемый ответ:
json{
  "status": "AVAILABLE",
  "session_id": "uuid...",
  "message": "You are now online and ready to accept rides"
}

🌍 ЭТАП 5: Обновление локации драйвера
5.1 Отправить локацию (POST)
httpPOST http://localhost:8081/drivers/{driver_id}/location
Authorization: Bearer {driver_token}
Content-Type: application/json

{
  "latitude": 51.108999,
  "longitude": 71.392600,
  "accuracy": 10.5
}
Ожидаемый ответ:
json{
  "status": "location updated"
}

🔌 ЭТАП 6: WebSocket подключение драйвера
6.1 Подключиться через WebSocket
ws://localhost:8081/ws/drivers
После подключения отправить:
json{
  "type": "auth",
  "data": {
    "token": "{driver_token}"
  }
}
Ожидаемый ответ:
json{
  "type": "auth_success",
  "data": {
    "success": true,
    "message": "Authentication successful",
    "driver_id": "uuid...",
    "user_id": "uuid...",
    "expires_at": "2025-01-15T10:00:00Z"
  },
  "timestamp": "2025-01-14T10:00:00Z"
}

🚗 ЭТАП 7: Пассажир создает заказ
7.1 Создать заказ (POST)
httpPOST http://localhost:8082/rides
Content-Type: application/json

{
  "passenger_id": "passenger-uuid",
  "pickup_location": {
    "latitude": 51.108999,
    "longitude": 71.392600,
    "address": "Astana, Mangilik El 55"
  },
  "destination": {
    "latitude": 51.128999,
    "longitude": 71.412600,
    "address": "Astana, Kabanbay Batyr 53"
  },
  "vehicle_type": "ECONOMY"
}
Ожидаемый ответ:
json{
  "id": "ride-uuid",
  "ride_number": "RIDE_20250114_001",
  "status": "REQUESTED",
  "estimated_fare": 1500.00,
  "passenger_id": "passenger-uuid",
  "pickup_coordinate_id": "coord-uuid-1",
  "destination_coordinate_id": "coord-uuid-2"
}

📲 ЭТАП 8: Драйвер получает предложение (WebSocket)
Драйвер автоматически получит через WebSocket:
json{
  "type": "ride_offer",
  "data": {
    "offer_id": "offer_ride-uuid_abc123",
    "ride_id": "ride-uuid",
    "ride_number": "RIDE_20250114_001",
    "pickup_location": {
      "latitude": 51.108999,
      "longitude": 71.392600,
      "address": "Astana, Mangilik El 55"
    },
    "destination_location": {
      "latitude": 51.128999,
      "longitude": 71.412600,
      "address": "Astana, Kabanbay Batyr 53"
    },
    "driver_earnings": 1200.00,
    "distance_to_pickup_km": 0.5,
    "estimated_duration": 15,
    "expires_at": "2025-01-14T10:00:30Z"
  },
  "timestamp": "2025-01-14T10:00:00Z"
}

✅ ЭТАП 9: Драйвер принимает заказ (WebSocket)
9.1 Отправить принятие через WebSocket
json{
  "type": "ride_response",
  "data": {
    "offer_id": "offer_ride-uuid_abc123",
    "ride_id": "ride-uuid",
    "accepted": true,
    "current_location": {
      "latitude": 51.108999,
      "longitude": 71.392600
    },
    "estimated_arrival": 5
  }
}
Ожидаемый ответ:
json{
  "type": "response_received",
  "data": {
    "offer_id": "offer_ride-uuid_abc123",
    "ride_id": "ride-uuid",
    "message": "Your response has been received"
  },
  "timestamp": "2025-01-14T10:00:05Z"
}

🚦 ЭТАП 10: Начать поездку
10.1 Начать поездку (POST)
httpPOST http://localhost:8081/drivers/{driver_id}/start
Authorization: Bearer {driver_token}
Content-Type: application/json

{
  "ride_id": "ride-uuid",
  "driver_location": {
    "latitude": 51.108999,
    "longitude": 71.392600,
    "accuracy": 10.0
  }
}
Ожидаемый ответ:
json{
  "ride_id": "ride-uuid",
  "status": "BUSY",
  "started_at": "2025-01-14T10:05:00Z",
  "message": "Ride started successfully"
}

🏁 ЭТАП 11: Завершить поездку
11.1 Завершить поездку (POST)
httpPOST http://localhost:8081/drivers/{driver_id}/complete
Authorization: Bearer {driver_token}
Content-Type: application/json

{
  "ride_id": "ride-uuid",
  "final_location": {
    "latitude": 51.128999,
    "longitude": 71.412600,
    "accuracy": 10.0
  },
  "actual_distance_km": 3.5,
  "actual_duration_minutes": 15
}
Ожидаемый ответ:
json{
  "ride_id": "ride-uuid",
  "status": "AVAILABLE",
  "completed_at": "2025-01-14T10:20:00Z",
  "driver_earnings": 1216.00,
  "message": "Ride completed successfully"
}

🔴 ЭТАП 12: Выйти оффлайн
12.1 Выйти оффлайн (POST)
httpPOST http://localhost:8081/drivers/{driver_id}/offline?session_id={session_id}
Authorization: Bearer {driver_token}
Ожидаемый ответ:
json{
  "status": "OFFLINE",
  "session_id": "uuid...",
  "session_summary": {
    "duration_hours": 2.5,
    "rides_completed": 1,
    "earnings": 1216.00
  },
  "message": "You are now offline"
}

❌ ОПЦИОНАЛЬНЫЕ СЦЕНАРИИ
Отклонить заказ (WebSocket)
json{
  "type": "ride_response",
  "data": {
    "offer_id": "offer_ride-uuid_abc123",
    "ride_id": "ride-uuid",
    "accepted": false,
    "reason": "Too far away"
  }
}
Отменить заказ (Пассажир)
httpPOST http://localhost:8082/rides/{ride_id}/cancel
Content-Type: application/json

{
  "reason": "Changed my mind"
}

🔍 Проверка статуса заказа
Получить статус заказа
httpGET http://localhost:8082/rides/{ride_id}
Ожидаемый ответ:
json{
  "id": "ride-uuid",
  "ride_number": "RIDE_20250114_001",
  "status": "MATCHED",
  "driver_id": "driver-uuid",
  "passenger_id": "passenger-uuid",
  "estimated_fare": 1500.00,
  "final_fare": null,
  "requested_at": "2025-01-14T10:00:00Z",
  "matched_at": "2025-01-14T10:00:05Z"
}

🐛 Проверка здоровья сервисов
Driver Service Health
httpGET http://localhost:8081/health
Ride Service Health
httpGET http://localhost:8082/health

📊 Важные заметки:

Порядок важен: Драйвер ДОЛЖЕН быть verified перед выходом онлайн
WebSocket обязателен: Без WebSocket драйвер не получит предложения
Токены: Сохраняйте JWT токены для всех защищенных эндпоинтов
Локация: Обновляйте локацию каждые 3+ секунды (rate limit)
Статусы:

OFFLINE → AVAILABLE → BUSY → AVAILABLE → OFFLINE




🔧 Troubleshooting:
Если драйвер не получает заказы:

Проверьте is_verified = true
Проверьте status = AVAILABLE
Проверьте WebSocket подключение
Проверьте что локация обновлена
Проверьте RabbitMQ очереди

Если WebSocket не работает:

Проверьте JWT токен
Проверьте что отправили auth сообщение
Проверьте логи сервера
Используйте Postman WebSocket клиент


{
    "type": "auth",
    "data": {
        "token": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJ1c2VyX2lkIjoiODVjYjZlNTctYjU4Zi00YWNjLWIwNjgtMWExZTA3NDdlOGRhIiwicm9sZSI6IlBBU1NFTkdFUiIsImVtYWlsIjoicGFhYWFhYWFzc2VuZ2VyX3Rlc3RfQHRlc3QuY29tIiwiZXhwIjoxNzYzMzAxOTQxLCJpYXQiOjE3NjMyMTU1NDF9.zJgMPKiH_L_YHTcoQqYKrXfqs59IT-WaBL0eBHtdkwc"
    }
}
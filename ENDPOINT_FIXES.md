# Исправления endpoint'ов RideHail API

## Правильные URL для тестирования

### Admin Service (порт 3004)
```
GET http://localhost:3004/health
POST http://localhost:3004/admin/drivers/register
PUT http://localhost:3004/admin/drivers/{driver_id}/verify
GET http://localhost:3004/admin/drivers/{driver_id}
GET http://localhost:3004/admin/drivers
GET http://localhost:3004/admin/overview
GET http://localhost:3004/admin/rides/active
POST http://localhost:3004/admin/passengers/register
POST http://localhost:3004/admin/passengers/login
```

### Driver Service (порт 3001)
```
GET http://localhost:3001/health
POST http://localhost:3001/drivers/login
POST http://localhost:3001/drivers/{driver_id}/online
POST http://localhost:3001/drivers/{driver_id}/offline
POST http://localhost:3001/drivers/{driver_id}/status
POST http://localhost:3001/drivers/{driver_id}/location
GET http://localhost:3001/drivers/{driver_id}/available-rides
POST http://localhost:3001/drivers/{driver_id}/accept
POST http://localhost:3001/drivers/{driver_id}/arrived
POST http://localhost:3001/drivers/{driver_id}/start-ride
POST http://localhost:3001/drivers/{driver_id}/complete
GET http://localhost:3001/ws/drivers (WebSocket)
```

### Ride Service (порт 3000)
```
GET http://localhost:3000/health
POST http://localhost:3000/passengers/register
POST http://localhost:3000/passengers/login
POST http://localhost:3000/rides
GET http://localhost:3000/rides/{ride_id}
POST http://localhost:3000/rides/{ride_id}/rate
PUT http://localhost:3000/rides/{ride_id}/cancel
GET http://localhost:3000/rides/passenger/{passenger_id}
GET http://localhost:3000/ws/rides (WebSocket)
```

## Исправленная последовательность тестирования

### 1. Регистрация водителя (Admin Service)
```bash
curl -X POST "http://localhost:3004/admin/drivers/register" \
  -H "Content-Type: application/json" \
  -d '{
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
```

**Ожидаемый ответ:**
```json
{
  "driver_id": "driver-abc123...",
  "email": "testdriver@example.com",
  "status": "PENDING_VERIFICATION",
  "message": "Driver registered successfully"
}
```

### 2. Верификация водителя (Admin Service)
```bash
curl -X PUT "http://localhost:3004/admin/drivers/{driver_id}/verify"
```

### 3. Логин водителя (Driver Service)
```bash
curl -X POST "http://localhost:3001/drivers/login" \
  -H "Content-Type: application/json" \
  -d '{
    "email": "testdriver@example.com",
    "password": "password123"
  }'
```

**Ожидаемый ответ:**
```json
{
  "token": "driver-token-xyz789...",
  "driver_id": "driver-abc123...",
  "email": "testdriver@example.com",
  "expires_in": 86400
}
```

### 4. Статус водителя онлайн (Driver Service)
```bash
curl -X POST "http://localhost:3001/drivers/{driver_id}/online" \
  -H "Authorization: Bearer {driver_token}" \
  -H "Content-Type: application/json"
```

## Частые ошибки и решения

### Ошибка 404: "page not found"
**Причина:** Неправильный URL или метод HTTP
**Решение:** Проверьте правильность URL и HTTP метода

### Ошибка: URL формируется как "drivers/c036365b.../verify"
**Причина:** Пропущен слэш между путями
**Решение:** Убедитесь, что URL формируется как `/admin/drivers/{id}/verify`

### Ошибка 401: "Unauthorized"
**Причина:** Отсутствует или неправильный токен авторизации
**Решение:** Убедитесь, что токен добавлен в заголовок `Authorization: Bearer {token}`

### Ошибка 500: Internal Server Error
**Причина:** Ошибка на стороне сервера
**Решение:** Проверьте логи сервиса: `docker logs ridehail_driver_service`

## PowerShell команды для тестирования

### Тест логина водителя
```powershell
# Создаем данные для логина
@"
{
  "email": "testdriver@example.com",
  "password": "password123"
}
"@ | Out-File -FilePath "driver_login.json" -Encoding UTF8

# Выполняем логин
$response = Invoke-WebRequest -Uri "http://localhost:3001/drivers/login" -Method POST -Body (Get-Content "driver_login.json" -Raw) -ContentType "application/json" -UseBasicParsing

# Выводим результат
Write-Host "Status: $($response.StatusCode)"
Write-Host "Response: $($response.Content)"

# Если успешно, сохраняем токен
if ($response.StatusCode -eq 200) {
    $loginData = $response.Content | ConvertFrom-Json
    $driverToken = $loginData.token
    $driverId = $loginData.driver_id
    Write-Host "Driver Token: $driverToken"
    Write-Host "Driver ID: $driverId"
}
```

### Быстрая проверка всех сервисов
```powershell
# Проверка здоровья всех сервисов
$services = @(
    @{Name="Admin"; Url="http://localhost:3004/health"},
    @{Name="Driver"; Url="http://localhost:3001/health"},
    @{Name="Ride"; Url="http://localhost:3000/health"}
)

foreach ($service in $services) {
    try {
        $response = Invoke-WebRequest -Uri $service.Url -UseBasicParsing
        Write-Host "$($service.Name) Service: OK ($($response.StatusCode))" -ForegroundColor Green
    } catch {
        Write-Host "$($service.Name) Service: FAILED - $($_.Exception.Message)" -ForegroundColor Red
    }
}
```

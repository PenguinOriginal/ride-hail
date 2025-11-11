# Полное руководство по тестированию RideHail в Postman

## Содержание
1. [Подготовка и настройка](#подготовка-и-настройка)
2. [Базовые тесты функциональности](#базовые-тесты-функциональности)
3. [Тестирование граничных случаев](#тестирование-граничных-случаев)
4. [Тестирование на ошибки и панику](#тестирование-на-ошибки-и-панику)
5. [Стресс-тестирование](#стресс-тестирование)
6. [Тестирование безопасности](#тестирование-безопасности)
7. [Тестирование производительности](#тестирование-производительности)

## Подготовка и настройка

### 1. Настройка Environment в Postman

Создайте новую среду с названием "RideHail Testing" и добавьте переменные:

```json
{
  "base_url_admin": "http://localhost:3004",
  "base_url_driver": "http://localhost:3001", 
  "base_url_ride": "http://localhost:3000",
  "driver_token": "",
  "passenger_token": "",
  "driver_id": "",
  "passenger_id": "",
  "ride_id": "",
  "session_id": "",
  "test_email_driver": "testdriver@example.com",
  "test_email_passenger": "testpassenger@example.com",
  "test_password": "password123"
}
```

### 2. Запуск сервисов

```bash
# В терминале
cd /path/to/ridehail
docker-compose up -d

# Проверка статуса
docker ps
```

## Базовые тесты функциональности

### Тест 1: Проверка здоровья сервисов

#### 1.1 Admin Service Health
```
GET {{base_url_admin}}/health
```

**Ожидаемый результат:**
- Status: `200 OK`
- Body: `{"status": "ok", "service": "admin-service"}`

#### 1.2 Driver Service Health
```
GET {{base_url_driver}}/health
```

#### 1.3 Ride Service Health
```
GET {{base_url_ride}}/health
```

### Тест 2: Регистрация и управление пассажирами

#### 2.1 Регистрация пассажира
```
POST {{base_url_ride}}/passengers/register
Content-Type: application/json

{
  "email": "{{test_email_passenger}}",
  "password": "{{test_password}}",
  "first_name": "Test",
  "last_name": "Passenger", 
  "phone": "+7700123456"
}
```

**Post-request Script:**
```javascript
if (pm.response.code === 201) {
    const response = pm.response.json();
    pm.environment.set("passenger_id", response.passenger_id);
    console.log("Passenger registered with ID:", response.passenger_id);
}
```
{
    "passenger_id": "5bbf9202-b766-4fb0-94a8-97d77d86f932",
    "email": "mmoldabekov@gmail.com",
    "first_name": "Test",
    "last_name": "Passenger",
    "status": "ACTIVE",
    "message": "Passenger successfully registered"
    
}
{
    "token": "passenger-token-b917866f9c62f2bd0427bece8613ced4",
    "user_id": "passenger-mmoldabekov",
    "passenger_id": "passenger-mmoldabekov",
    "email": "mmoldabekov@gmail.com",
    "expires_in": 86400
}
#### 2.2 Логин пассажира
```
POST {{base_url_ride}}/passengers/login
Content-Type: application/json

{
  "email": "{{test_email_passenger}}",
  "password": "{{test_password}}"
}
```

**Post-request Script:**
```javascript
if (pm.response.code === 200) {
    const response = pm.response.json();
    pm.environment.set("passenger_token", response.token);
    console.log("Passenger logged in with token:", response.token);
}
```

### Тест 3: Регистрация и управление водителями

#### 3.1 Регистрация водителя через админку
```
POST {{base_url_admin}}/admin/drivers/register
Content-Type: application/json
ridehail_driver_service  | goroutine 64 [running]:
ridehail_driver_service  | net/http.(*conn).serve.func1()
ridehail_driver_service  |      net/http/server.go:1947 +0xbe
ridehail_driver_service  | panic({0x90e060?, 0xe3dbe0?})
ridehail_driver_service  |      runtime/panic.go:792 +0x132
ridehail_driver_service  | ride-hail/internal/logger.(*Logger).Error(0xc00027af60, {0x9d22d5, 0x21}, {0x0, 0x0}, {0xc0001f18f0, 0x2, 0xc000188030?})
ridehail_driver_service  |      ride-hail/internal/logger/logger.go:100 +0x64
ridehail_driver_service  | ride-hail/internal/driver-service/router.(*Router).SetupRoutes.(*Router).protectedWithVerification.(*JWTMiddleware).RequireDriverAuth.func8({0xa82b20, 0xc00030c380}, 0xc00016edc0)
ridehail_driver_service  |      ride-hail/internal/auth/middleware.go:77 +0x319       
ridehail_driver_service  | net/http.HandlerFunc.ServeHTTP(0xc00027c3c0?, {0xa82b20?, 0xc00030c380?}, 0x9c556b?)
ridehail_driver_service  |      net/http/server.go:2294 +0x29
ridehail_driver_service  | net/http.(*ServeMux).ServeHTTP(0x9c4e53?, {0xa82b20, 0xc00030c380}, 0xc00016edc0)
ridehail_driver_service  |      net/http/server.go:2822 +0x1c4
ridehail_driver_service  | main.main.(*Router).LoggingMiddleware.func4({0xa82b20, 0xc00030c380}, 0xc00016edc0)
ridehail_driver_service  |      ride-hail/internal/driver-service/router/router.go:75 
+0x211
ridehail_driver_service  | net/http.HandlerFunc.ServeHTTP(0xc00011fef0?, {0xa82b20?, 0xc00030c380?}, 0x9cd9e3?)
ridehail_driver_service  |      net/http/server.go:2294 +0x29
ridehail_driver_service  | 2025/11/11 10:51:38 http: panic serving 172.19.0.1:49150: runtime error: invalid memory address or nil pointer dereference
ridehail_driver_service  | main.main.(*Router).CORSMiddleware.func5({0xa82b20, 0xc00030c380}, 0xc00016edc0)
ridehail_driver_service  |      ride-hail/internal/driver-service/router/router.go:91 
+0x10d
ridehail_driver_service  | net/http.HandlerFunc.ServeHTTP(0x415ae5?, {0xa82b20?, 0xc00030c380?}, 0xc00030c301?)
ridehail_driver_service  |      net/http/server.go:2294 +0x29
ridehail_driver_service  | net/http.serverHandler.ServeHTTP({0xa7fd70?}, {0xa82b20?, 0xc00030c380?}, 0x6?)
ridehail_driver_service  |      net/http/server.go:3301 +0x8e
ridehail_driver_service  | net/http.(*conn).serve(0xc00021c510, {0xa83ab0, 0xc0000a4660})
ridehail_driver_service  |      net/http/server.go:2102 +0x625
ridehail_driver_service  | created by net/http.(*Server).Serve in goroutine 60        
ridehail_driver_service  |      net/http/server.go:3454 +0x485
ridehail_driver_service  | goroutine 64 [running]:
ridehail_driver_service  | net/http.(*conn).serve.func1()
ridehail_driver_service  |      net/http/server.go:1947 +0xbe
ridehail_driver_service  | panic({0x90e060?, 0xe3dbe0?})
ridehail_driver_service  |      runtime/panic.go:792 +0x132
ridehail_driver_service  | ride-hail/internal/logger.(*Logger).Error(0xc00027af60, {0x9d22d5, 0x21}, {0x0, 0x0}, {0xc0001f18f0, 0x2, 0xc000188030?})
ridehail_driver_service  |      ride-hail/internal/logger/logger.go:100 +0x64
ridehail_driver_service  | ride-hail/internal/driver-service/router.(*Router).SetupRoutes.(*Router).protectedWithVerification.(*JWTMiddleware).RequireDriverAuth.func8({0xa82b20, 0xc00030c380}, 0xc00016edc0)
ridehail_driver_service  |      ride-hail/internal/auth/middleware.go:77 +0x319       
ridehail_driver_service  | net/http.HandlerFunc.ServeHTTP(0xc00027c3c0?, {0xa82b20?, 0xc00030c380?}, 0x9c556b?)
ridehail_driver_service  |      net/http/server.go:2294 +0x29
ridehail_driver_service  | net/http.(*ServeMux).ServeHTTP(0x9c4e53?, {0xa82b20, 0xc00030c380}, 0xc00016edc0)
ridehail_driver_service  |      net/http/server.go:2822 +0x1c4
ridehail_driver_service  | main.main.(*Router).LoggingMiddleware.func4({0xa82b20, 0xc00030c380}, 0xc00016edc0)
ridehail_driver_service  |      ride-hail/internal/driver-service/router/router.go:75 
+0x211
ridehail_driver_service  | net/http.HandlerFunc.ServeHTTP(0xc00011fef0?, {0xa82b20?, 0xc00030c380?}, 0x9cd9e3?)
ridehail_driver_service  |      net/http/server.go:2294 +0x29
ridehail_driver_service  | main.main.(*Router).CORSMiddleware.func5({0xa82b20, 0xc00030c380}, 0xc00016edc0)
ridehail_driver_service  |      ride-hail/internal/driver-service/router/router.go:91 
+0x10d
ridehail_driver_service  | net/http.HandlerFunc.ServeHTTP(0x415ae5?, {0xa82b20?, 0xc00030c380?}, 0xc00030c301?)
{
  "email": "{{test_email_driver}}",
  "password": "{{test_password}}",
  "license_number": "KZ123ABC456",
  "vehicle_type": "ECONOMY",
  "vehicle_attrs": {
    "vehicle_make": "Toyota",
    "vehicle_model": "Corolla",
    "vehicle_color": "White",
    "vehicle_plate": "KZ 001 ABC",
    "vehicle_year": 2020
  }
}
```

**Post-request Script:**
```javascript
if (pm.response.code === 201) {
    const response = pm.response.json();
    pm.environment.set("driver_id", response.driver_id);
}
```

#### 3.2 Верификация водителя
```
PUT {{base_url_admin}}/admin/drivers/{{driver_id}}/verify
```

**Примечание:** Используется PUT метод для верификации водителя.

#### 3.3 Логин водителя
```
POST {{base_url_driver}}/drivers/login
Content-Type: application/json

{
  "email": "{{test_email_driver}}",
  "password": "{{test_password}}"
}
```

**Ожидаемый результат:**
```json
{
  "token": "driver-token-abc123...",
  "driver_id": "driver-abc123...",
  "email": "testdriver@example.com",
  "expires_in": 86400
}
```

**Post-request Script:**
```javascript
if (pm.response.code === 200) {
    const response = pm.response.json();
    pm.environment.set("driver_token", response.token);
    pm.environment.set("driver_id", response.driver_id);
    console.log("Driver logged in with token:", response.token);
    console.log("Driver ID:", response.driver_id);
}
```

## Тестирование граничных случаев

### Тест 4: Граничные значения данных

#### 4.1 Максимальная длина полей
```
POST {{base_url_ride}}/passengers/register
Content-Type: application/json

{
  "email": "very.very.very.very.very.long.email.address.that.might.exceed.normal.limits@example.com",
  "password": "verylongpasswordwithmorethan50characterstotestmaximumlength123456789",
  "first_name": "VeryLongFirstNameThatExceedsNormalLengthLimitsToTestValidation",
  "last_name": "VeryLongLastNameThatExceedsNormalLengthLimitsToTestValidation",
  "phone": "+77001234567890123456789"
}
```

#### 4.2 Минимальная длина полей
```
POST {{base_url_ride}}/passengers/register
Content-Type: application/json

{
  "email": "a@b.c",
  "password": "123",
  "first_name": "A",
  "last_name": "B",
  "phone": "+1"
}
```

#### 4.3 Специальные символы
```
POST {{base_url_ride}}/passengers/register
Content-Type: application/json

{
  "email": "test+special@example.com",
  "password": "p@ssw0rd!#$%",
  "first_name": "Тест",
  "last_name": "O'Connor",
  "phone": "+7 (700) 123-45-67"
}
```

### Тест 5: Крайние координаты

#### 5.1 Максимальные координаты
```
POST {{base_url_driver}}/drivers/{{driver_id}}/location
Content-Type: application/json
Authorization: Bearer {{driver_token}}

{
  "latitude": 90.0,
  "longitude": 180.0,
  "accuracy": 0.1
}
```

#### 5.2 Минимальные координаты
```
POST {{base_url_driver}}/drivers/{{driver_id}}/location
Content-Type: application/json
Authorization: Bearer {{driver_token}}

{
  "latitude": -90.0,
  "longitude": -180.0,
  "accuracy": 10000.0
}
```

#### 5.3 Нулевые координаты
```
POST {{base_url_driver}}/drivers/{{driver_id}}/location
Content-Type: application/json
Authorization: Bearer {{driver_token}}

{
  "latitude": 0.0,
  "longitude": 0.0,
  "accuracy": 0
}
```

## Тестирование на ошибки и панику

### Тест 6: Некорректные данные

#### 6.1 Некорректный JSON
```
POST {{base_url_ride}}/passengers/register
Content-Type: application/json

{
  "email": "test@example.com",
  "password": "password123",
  "first_name": "Test"
  // Пропущена запятая
  "last_name": "User"
}
```

**Ожидаемый результат:** `400 Bad Request`

#### 6.2 Пустой JSON
```
POST {{base_url_ride}}/passengers/register
Content-Type: application/json

{}
```

#### 6.3 Null значения
```
POST {{base_url_ride}}/passengers/register
Content-Type: application/json

{
  "email": null,
  "password": null,
  "first_name": null,
  "last_name": null
}
```

#### 6.4 Неправильный тип данных
```
POST {{base_url_driver}}/drivers/{{driver_id}}/location
Content-Type: application/json
Authorization: Bearer {{driver_token}}

{
  "latitude": "not_a_number",
  "longitude": true,
  "accuracy": "invalid"
}
```

### Тест 7: SQL Injection попытки

#### 7.1 SQL Injection в email
```
POST {{base_url_ride}}/passengers/register
Content-Type: application/json

{
  "email": "admin'; DROP TABLE users; --@example.com",
  "password": "password123",
  "first_name": "SQL",
  "last_name": "Injection"
}
```

#### 7.2 SQL Injection в ID параметрах
```
GET {{base_url_admin}}/admin/drivers/'; DROP TABLE drivers; --
```

### Тест 8: XSS попытки

#### 8.1 XSS в полях данных
```
POST {{base_url_ride}}/passengers/register
Content-Type: application/json

{
  "email": "test@example.com",
  "password": "password123",
  "first_name": "<script>alert('XSS')</script>",
  "last_name": "javascript:alert('XSS')"
}
```

### Тест 9: Buffer Overflow попытки

#### 9.1 Очень длинные строки
```
POST {{base_url_ride}}/passengers/register
Content-Type: application/json

{
  "email": "test@example.com",
  "password": "A".repeat(10000),
  "first_name": "B".repeat(10000),
  "last_name": "C".repeat(10000)
}
```

## Стресс-тестирование

### Тест 10: Высокая нагрузка

#### 10.1 Множественные регистрации (Runner)
Создайте Collection Runner с:
- Итерации: 100
- Задержка: 0ms
- Данные: CSV файл с различными email адресами

```csv
email,password,first_name,last_name
test1@example.com,password123,User1,Test1
test2@example.com,password123,User2,Test2
...
```

#### 10.2 Быстрые обновления местоположения
```
POST {{base_url_driver}}/drivers/{{driver_id}}/location
Content-Type: application/json
Authorization: Bearer {{driver_token}}

{
  "latitude": {{$randomLatitude}},
  "longitude": {{$randomLongitude}},
  "accuracy": {{$randomInt}}
}
```

**Запустить в Runner с:**
- Итерации: 1000
- Задержка: 10ms

### Тест 11: Одновременные операции

#### 11.1 Одновременное создание поездок
Запустите несколько копий:
```
POST {{base_url_ride}}/rides
Content-Type: application/json

{
  "passenger_id": "{{passenger_id}}",
  "pickup_location": {
    "latitude": {{$randomLatitude}},
    "longitude": {{$randomLongitude}},
    "address": "Random pickup {{$randomInt}}"
  },
  "destination": {
    "latitude": {{$randomLatitude}},
    "longitude": {{$randomLongitude}},
    "address": "Random destination {{$randomInt}}"
  },
  "vehicle_type": "ECONOMY"
}
```

## Тестирование безопасности

### Тест 12: Проверка аутентификации

#### 12.1 Доступ без токена
```
POST {{base_url_driver}}/drivers/{{driver_id}}/location
Content-Type: application/json

{
  "latitude": 43.22,
  "longitude": 76.85
}
```

**Ожидаемый результат:** `401 Unauthorized`

#### 12.2 Недействительный токен
```
POST {{base_url_driver}}/drivers/{{driver_id}}/location
Content-Type: application/json
Authorization: Bearer invalid_token_here

{
  "latitude": 43.22,
  "longitude": 76.85
}
```

#### 12.3 Истёкший токен
```
POST {{base_url_driver}}/drivers/{{driver_id}}/location
Content-Type: application/json
Authorization: Bearer eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.expired.token

{
  "latitude": 43.22,
  "longitude": 76.85
}
```

### Тест 13: Проверка авторизации

#### 13.1 Доступ к чужим данным
```
GET {{base_url_admin}}/admin/drivers/other_driver_id
Authorization: Bearer {{driver_token}}
```

#### 13.2 Попытка изменить чужие данные
```
POST {{base_url_driver}}/drivers/other_driver_id/location
Content-Type: application/json
Authorization: Bearer {{driver_token}}

{
  "latitude": 43.22,
  "longitude": 76.85
}
```

### Тест 14: Брутфорс атаки

#### 14.1 Подбор паролей (Runner)
```
POST {{base_url_driver}}/drivers/login
Content-Type: application/json

{
  "email": "{{test_email_driver}}",
  "password": "{{password}}"
}
```

**CSV файл с паролями:**
```csv
password
123456
password
admin
qwerty
12345
password123
admin123
root
test
...
```

**Настройка Runner:**
- Коллекция: Brute Force Test
- Итерации: 100+
- Данные: CSV файл с паролями
- Задержка: 100ms (чтобы не перегружать сервер)

## Тестирование производительности

### Тест 15: Время отклика

#### 15.1 Измерение времени отклика
Добавьте в Pre-request Script:
```javascript
pm.globals.set("start_time", new Date().getTime());
```

В Tests:
```javascript
const responseTime = new Date().getTime() - pm.globals.get("start_time");
console.log("Response time:", responseTime, "ms");

pm.test("Response time is less than 1000ms", function () {
    pm.expect(responseTime).to.be.below(1000);
});
```

#### 15.2 Тест пропускной способности
Запустите Collection Runner:
- Итерации: 10000
- Параллельность: 10
- Собирайте статистику по времени отклика

### Тест 16: Тестирование памяти

#### 16.1 Создание больших объектов
```
POST {{base_url_ride}}/rides
Content-Type: application/json

{
  "passenger_id": "{{passenger_id}}",
  "pickup_location": {
    "latitude": 43.238949,
    "longitude": 76.889709,
    "address": "Very long address with lots of details and information that might consume significant memory space when processed by the server. ".repeat(100)
  },
  "destination": {
    "latitude": 43.222015,
    "longitude": 76.851511,
    "address": "Another very long destination address with extensive details. ".repeat(100)
  },
  "vehicle_type": "ECONOMY",
  "additional_data": "Large data field. ".repeat(1000)
}
```

## Сценарии тестирования багов

### Сценарий 1: Race Condition

#### Шаги:
1. Создайте поездку
2. Одновременно отправьте запросы от двух водителей на принятие этой поездки
3. Проверьте, что только один водитель принял поездку

```
POST {{base_url_driver}}/drivers/{{driver_id}}/accept
Content-Type: application/json
Authorization: Bearer {{driver_token}}

{
  "ride_id": "{{ride_id}}",
  "estimated_arrival_minutes": 5
}
```

### Сценарий 2: Duplicate Prevention

#### Шаги:
1. Зарегистрируйте пассажира
2. Попробуйте зарегистрировать ещё одного с тем же email
3. Проверьте, что система предотвращает дубликаты

### Сценарий 3: Data Corruption

#### Шаги:
1. Создайте поездку
2. Отправьте некорректные данные для обновления
3. Проверьте, что исходные данные не повреждены

## Автоматизация и отчёты

### Настройка автоматических тестов

1. Экспортируйте коллекцию в JSON
2. Используйте Newman для автоматизации:

```bash
npm install -g newman
newman run RideHail_Tests.postman_collection.json \
  -e RideHail_Environment.postman_environment.json \
  --reporters html,json \
  --reporter-html-export results.html \
  --reporter-json-export results.json
```

### Мониторинг в реальном времени

Настройте Postman Monitor для:
- Проверки здоровья сервисов каждые 5 минут
- Тестирования критических API каждый час
- Уведомлений при сбоях

## Чек-лист для тестирования

### Функциональные тесты ✅
- [ ] Регистрация пассажиров
- [ ] Логин пассажиров
- [ ] Регистрация водителей
- [ ] Верификация водителей
- [ ] Логин водителей
- [ ] Создание поездок
- [ ] Принятие поездок
- [ ] Обновление местоположения
- [ ] Завершение поездок
- [ ] Админ панель

### Тесты безопасности ✅
- [ ] Аутентификация
- [ ] Авторизация
- [ ] SQL Injection
- [ ] XSS
- [ ] CSRF
- [ ] Брутфорс защита

### Тесты производительности ✅
- [ ] Время отклика
- [ ] Пропускная способность
- [ ] Нагрузочное тестирование
- [ ] Стресс-тестирование
- [ ] Утечки памяти

### Тесты на отказоустойчивость ✅
- [ ] Некорректные данные
- [ ] Сетевые сбои
- [ ] Превышение лимитов
- [ ] Race conditions
- [ ] Восстановление после сбоев

Этот документ покрывает все аспекты тестирования RideHail API и поможет выявить потенциальные проблемы до выхода в продакшн.

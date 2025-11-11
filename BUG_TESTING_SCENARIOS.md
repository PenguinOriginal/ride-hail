# Руководство по тестированию багов и панических состояний RideHail

## Содержание
1. [Введение](#введение)
2. [Типы багов для тестирования](#типы-багов-для-тестирования)
3. [Критические сценарии](#критические-сценарии)
4. [Panic-состояния](#panic-состояния)
5. [Сценарии нарушения целостности данных](#сценарии-нарушения-целостности-данных)
6. [Тестирование отказоустойчивости](#тестирование-отказоустойчивости)

## Введение

Это руководство содержит специфические тесты для выявления багов, панических состояний и критических уязвимостей в системе RideHail. Каждый тест разработан для проверки граничных случаев и потенциальных точек отказа.

⚠️ **ВНИМАНИЕ:** Некоторые тесты могут вызвать сбои в системе. Запускайте только в тестовой среде!

## Типы багов для тестирования

### 1. Memory Corruption Bugs

#### 1.1 Buffer Overflow в полях данных

**Тест: Переполнение буфера в email поле**
```
POST {{base_url_admin}}/admin/passengers/register
Content-Type: application/json

{
  "email": "{{$repeat('A', 10000)}}@example.com",
  "password": "password123",
  "first_name": "Test",
  "last_name": "User"
}
```

**Ожидаемое поведение:**
- Система должна вернуть `400 Bad Request`
- Никаких падений сервиса
- Корректная обработка ошибки

**Признаки бага:**
- Сервис падает с `500 Internal Server Error`
- Нет ответа от сервера
- Память сервера растёт

#### 1.2 Переполнение в JSON полях

**Тест: Огромный JSON payload**
```
POST {{base_url_ride}}/rides
Content-Type: application/json

{
  "passenger_id": "test-passenger",
  "pickup_location": {
    "latitude": 43.238949,
    "longitude": 76.889709,
    "address": "{{$repeat('Very long address ', 1000)}}"
  },
  "destination": {
    "latitude": 43.222015,
    "longitude": 76.851511,
    "address": "{{$repeat('Very long destination ', 1000)}}"
  },
  "vehicle_type": "ECONOMY",
  "notes": "{{$repeat('This is a very long note that should not cause buffer overflow ', 500)}}"
}
```

#### 1.3 Переполнение в координатах

**Тест: Экстремальные значения координат**
```
POST {{base_url_driver}}/drivers/{{driver_id}}/location
Content-Type: application/json
Authorization: Bearer {{driver_token}}

{
  "latitude": 999999999999999999999.999999999999,
  "longitude": -999999999999999999999.999999999999,
  "accuracy": 340282366920938463463374607431768211456.0
}
```

### 2. Race Condition Bugs

#### 2.1 Двойное принятие заказа

**Подготовка:**
1. Создайте поездку
2. Зарегистрируйте двух водителей
3. Получите их токены

**Тест: Одновременное принятие заказа**

Водитель 1:
```
POST {{base_url_driver}}/drivers/{{driver_id_1}}/accept
Content-Type: application/json
Authorization: Bearer {{driver_token_1}}

{
  "ride_id": "{{ride_id}}",
  "estimated_arrival_minutes": 5,
  "current_latitude": 43.240000,
  "current_longitude": 76.890000
}
```

Водитель 2 (запустить одновременно):
```
POST {{base_url_driver}}/drivers/{{driver_id_2}}/accept
Content-Type: application/json
Authorization: Bearer {{driver_token_2}}

{
  "ride_id": "{{ride_id}}",
  "estimated_arrival_minutes": 3,
  "current_latitude": 43.241000,
  "current_longitude": 76.891000
}
```

**Проверка целостности:**
```
GET {{base_url_ride}}/rides/{{ride_id}}
```

**Признаки бага:**
- Оба водителя получили успешный ответ
- Поездка назначена двум водителям
- Inconsistent state в базе данных

#### 2.2 Одновременная регистрация с одинаковым email

**Тест: Параллельная регистрация**

Запрос 1:
```
POST {{base_url_admin}}/admin/passengers/register
Content-Type: application/json

{
  "email": "race.condition@example.com",
  "password": "password123",
  "first_name": "User1",
  "last_name": "Test1"
}
```

Запрос 2 (одновременно):
```
POST {{base_url_admin}}/admin/passengers/register
Content-Type: application/json

{
  "email": "race.condition@example.com",
  "password": "password456",
  "first_name": "User2",
  "last_name": "Test2"
}
```

#### 2.3 Одновременное обновление статуса водителя

**Тест: Конфликтующие статусы**

Запрос 1:
```
POST {{base_url_driver}}/drivers/{{driver_id}}/status
Content-Type: application/json
Authorization: Bearer {{driver_token}}

{
  "status": "AVAILABLE"
}
```

Запрос 2 (одновременно):
```
POST {{base_url_driver}}/drivers/{{driver_id}}/status
Content-Type: application/json
Authorization: Bearer {{driver_token}}

{
  "status": "OFFLINE"
}
```

### 3. Deadlock Detection

#### 3.1 Циклическая зависимость в базе данных

**Тест: Массовые одновременные операции**

Создайте 10 одновременных запросов:
```
POST {{base_url_ride}}/rides
Content-Type: application/json

{
  "passenger_id": "passenger-{{$randomInt}}",
  "pickup_location": {
    "latitude": 43.238949,
    "longitude": 76.889709
  },
  "destination": {
    "latitude": 43.222015,
    "longitude": 76.851511
  },
  "vehicle_type": "ECONOMY"
}
```

**Мониторинг deadlock:**
- Время отклика увеличивается
- Запросы висят без ответа
- Database locks в логах

### 4. Null Pointer и Panic Bugs

#### 4.1 Null значения в обязательных полях

**Тест: Null в critical полях**
```
POST {{base_url_ride}}/rides
Content-Type: application/json

{
  "passenger_id": null,
  "pickup_location": null,
  "destination": null,
  "vehicle_type": null
}
```

#### 4.2 Отсутствующие поля в JSON

**Тест: Пропущенные обязательные поля**
```
POST {{base_url_driver}}/drivers/{{driver_id}}/accept
Content-Type: application/json
Authorization: Bearer {{driver_token}}

{
  "estimated_arrival_minutes": 5
  // ride_id намеренно пропущен
}
```

#### 4.3 Некорректный тип данных

**Тест: String вместо числа**
```
POST {{base_url_driver}}/drivers/{{driver_id}}/location
Content-Type: application/json
Authorization: Bearer {{driver_token}}

{
  "latitude": "not_a_number",
  "longitude": "also_not_a_number",
  "accuracy": "invalid_accuracy"
}
```

#### 4.4 Массив вместо объекта

**Тест: Неправильная структура данных**
```
POST {{base_url_ride}}/rides
Content-Type: application/json

{
  "passenger_id": "test",
  "pickup_location": [43.238949, 76.889709],
  "destination": "string_instead_of_object",
  "vehicle_type": 123
}
```

## Критические сценарии

### 5. Authentication Bypass

#### 5.1 JWT Token Manipulation

**Тест: Модифицированный токен**
```
POST {{base_url_driver}}/drivers/{{driver_id}}/location
Content-Type: application/json
Authorization: Bearer eyJhbGciOiJub25lIn0.eyJ1c2VyX2lkIjoiYWRtaW4ifQ.

{
  "latitude": 43.22,
  "longitude": 76.85
}
```

#### 5.2 Header Injection

**Тест: Инъекция в Authorization header**
```
POST {{base_url_driver}}/drivers/{{driver_id}}/location
Content-Type: application/json
Authorization: Bearer {{driver_token}}; admin=true

{
  "latitude": 43.22,
  "longitude": 76.85
}
```

#### 5.3 SQL Injection в параметрах URL

**Тест: SQL injection в driver_id**
```
GET {{base_url_admin}}/admin/drivers/1'; DROP TABLE drivers; --
```

#### 5.4 Path Traversal

**Тест: Directory traversal**
```
GET {{base_url_admin}}/admin/drivers/../../../etc/passwd
```

### 6. Business Logic Bugs

#### 6.1 Отрицательные цены

**Тест: Негативная стоимость поездки**
```
POST {{base_url_driver}}/drivers/{{driver_id}}/complete
Content-Type: application/json
Authorization: Bearer {{driver_token}}

{
  "ride_id": "{{ride_id}}",
  "final_fare": -1000.50
}
```

#### 6.2 Невалидные координаты

**Тест: Координаты за пределами Земли**
```
POST {{base_url_ride}}/rides
Content-Type: application/json

{
  "passenger_id": "{{passenger_id}}",
  "pickup_location": {
    "latitude": 91.0,
    "longitude": 181.0
  },
  "destination": {
    "latitude": -91.0,
    "longitude": -181.0
  },
  "vehicle_type": "ECONOMY"
}
```

#### 6.3 Времена из будущего

**Тест: Timestamps в будущем**
```
POST {{base_url_driver}}/drivers/{{driver_id}}/complete
Content-Type: application/json
Authorization: Bearer {{driver_token}}

{
  "ride_id": "{{ride_id}}",
  "completed_at": "2025-12-31T23:59:59Z",
  "final_fare": 1500.00
}
```

## Panic-состояния

### 7. Memory Exhaustion

#### 7.1 Бесконечный цикл через рекурсивные данные

**Тест: Циклические ссылки в JSON**
```javascript
// Pre-request Script
const circularObj = {};
circularObj.self = circularObj;

pm.environment.set("circular_data", JSON.stringify(circularObj));
```

```
POST {{base_url_ride}}/rides
Content-Type: application/json

{{circular_data}}
```

#### 7.2 Массивы огромного размера

**Тест: Гигантский массив**
```
POST {{base_url_ride}}/rides
Content-Type: application/json

{
  "passenger_id": "test",
  "pickup_location": {
    "latitude": 43.238949,
    "longitude": 76.889709
  },
  "destination": {
    "latitude": 43.222015,
    "longitude": 76.851511
  },
  "vehicle_type": "ECONOMY",
  "waypoints": [{{$repeat('{"lat": 43.22, "lng": 76.85},', 10000)}}]
}
```

#### 7.3 Глубоко вложенные объекты

**Тест: Глубокая вложенность**
```javascript
// Pre-request Script
let deepObject = {};
let current = deepObject;

for (let i = 0; i < 1000; i++) {
    current.nested = {};
    current = current.nested;
}

pm.environment.set("deep_object", JSON.stringify(deepObject));
```

### 8. Resource Exhaustion

#### 8.1 Исчерпание соединений к БД

**Тест: Множество долгих запросов**

Создайте 1000 одновременных запросов:
```
GET {{base_url_admin}}/admin/drivers
```

Используйте Collection Runner:
- Iterations: 1000
- Delay: 0ms
- Parallel: 100

#### 8.2 Исчерпание файловых дескрипторов

**Тест: Множество WebSocket соединений**

Создайте HTML файл для тестирования:
```html
<!DOCTYPE html>
<html>
<head>
    <title>WebSocket Stress Test</title>
</head>
<body>
    <script>
        for (let i = 0; i < 10000; i++) {
            const ws = new WebSocket('ws://localhost:8080/ws/drivers');
            ws.onopen = () => console.log(`Connection ${i} opened`);
            ws.onerror = (error) => console.log(`Connection ${i} error:`, error);
        }
    </script>
</body>
</html>
```

### 9. Denial of Service (DoS)

#### 9.1 ReDoS через регулярные выражения

**Тест: Exponential regex complexity**
```
POST {{base_url_ride}}/passengers/register
Content-Type: application/json

{
  "email": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaX@example.com",
  "password": "password123",
  "first_name": "Test",
  "last_name": "User"
}
```

#### 9.2 Compression bomb

**Тест: Gzip bomb**
```javascript
// Pre-request Script
const largString = 'A'.repeat(1000000);
pm.environment.set("large_data", largString);
```

```
POST {{base_url_ride}}/rides
Content-Type: application/json
Content-Encoding: gzip

{
  "passenger_id": "test",
  "notes": "{{large_data}}"
}
```

## Тестирование отказоустойчивости

### 10. Fault Injection

#### 10.1 Сетевые сбои

**Тест: Имитация медленной сети**

В Pre-request Script:
```javascript
setTimeout(() => {
    // Delayed execution
}, 30000); // 30 second delay
```

#### 10.2 Частичная недоступность сервиса

**Тест: Один сервис недоступен**

1. Остановите один из сервисов:
```bash
docker stop ridehail_driver_service
```

2. Попробуйте создать поездку:
```
POST {{base_url_ride}}/rides
Content-Type: application/json

{
  "passenger_id": "{{passenger_id}}",
  "pickup_location": {
    "latitude": 43.238949,
    "longitude": 76.889709
  },
  "destination": {
    "latitude": 43.222015,
    "longitude": 76.851511
  },
  "vehicle_type": "ECONOMY"
}
```

#### 10.3 База данных недоступна

**Тест: DB connection failure**

1. Остановите PostgreSQL:
```bash
docker stop ridehail_postgres
```

2. Выполните любой запрос к API

### 11. Data Corruption Tests

#### 11.1 Inconsistent state recovery

**Тест: Прерывание транзакции**

1. Начните создание поездки
2. Во время обработки перезапустите сервис:
```bash
docker restart ridehail_ride_service
```
3. Проверьте состояние данных

#### 11.2 Concurrent modifications

**Тест: Одновременное изменение**

1. Получите данные водителя:
```
GET {{base_url_admin}}/admin/drivers/{{driver_id}}
```

2. Измените статус через два разных API:

Через admin:
```
POST {{base_url_admin}}/admin/drivers/{{driver_id}}/verify
```

Через driver service одновременно:
```
POST {{base_url_driver}}/drivers/{{driver_id}}/status
Content-Type: application/json
Authorization: Bearer {{driver_token}}

{
  "status": "OFFLINE"
}
```

## Мониторинг и диагностика

### Индикаторы проблем

**Серверные логи для поиска:**
- `panic:` - Go panic
- `FATAL` - критические ошибки
- `deadlock detected` - deadlock в БД
- `out of memory` - нехватка памяти
- `connection refused` - проблемы с соединениями

**Метрики для мониторинга:**
- Время отклика API
- Использование памяти
- CPU загрузка
- Количество открытых соединений
- Ошибки в логах

**Docker команды для диагностики:**
```bash
# Проверка логов
docker logs ridehail_ride_service --tail 100

# Использование ресурсов
docker stats

# Проверка контейнеров
docker ps -a
```

### Автоматизация тестирования багов

Создайте отдельную коллекцию в Postman для тестирования багов:

1. **Bug Detection Collection**
   - Все тесты из этого руководства
   - Автоматические проверки ответов
   - Сбор метрик производительности

2. **Newman automation:**
```bash
newman run Bug_Tests.postman_collection.json \
  -e RideHail_Environment.postman_environment.json \
  --timeout-request 60000 \
  --reporters cli,json \
  --reporter-json-export bug_test_results.json
```

3. **Continuous monitoring:**
```bash
# Запуск каждый час
cron: 0 * * * * /path/to/newman run Bug_Tests.postman_collection.json
```

Это руководство поможет выявить критические баги и уязвимости до выхода системы в продакшн.

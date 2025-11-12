# RideHail - Полное руководство по тестированию

## 🎉 НОВОЕ: Автоматические интеграционные тесты!

**Быстрый старт тестирования:**
```powershell
# 1. Запустить сервисы
docker-compose up -d

# 2. Подождать 30 секунд
Start-Sleep -Seconds 30

# 3. Запустить тесты
.\run_integration_tests.ps1
```

**Результат:** `✅ ALL TESTS PASSED! 🎉`

📖 **Полная документация:**
- [FINAL_LAUNCH_GUIDE.md](FINAL_LAUNCH_GUIDE.md) - 🚀 Финальный гайд по запуску (НАЧНИТЕ ЗДЕСЬ!)
- [INTEGRATION_TESTS_README.md](INTEGRATION_TESTS_README.md) - Детальное руководство по тестам
- [QUICK_TEST_GUIDE.md](QUICK_TEST_GUIDE.md) - Быстрый старт за 2 минуты
- [CODE_AUDIT_REPORT.md](CODE_AUDIT_REPORT.md) - Отчет об аудите кода

**11 автоматических тестов покрывают:**
- ✅ Регистрацию и логин водителей/пассажиров
- ✅ Верификацию водителей
- ✅ Управление статусом и геолокацией
- ✅ Создание поездок
- ✅ Валидацию и безопасность
- ✅ Работу с несколькими пользователями
- ✅ Конкурентные запросы

---

## Обзор проекта

RideHail - это микросервисная система для заказа поездок, состоящая из трех основных сервисов:
- **Admin Service** (порт 3004) - административная панель
- **Driver Service** (порт 3001) - управление водителями  
- **Ride Service** (порт 3000) - управление поездками и пассажирами

## Быстрый старт

### 1. Запуск всех сервисов
```bash
# Клонирование и запуск
git clone <repository>
cd ride-hail
docker-compose up -d

# Проверка статуса
docker ps
```

### 2. Быстрая проверка
```bash
# Запуск полного тестирования (Linux/macOS)
chmod +x test-full-project.sh
./test-full-project.sh

# Проверка здоровья сервисов
curl http://localhost:3000/health  # Ride Service
curl http://localhost:3001/health  # Driver Service  
curl http://localhost:3004/health  # Admin Service
```

## Архитектура API

### Ride Service (3000)
- `POST /passengers/register` - регистрация пассажира
- `POST /passengers/login` - логин пассажира
- `POST /rides` - создание поездки
- `GET /rides/{id}` - статус поездки
- `POST /rides/{id}/cancel` - отмена поездки

### Driver Service (3001) 
- `POST /drivers/login` - логин водителя
- `POST /drivers/{id}/online` - выход онлайн
- `POST /drivers/{id}/offline` - выход офлайн
- `POST /drivers/{id}/location` - обновление местоположения
- `POST /drivers/{id}/status` - обновление статуса
- `POST /drivers/{id}/accept` - принятие заказа
- `POST /drivers/{id}/decline` - отклонение заказа
- `POST /drivers/{id}/start` - начало поездки
- `POST /drivers/{id}/complete` - завершение поездки

### Admin Service (3004)
- `POST /admin/drivers/register` - регистрация водителя
- `POST /admin/drivers/{id}/verify` - верификация водителя
- `GET /admin/drivers` - список всех водителей
- `GET /admin/drivers/{id}` - данные водителя
- `GET /admin/overview` - общая статистика
- `GET /admin/rides/active` - активные поездки

## Тестирование

### 🚀 Автоматические интеграционные тесты (Рекомендуется!)

**Быстрый старт:**
```powershell
# Windows
.\run_integration_tests.ps1

# Linux/macOS
./run_integration_tests.sh
```

**Что тестируется:**
- ✅ Регистрация и логин водителей
- ✅ Регистрация и логин пассажиров  
- ✅ Верификация водителей
- ✅ Статус водителя (онлайн/офлайн)
- ✅ Обновление геолокации
- ✅ Создание поездок
- ✅ Валидация данных
- ✅ Авторизация и безопасность
- ✅ Работа с несколькими водителями
- ✅ Конкурентные запросы

**Доступные тесты:**
```powershell
# Показать все доступные тесты
.\run_integration_tests.ps1 list

# Запустить конкретный тест
.\run_integration_tests.ps1 TestCompleteRideFlow
.\run_integration_tests.ps1 TestMultipleDriversOnline
.\run_integration_tests.ps1 TestConcurrentRideRequests
```

📖 **Полная документация:**
- [INTEGRATION_TESTS_README.md](INTEGRATION_TESTS_README.md) - Детальное руководство по тестам
- [QUICK_TEST_GUIDE.md](QUICK_TEST_GUIDE.md) - Быстрый старт

---

### Автоматическое тестирование (Legacy Bash)

#### Bash скрипт (рекомендуется)
```bash
./test-full-project.sh
```

Этот скрипт проверяет:
- ✅ Здоровье всех сервисов
- ✅ Регистрацию и логин пассажиров
- ✅ Регистрацию и верификацию водителей
- ✅ Создание и управление поездками
- ✅ Принятие заказов водителями
- ✅ Административную панель
- ✅ Тестирование ошибок и краевых случаев
- ✅ Нагрузочное тестирование

### Ручное тестирование в Postman

#### Настройка среды
Создайте Environment в Postman:
```json
{
  "base_url_admin": "http://localhost:3004",
  "base_url_driver": "http://localhost:3001",
  "base_url_ride": "http://localhost:3000",
  "driver_token": "",
  "passenger_token": "",
  "driver_id": "",
  "passenger_id": "",
  "ride_id": ""
}
```

#### Полный пример тестирования:

1. **Регистрация пассажира:**
```http
POST {{base_url_ride}}/passengers/register
Content-Type: application/json

{
  "email": "test.passenger@example.com",
  "password": "password123", 
  "first_name": "Test",
  "last_name": "Passenger",
  "phone": "+7700123456"
}
```

2. **Логин пассажира:**
```http
POST {{base_url_ride}}/passengers/login
Content-Type: application/json

{
  "email": "test.passenger@example.com",
  "password": "password123"
}
```

3. **Регистрация водителя (через админа):**
```http
POST {{base_url_admin}}/admin/drivers/register
Content-Type: application/json

{
  "email": "test.driver@example.com",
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
}
```

4. **Верификация водителя:**
```http
POST {{base_url_admin}}/admin/drivers/{{driver_id}}/verify
```

5. **Логин водителя:**
```http
POST {{base_url_driver}}/drivers/login
Content-Type: application/json

{
  "email": "test.driver@example.com",
  "password": "password123"
}
```

6. **Водитель выходит онлайн:**
```http
POST {{base_url_driver}}/drivers/{{driver_id}}/online
Content-Type: application/json
Authorization: Bearer {{driver_token}}

{
  "latitude": 43.238949,
  "longitude": 76.889709
}
```

7. **Создание поездки:**
```http
POST {{base_url_ride}}/rides
Content-Type: application/json

{
  "passenger_id": "{{passenger_id}}",
  "pickup_location": {
    "latitude": 43.238949,
    "longitude": 76.889709,
    "address": "Almaty Central Park"
  },
  "destination": {
    "latitude": 43.222015,
    "longitude": 76.851511,
    "address": "Kok-Tobe Hill"
  },
  "vehicle_type": "ECONOMY",
  "payment_method": "CARD"
}
```

8. **Принятие заказа водителем:**
```http
POST {{base_url_driver}}/drivers/{{driver_id}}/accept
Content-Type: application/json
Authorization: Bearer {{driver_token}}

{
  "ride_id": "{{ride_id}}",
  "estimated_arrival_minutes": 5,
  "current_latitude": 43.240000,
  "current_longitude": 76.890000
}
```

9. **Начало поездки:**
```http
POST {{base_url_driver}}/drivers/{{driver_id}}/start
Content-Type: application/json
Authorization: Bearer {{driver_token}}

{
  "ride_id": "{{ride_id}}"
}
```

10. **Завершение поездки:**
```http
POST {{base_url_driver}}/drivers/{{driver_id}}/complete
Content-Type: application/json
Authorization: Bearer {{driver_token}}

{
  "ride_id": "{{ride_id}}",
  "final_fare": 1500.0
}
```

## Документация по тестированию

### 📋 Основные руководства:
1. **[POSTMAN_COMPLETE_TESTING_GUIDE.md](POSTMAN_COMPLETE_TESTING_GUIDE.md)** - Полное руководство по тестированию в Postman
2. **[BUG_TESTING_SCENARIOS.md](BUG_TESTING_SCENARIOS.md)** - Тестирование багов и панических состояний
3. **[POSTMAN_TESTING_GUIDE.md](POSTMAN_TESTING_GUIDE.md)** - Базовое руководство по Postman

### 🧪 Типы тестирования:
- **Функциональное тестирование** - проверка основного функционала
- **Тестирование безопасности** - аутентификация, авторизация, инъекции
- **Нагрузочное тестирование** - проверка под нагрузкой
- **Тестирование багов** - поиск критических ошибок
- **Тестирование отказоустойчивости** - работа в условиях сбоев

## Типичные проблемы и решения

### Проблема: Сервис не отвечает
```bash
# Проверка статуса контейнеров
docker ps

# Перезапуск сервисов
docker-compose down
docker-compose up -d

# Просмотр логов
docker logs ridehail_ride_service
docker logs ridehail_driver_service  
docker logs ridehail_admin_service
```

### Проблема: Ошибки в базе данных
```bash
# Подключение к БД для диагностики
docker exec -it ridehail_postgres psql -U ridehail_user -d ridehail_db

# Проверка таблиц
\dt

# Проверка данных
SELECT COUNT(*) FROM drivers;
SELECT COUNT(*) FROM rides;
```

### Проблема: 401 Unauthorized
- Проверьте правильность токена в заголовке Authorization
- Убедитесь, что водитель верифицирован через админку
- Токен имеет срок действия (24 часа)

### Проблема: 500 Internal Server Error
- Проверьте логи сервиса: `docker logs <container_name>`
- Убедитесь, что все обязательные поля переданы
- Проверьте формат JSON данных

## Мониторинг и метрики

### Healthcheck endpoints:
- `GET http://localhost:3000/health` - Ride Service
- `GET http://localhost:3001/health` - Driver Service
- `GET http://localhost:3004/health` - Admin Service

### RabbitMQ Management:
- URL: http://localhost:15672
- Login: guest / guest

### PostgreSQL:
- Host: localhost:5432
- Database: ridehail_db
- User: ridehail_user
- Password: ridehail_pass

## Разработка и отладка

### Структура проекта:
```
ride-hail/
├── cmd/                    # Entry points для сервисов
├── internal/              # Внутренние пакеты
│   ├── admin-service/     # Админ сервис
│   ├── driver-service/    # Драйвер сервис  
│   ├── ride-service/      # Райд сервис
│   ├── auth/             # Аутентификация
│   ├── models/           # Модели данных
│   └── database/         # Работа с БД
├── migrations/           # SQL миграции
├── docker-compose.yaml  # Конфигурация Docker
└── tests/               # Тесты
```

### Полезные команды:
```bash
# Сборка сервисов
go build -o admin-service ./cmd/admin-service
go build -o driver-service ./cmd/driver-service  
go build -o ride-service ./cmd/ride-service

# Запуск в dev режиме
go run ./cmd/ride-service/main.go

# Тестирование
go test ./...

# Форматирование кода
go fmt ./...
```

## Безопасность

### Аутентификация:
- JWT токены для водителей
- Простые токены для пассажиров (в демо версии)
- Автоматическая верификация водителей

### Авторизация:
- Водители могут управлять только своими данными
- Админы имеют полный доступ
- Пассажиры могут создавать и отменять поездки

### Защита от атак:
- Валидация входных данных
- Rate limiting на обновление локации
- CORS настройки
- Защита от SQL инъекций

## Заключение

Система RideHail предоставляет полнофункциональный API для управления поездками. Используйте предоставленные скрипты и руководства для комплексного тестирования всех возможностей системы.

### Следующие шаги:
1. Запустите `./test-full-project.sh` для быстрой проверки
2. Импортируйте коллекции в Postman для детального тестирования  
3. Изучите документы по тестированию багов для продвинутой проверки
4. Настройте мониторинг для production среды

**Удачного тестирования! 🚗💨**

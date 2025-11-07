# Driver Service - TODO Plan (Техническое задание)

## Обзор
Рефакторинг Driver Service согласно требованиям проекта. Удаление лишнего функционала (auth/verification) и доработка основных возможностей.




## 2. ДОРАБОТКА ОСНОВНОГО ФУНКЦИОНАЛА

### 2.1 WebSocket Enhancement
- [ ] Реализовать обработку сообщений `ride_offer` (предложение поездки водителю)
- [ ] Реализовать отправку `ride_response` (ответ водителя - accept/decline)
- [ ] Реализовать `location_update` (обновление геолокации в реальном времени)
- [ ] Добавить обработку ошибок и переподключения
- [ ] Добавить логирование WebSocket событий

### 2.2 RabbitMQ Integration
- [ ] Создать Consumer для `ride.request.drivers` (получение запросов на поездки)
- [ ] Создать Publisher для `driver.response.accept` (водитель принял)
- [ ] Создать Publisher для `driver.response.decline` (водитель отклонил)
- [ ] Создать Consumer для `location_fanout` (обновления локации)
- [ ] Настроить connection management и reconnection
- [ ] Добавить обработку ошибок RabbitMQ

### 2.3 Driver Matching Algorithm
- [ ] Реализовать поиск ближайших водителей (PostGIS запросы)
- [ ] Добавить фильтрацию по статусу водителя (available)
- [ ] Реализовать timeout для ответов водителей (30-60 сек)
- [ ] Добавить fallback на расширенный радиус поиска
- [ ] Логирование процесса матчинга

### 2.4 Database Operations
- [ ] Оптимизировать запросы геолокации (индексы PostGIS)
- [ ] Добавить bulk update для статусов водителей
- [ ] Реализовать cleanup старых локаций
- [ ] Добавить миграции для новых полей (если нужны)

## 3. API ENDPOINTS (Финальный список)

### 3.1 Обязательные endpoints
- [ ] `GET /api/v1/driver` - получить информацию о водителе
- [ ] `PUT /api/v1/driver/location` - обновить геолокацию
- [ ] `PUT /api/v1/driver/status` - обновить статус (available/busy/offline)

### 3.2 WebSocket endpoint
- [ ] `WS /ws` - WebSocket соединение для реального времени

## 4. MIDDLEWARE & SECURITY



### 4.2 CORS & Rate Limiting
- [ ] Настроить CORS для WebSocket и API
- [ ] Добавить rate limiting для API endpoints
- [ ] Настроить security headers


### Этап 1 (Критически важно)
1. Очистка кода от auth/verification функций
2. Базовая JWT проверка  
3. Основные API endpoints

### Этап 2 (Высокий приоритет)
1. WebSocket для реального времени
2. RabbitMQ integration
3. Driver matching algorithm

### Этап 3 (Средний приоритет)  
1. Оптимизация БД
2. Monitoring и метрики
3. Расширенные тесты

### Этап 4 (Низкий приоритет)
1. Documentation
2. Performance optimization
3. Advanced features

## ВАЖНЫЕ ЗАМЕЧАНИЯ
- НЕ реализовывать функции Ride Service
- НЕ добавлять регистрацию/авторизацию водителей
- Фокус только на Driver Service функционал
- JWT токены приходят извне (от Auth Service)
- Интеграция через RabbitMQ с другими сервисами

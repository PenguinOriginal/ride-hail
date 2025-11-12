#!/bin/bash

# ==============================================================================
# RIDE-HAIL SYSTEM - ПОЛНЫЙ АВТОМАТИЧЕСКИЙ ТЕСТ
# ==============================================================================
# Проверяет все критические компоненты системы:
# 1. Инфраструктура (PostgreSQL, RabbitMQ)
# 2. Все 3 микросервиса (Health checks)
# 3. Admin Service (создание пользователей)
# 4. Driver Service (lifecycle, PostGIS matching)
# 5. Ride Service (создание поездки, RabbitMQ flow)
# 6. WebSocket connections
# 7. End-to-End ride flow
# ==============================================================================

set -e  # Exit on error

# Цвета для вывода
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

# Счетчики
TESTS_PASSED=0
TESTS_FAILED=0
TESTS_TOTAL=0

# Функции для вывода
print_header() {
    echo ""
    echo -e "${BLUE}========================================${NC}"
    echo -e "${BLUE}$1${NC}"
    echo -e "${BLUE}========================================${NC}"
}

print_step() {
    echo -e "${YELLOW}[STEP $1]${NC} $2"
}

print_success() {
    echo -e "${GREEN}✓${NC} $1"
    ((TESTS_PASSED++))
    ((TESTS_TOTAL++))
}

print_error() {
    echo -e "${RED}✗${NC} $1"
    ((TESTS_FAILED++))
    ((TESTS_TOTAL++))
}

print_info() {
    echo -e "${BLUE}ℹ${NC} $1"
}

# Проверка доступности команды
check_command() {
    if ! command -v $1 &> /dev/null; then
        print_error "Команда '$1' не найдена. Установите её для продолжения."
        exit 1
    fi
}

# Генерация UUID
generate_uuid() {
    if command -v uuidgen &> /dev/null; then
        uuidgen | tr '[:upper:]' '[:lower:]'
    else
        cat /proc/sys/kernel/random/uuid
    fi
}

# Генерация JWT токена (упрощенная версия для тестов)
generate_test_jwt() {
    local user_id=$1
    local driver_id=$2
    local role=$3
    local email=$4
    
    # Создаем payload
    local header='{"alg":"HS256","typ":"JWT"}'
    local payload="{\"user_id\":\"$user_id\",\"driver_id\":\"$driver_id\",\"role\":\"$role\",\"email\":\"$email\",\"exp\":$(($(date +%s) + 86400)),\"iat\":$(date +%s)}"
    
    # Base64 encode
    local header_b64=$(echo -n "$header" | base64 | tr -d '=' | tr '+/' '-_')
    local payload_b64=$(echo -n "$payload" | base64 | tr -d '=' | tr '+/' '-_')
    
    # Создаем signature (упрощенно, для реального использования нужен HMAC-SHA256)
    local signature=$(echo -n "${header_b64}.${payload_b64}" | openssl dgst -sha256 -hmac "your-secret-key-change-in-production" -binary | base64 | tr -d '=' | tr '+/' '-_')
    
    echo "${header_b64}.${payload_b64}.${signature}"
}

# Проверка HTTP статуса
check_http_status() {
    local url=$1
    local expected_status=$2
    local description=$3
    
    local status=$(curl -s -o /dev/null -w "%{http_code}" "$url")
    
    if [ "$status" = "$expected_status" ]; then
        print_success "$description (HTTP $status)"
        return 0
    else
        print_error "$description (Expected: $expected_status, Got: $status)"
        return 1
    fi
}

# Проверка JSON response
check_json_field() {
    local response=$1
    local field=$2
    local description=$3
    
    if echo "$response" | jq -e ".$field" > /dev/null 2>&1; then
        print_success "$description"
        return 0
    else
        print_error "$description (field '$field' not found)"
        return 1
    fi
}

# ==============================================================================
# ОСНОВНЫЕ ТЕСТЫ
# ==============================================================================

print_header "RIDE-HAIL SYSTEM - AUTOMATED TESTING"

# Проверка необходимых команд
print_step "0" "Проверка необходимых утилит"
check_command curl
check_command jq
check_command docker
print_success "Все необходимые утилиты установлены"

# ==============================================================================
# БЛОК 1: ИНФРАСТРУКТУРА
# ==============================================================================
print_header "БЛОК 1: ИНФРАСТРУКТУРА"

print_step "1.1" "Проверка PostgreSQL"
if docker exec ridehail_postgres pg_isready -U ridehail_user > /dev/null 2>&1; then
    print_success "PostgreSQL доступен"
else
    print_error "PostgreSQL недоступен"
    exit 1
fi

print_step "1.2" "Проверка PostGIS extension"
POSTGIS_VERSION=$(docker exec ridehail_postgres psql -U ridehail_user -d ridehail_db -tAc "SELECT PostGIS_Version();" 2>/dev/null)
if [ -n "$POSTGIS_VERSION" ]; then
    print_success "PostGIS установлен ($POSTGIS_VERSION)"
else
    print_error "PostGIS не установлен"
    exit 1
fi

print_step "1.3" "Проверка RabbitMQ"
RABBITMQ_STATUS=$(curl -s -u guest:guest http://localhost:15672/api/overview | jq -r '.rabbitmq_version' 2>/dev/null)
if [ -n "$RABBITMQ_STATUS" ] && [ "$RABBITMQ_STATUS" != "null" ]; then
    print_success "RabbitMQ доступен (версия $RABBITMQ_STATUS)"
else
    print_error "RabbitMQ недоступен"
    exit 1
fi

print_step "1.4" "Проверка RabbitMQ Exchanges"
EXCHANGES=$(curl -s -u guest:guest http://localhost:15672/api/exchanges | jq -r '.[].name' 2>/dev/null)
for exchange in "ride_topic" "driver_topic" "location_fanout"; do
    if echo "$EXCHANGES" | grep -q "^${exchange}$"; then
        print_success "Exchange '$exchange' существует"
    else
        print_error "Exchange '$exchange' НЕ НАЙДЕН!"
    fi
done

print_step "1.5" "Проверка RabbitMQ Queues"
QUEUES=$(curl -s -u guest:guest http://localhost:15672/api/queues | jq -r '.[].name' 2>/dev/null)
for queue in "driver_matching" "driver_responses" "location_updates_ride"; do
    if echo "$QUEUES" | grep -q "^${queue}$"; then
        print_success "Queue '$queue' существует"
    else
        print_error "Queue '$queue' НЕ НАЙДЕНА! (КРИТИЧЕСКАЯ ОШИБКА)"
    fi
done

# ==============================================================================
# БЛОК 2: HEALTH CHECKS МИКРОСЕРВИСОВ
# ==============================================================================
print_header "БЛОК 2: HEALTH CHECKS МИКРОСЕРВИСОВ"

print_step "2.1" "Ride Service (:3000)"
check_http_status "http://localhost:3000/health" "200" "Ride Service health check"

print_step "2.2" "Driver Service (:3001)"
check_http_status "http://localhost:3001/health" "200" "Driver Service health check"

print_step "2.3" "Admin Service (:3004)"
check_http_status "http://localhost:3004/health" "200" "Admin Service health check"

# ==============================================================================
# БЛОК 3: СОЗДАНИЕ ТЕСТОВЫХ ДАННЫХ
# ==============================================================================
print_header "БЛОК 3: СОЗДАНИЕ ТЕСТОВЫХ ДАННЫХ"

# Генерация UUID для тестов
ADMIN_ID=$(generate_uuid)
PASSENGER_ID=$(generate_uuid)
DRIVER_ID=$(generate_uuid)

print_info "Admin ID: $ADMIN_ID"
print_info "Passenger ID: $PASSENGER_ID"
print_info "Driver ID: $DRIVER_ID"

# Генерация JWT токенов
ADMIN_TOKEN=$(generate_test_jwt "$ADMIN_ID" "" "ADMIN" "admin@test.com")
PASSENGER_TOKEN=$(generate_test_jwt "$PASSENGER_ID" "" "PASSENGER" "passenger@test.com")
DRIVER_TOKEN=$(generate_test_jwt "$DRIVER_ID" "$DRIVER_ID" "DRIVER" "driver@test.com")

print_success "JWT токены сгенерированы"

# ==============================================================================
# БЛОК 4: ADMIN SERVICE TESTS
# ==============================================================================
print_header "БЛОК 4: ADMIN SERVICE - СОЗДАНИЕ ПОЛЬЗОВАТЕЛЕЙ"

print_step "4.1" "Создание пассажира через Admin API"
PASSENGER_RESPONSE=$(curl -s -X POST http://localhost:3004/admin/passengers/register \
  -H "Content-Type: application/json" \
  -d "{
    \"email\": \"passenger_$(date +%s)@test.com\",
    \"password\": \"test123456\",
    \"first_name\": \"Test\",
    \"last_name\": \"Passenger\",
    \"phone\": \"+77001234567\"
  }")

if echo "$PASSENGER_RESPONSE" | jq -e '.passenger_id' > /dev/null 2>&1; then
    REAL_PASSENGER_ID=$(echo "$PASSENGER_RESPONSE" | jq -r '.passenger_id')
    print_success "Пассажир создан (ID: ${REAL_PASSENGER_ID:0:8}...)"
else
    print_error "Ошибка создания пассажира: $PASSENGER_RESPONSE"
fi

print_step "4.2" "Создание водителя через Admin API"
DRIVER_RESPONSE=$(curl -s -X POST http://localhost:3004/admin/drivers/register \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -H "Content-Type: application/json" \
  -d "{
    \"email\": \"driver_$(date +%s)@test.com\",
    \"password\": \"test123456\",
    \"license_number\": \"TEST-$(date +%s)\",
    \"vehicle_type\": \"ECONOMY\",
    \"vehicle_attrs\": {
      \"vehicle_make\": \"Toyota\",
      \"vehicle_model\": \"Camry\",
      \"vehicle_color\": \"Black\",
      \"vehicle_plate\": \"TEST123\",
      \"vehicle_year\": 2023
    }
  }")

if echo "$DRIVER_RESPONSE" | jq -e '.driver_id' > /dev/null 2>&1; then
    REAL_DRIVER_ID=$(echo "$DRIVER_RESPONSE" | jq -r '.driver_id')
    print_success "Водитель создан (ID: ${REAL_DRIVER_ID:0:8}...)"
    
    # Обновляем токен с реальным driver_id
    DRIVER_TOKEN=$(generate_test_jwt "$REAL_DRIVER_ID" "$REAL_DRIVER_ID" "DRIVER" "driver@test.com")
else
    print_error "Ошибка создания водителя: $DRIVER_RESPONSE"
    REAL_DRIVER_ID=$DRIVER_ID
fi

print_step "4.3" "Верификация водителя"
VERIFY_RESPONSE=$(curl -s -X PUT "http://localhost:3004/admin/drivers/${REAL_DRIVER_ID}/verify" \
  -H "Authorization: Bearer $ADMIN_TOKEN")

if echo "$VERIFY_RESPONSE" | jq -e '.status' > /dev/null 2>&1; then
    print_success "Водитель верифицирован"
else
    print_error "Ошибка верификации водителя: $VERIFY_RESPONSE"
fi

# ==============================================================================
# БЛОК 5: DRIVER SERVICE TESTS
# ==============================================================================
print_header "БЛОК 5: DRIVER SERVICE - LIFECYCLE & POSTGIS"

print_step "5.1" "Водитель выходит онлайн"
ONLINE_RESPONSE=$(curl -s -X POST "http://localhost:3001/drivers/${REAL_DRIVER_ID}/online" \
  -H "Authorization: Bearer $DRIVER_TOKEN" \
  -H "Content-Type: application/json")

if echo "$ONLINE_RESPONSE" | jq -e '.status' > /dev/null 2>&1; then
    STATUS=$(echo "$ONLINE_RESPONSE" | jq -r '.status')
    if [ "$STATUS" = "AVAILABLE" ]; then
        print_success "Водитель онлайн (статус: $STATUS)"
    else
        print_error "Неверный статус: $STATUS (ожидался AVAILABLE)"
    fi
else
    print_error "Ошибка выхода онлайн: $ONLINE_RESPONSE"
fi

print_step "5.2" "Обновление локации водителя (Almaty Central Park)"
LOCATION_RESPONSE=$(curl -s -X POST "http://localhost:3001/drivers/${REAL_DRIVER_ID}/location" \
  -H "Authorization: Bearer $DRIVER_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "latitude": 43.238949,
    "longitude": 76.889709,
    "accuracy_meters": 10.0
  }')

if echo "$LOCATION_RESPONSE" | jq -e '.status' > /dev/null 2>&1; then
    print_success "Локация обновлена"
else
    print_error "Ошибка обновления локации: $LOCATION_RESPONSE"
fi

print_step "5.3" "Проверка координаты в PostgreSQL"
COORD_CHECK=$(docker exec ridehail_postgres psql -U ridehail_user -d ridehail_db -tAc \
  "SELECT COUNT(*) FROM coordinates WHERE entity_id = '${REAL_DRIVER_ID}' AND entity_type = 'driver' AND is_current = true;" 2>/dev/null)

if [ "$COORD_CHECK" = "1" ]; then
    print_success "Координата сохранена в БД"
else
    print_error "Координата НЕ найдена в БД (найдено: $COORD_CHECK записей)"
fi

print_step "5.4" "Проверка PostGIS geom field"
GEOM_CHECK=$(docker exec ridehail_postgres psql -U ridehail_user -d ridehail_db -tAc \
  "SELECT ST_AsText(geom) FROM coordinates WHERE entity_id = '${REAL_DRIVER_ID}' AND entity_type = 'driver' AND is_current = true;" 2>/dev/null)

if [ -n "$GEOM_CHECK" ] && [ "$GEOM_CHECK" != "" ]; then
    print_success "PostGIS geom поле заполнено: $GEOM_CHECK"
else
    print_error "PostGIS geom поле ПУСТОЕ или NULL"
fi

print_step "5.5" "Тест PostGIS ST_DWithin (radius search)"
NEARBY_DRIVERS=$(docker exec ridehail_postgres psql -U ridehail_user -d ridehail_db -tAc \
  "SELECT COUNT(*) FROM drivers d 
   INNER JOIN coordinates c ON c.entity_id = d.id AND c.entity_type = 'driver' AND c.is_current = true
   WHERE d.status = 'AVAILABLE' 
   AND d.is_verified = true
   AND ST_DWithin(
     c.geom::geography,
     ST_SetSRID(ST_MakePoint(76.889709, 43.238949), 4326)::geography,
     5000
   );" 2>/dev/null)

if [ "$NEARBY_DRIVERS" -ge "1" ]; then
    print_success "PostGIS matching работает (найдено водителей: $NEARBY_DRIVERS)"
else
    print_error "PostGIS matching НЕ РАБОТАЕТ (найдено водителей: $NEARBY_DRIVERS)"
fi

# ==============================================================================
# БЛОК 6: RIDE SERVICE TESTS
# ==============================================================================
print_header "БЛОК 6: RIDE SERVICE - СОЗДАНИЕ ПОЕЗДКИ"

print_step "6.1" "Создание поездки (Central Park → Kok-Tobe)"
RIDE_RESPONSE=$(curl -s -X POST http://localhost:3000/rides \
  -H "Authorization: Bearer $PASSENGER_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "passenger_id": "'"$REAL_PASSENGER_ID"'",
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
    "vehicle_type": "ECONOMY"
  }')

if echo "$RIDE_RESPONSE" | jq -e '.id' > /dev/null 2>&1; then
    RIDE_ID=$(echo "$RIDE_RESPONSE" | jq -r '.id')
    RIDE_NUMBER=$(echo "$RIDE_RESPONSE" | jq -r '.ride_number')
    print_success "Поездка создана (ID: ${RIDE_ID:0:8}..., Number: $RIDE_NUMBER)"
else
    print_error "Ошибка создания поездки: $RIDE_RESPONSE"
    RIDE_ID=""
fi

if [ -n "$RIDE_ID" ]; then
    print_step "6.2" "Проверка поездки в PostgreSQL"
    RIDE_CHECK=$(docker exec ridehail_postgres psql -U ridehail_user -d ridehail_db -tAc \
      "SELECT status FROM rides WHERE id = '${RIDE_ID}';" 2>/dev/null)
    
    if [ "$RIDE_CHECK" = "REQUESTED" ]; then
        print_success "Поездка сохранена в БД (статус: $RIDE_CHECK)"
    else
        print_error "Неверный статус поездки в БД: $RIDE_CHECK"
    fi
fi

# ==============================================================================
# БЛОК 7: RABBITMQ MESSAGE FLOW
# ==============================================================================
print_header "БЛОК 7: RABBITMQ - ПРОВЕРКА ПОТОКА СООБЩЕНИЙ"

print_step "7.1" "Проверка сообщения в очереди driver_matching"
sleep 2  # Даём время на доставку сообщения

DRIVER_MATCHING_MESSAGES=$(curl -s -u guest:guest \
  "http://localhost:15672/api/queues/%2F/driver_matching" | jq -r '.messages' 2>/dev/null)

if [ "$DRIVER_MATCHING_MESSAGES" -ge "1" ]; then
    print_success "Сообщение доставлено в driver_matching ($DRIVER_MATCHING_MESSAGES сообщений)"
else
    print_error "Сообщений в driver_matching НЕТ (критическая ошибка!)"
fi

print_step "7.2" "Получение сообщения из driver_matching (peek)"
MATCHING_MESSAGE=$(curl -s -u guest:guest -X POST \
  "http://localhost:15672/api/queues/%2F/driver_matching/get" \
  -H "Content-Type: application/json" \
  -d '{"count":1,"ackmode":"ack_requeue_true","encoding":"auto"}' 2>/dev/null)

if echo "$MATCHING_MESSAGE" | jq -e '.[0].payload' > /dev/null 2>&1; then
    PAYLOAD=$(echo "$MATCHING_MESSAGE" | jq -r '.[0].payload')
    print_success "Сообщение получено из очереди"
    
    # Проверка структуры сообщения
    if echo "$PAYLOAD" | jq -e '.ride_id' > /dev/null 2>&1; then
        print_success "Поле 'ride_id' присутствует в сообщении"
    else
        print_error "Поле 'ride_id' ОТСУТСТВУЕТ в сообщении"
    fi
    
    if echo "$PAYLOAD" | jq -e '.pickup_location' > /dev/null 2>&1; then
        print_success "Поле 'pickup_location' присутствует в сообщении"
    else
        print_error "Поле 'pickup_location' ОТСУТСТВУЕТ в сообщении"
    fi
else
    print_error "Не удалось получить сообщение из очереди"
fi

print_step "7.3" "Проверка binding для driver_matching"
BINDING_CHECK=$(curl -s -u guest:guest \
  "http://localhost:15672/api/queues/%2F/driver_matching/bindings" | \
  jq -r '.[].source' 2>/dev/null)

if echo "$BINDING_CHECK" | grep -q "ride_topic"; then
    print_success "Queue driver_matching привязана к exchange ride_topic"
else
    print_error "Queue driver_matching НЕ ПРИВЯЗАНА к ride_topic!"
fi

# ==============================================================================
# БЛОК 8: WEBSOCKET TESTS (опционально)
# ==============================================================================
print_header "БЛОК 8: WEBSOCKET CONNECTIONS"

print_step "8.1" "Проверка WebSocket endpoint для водителей"
WS_DRIVER_CHECK=$(curl -s -I -N \
  -H "Connection: Upgrade" \
  -H "Upgrade: websocket" \
  -H "Sec-WebSocket-Version: 13" \
  -H "Sec-WebSocket-Key: dGVzdA==" \
  "http://localhost:3001/ws/drivers" | grep -i "HTTP" | awk '{print $2}')

if [ "$WS_DRIVER_CHECK" = "101" ] || [ "$WS_DRIVER_CHECK" = "401" ]; then
    print_success "WebSocket endpoint для водителей доступен"
else
    print_error "WebSocket endpoint НЕ ДОСТУПЕН (статус: $WS_DRIVER_CHECK)"
fi

print_step "8.2" "Проверка WebSocket endpoint для пассажиров"
WS_PASSENGER_CHECK=$(curl -s -I -N \
  -H "Connection: Upgrade" \
  -H "Upgrade: websocket" \
  -H "Sec-WebSocket-Version: 13" \
  -H "Sec-WebSocket-Key: dGVzdA==" \
  "http://localhost:3000/ws" | grep -i "HTTP" | awk '{print $2}')

if [ "$WS_PASSENGER_CHECK" = "101" ] || [ "$WS_PASSENGER_CHECK" = "401" ]; then
    print_success "WebSocket endpoint для пассажиров доступен"
else
    print_error "WebSocket endpoint НЕ ДОСТУПЕН (статус: $WS_PASSENGER_CHECK)"
fi

# ==============================================================================
# ФИНАЛЬНЫЙ ОТЧЁТ
# ==============================================================================
print_header "ИТОГОВЫЙ ОТЧЁТ"

echo ""
echo -e "${BLUE}Всего тестов:${NC} $TESTS_TOTAL"
echo -e "${GREEN}Успешно:${NC} $TESTS_PASSED"
echo -e "${RED}Провалено:${NC} $TESTS_FAILED"
echo ""

if [ $TESTS_FAILED -eq 0 ]; then
    echo -e "${GREEN}✓ ВСЕ ТЕСТЫ ПРОЙДЕНЫ УСПЕШНО!${NC}"
    echo ""
    echo "Система работает корректно:"
    echo "  ✓ Инфраструктура настроена"
    echo "  ✓ Все микросервисы запущены"
    echo "  ✓ RabbitMQ exchanges и queues созданы"
    echo "  ✓ PostGIS matching работает"
    echo "  ✓ Поток сообщений функционирует"
    echo ""
    exit 0
else
    echo -e "${RED}✗ ОБНАРУЖЕНЫ ОШИБКИ!${NC}"
    echo ""
    echo "Необходимо исправить:"
    
    if [ $TESTS_FAILED -ge 5 ]; then
        echo "  ⚠ Критические проблемы с инфраструктурой"
        echo "  → Проверьте docker-compose.yml"
        echo "  → Убедитесь, что все сервисы запущены"
    fi
    
    if echo "$QUEUES" | grep -qv "driver_matching"; then
        echo "  ⚠ Queue 'driver_matching' не создана"
        echo "  → Добавьте rabbit.DeclareQueue в driver-service/main.go"
    fi
    
    if [ "$NEARBY_DRIVERS" -eq "0" ]; then
        echo "  ⚠ PostGIS matching не работает"
        echo "  → Проверьте порядок параметров в ST_MakePoint(lng, lat)"
    fi
    
    echo ""
    exit 1
fi
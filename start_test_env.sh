#!/bin/bash

# Скрипт для запуска всех сервисов для тестирования

echo "🚀 Запуск ride-hail системы для тестирования..."

# Проверяем, что проект собирается
echo "📦 Сборка проекта..."
go build -o ride-hail-system .
if [ $? -ne 0 ]; then
    echo "❌ Ошибка сборки проекта!"
    exit 1
fi

# Запускаем PostgreSQL и RabbitMQ через docker-compose
echo "🐳 Запуск PostgreSQL и RabbitMQ..."
docker-compose up -d postgres rabbitmq

# Ждём готовности служб
echo "⏳ Ожидание готовности служб..."
sleep 10

# Проверяем PostgreSQL
echo "🔍 Проверка PostgreSQL..."
timeout 30 bash -c 'until docker-compose exec postgres pg_isready -U ridehail_user -d ridehail_db; do sleep 1; done'

# Проверяем RabbitMQ
echo "🔍 Проверка RabbitMQ..."
timeout 30 bash -c 'until curl -s -f -u guest:guest http://localhost:15672/api/overview >/dev/null; do sleep 1; done'

echo "✅ Инфраструктура готова!"

# Запускаем миграции
echo "📊 Выполнение миграций..."
docker-compose exec postgres psql -U ridehail_user -d ridehail_db -c "\i /docker-entrypoint-initdb.d/001_initial_schema.sql" || true

echo ""
echo "🎯 Система готова к тестированию!"
echo ""
echo "Доступные сервисы:"
echo "- PostgreSQL: localhost:5432"
echo "- RabbitMQ Management: http://localhost:15672 (guest/guest)"
echo ""
echo "Для запуска сервисов используйте:"
echo "  go run cmd/driver-service/main.go    # Порт 3001"
echo "  go run cmd/ride-service/main.go      # Порт 3000"
echo "  go run cmd/admin-service/main.go     # Порт 3004"
echo ""
echo "Тестовые файлы:"
echo "  - test_requests.http - HTTP API тесты"
echo "  - websocket_test_client.html - WebSocket тесты"

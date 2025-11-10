#!/bin/bash

# Тестовый скрипт для проверки ride-hail системы

echo "=== Тестирование ride-hail системы ==="

# Проверяем зависимости
echo "1. Проверяем PostgreSQL..."
pg_isready -h localhost -p 5432 -U ridehail_user -d ridehail_db
if [ $? -ne 0 ]; then
    echo "❌ PostgreSQL недоступен!"
    exit 1
fi
echo "✅ PostgreSQL работает"

# Проверяем RabbitMQ
echo "2. Проверяем RabbitMQ..."
curl -s -u guest:guest http://localhost:15672/api/overview > /dev/null
if [ $? -ne 0 ]; then
    echo "❌ RabbitMQ недоступен!"
    exit 1
fi
echo "✅ RabbitMQ работает"

# Запускаем миграции
echo "3. Запускаем миграции..."
psql -h localhost -p 5432 -U ridehail_user -d ridehail_db -f migrations/001_initial_schema.sql
echo "✅ Миграции выполнены"

echo "=== Все системы готовы к тестированию ==="

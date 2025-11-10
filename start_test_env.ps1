# PowerShell скрипт для запуска ride-hail системы на Windows

Write-Host "🚀 Запуск ride-hail системы для тестирования..." -ForegroundColor Green

# Проверяем, что проект собирается
Write-Host "📦 Сборка проекта..." -ForegroundColor Yellow
go build -o ride-hail-system.exe .
if ($LASTEXITCODE -ne 0) {
    Write-Host "❌ Ошибка сборки проекта!" -ForegroundColor Red
    exit 1
}

# Запускаем PostgreSQL и RabbitMQ через docker-compose
Write-Host "🐳 Запуск PostgreSQL и RabbitMQ..." -ForegroundColor Yellow
docker-compose up -d postgres rabbitmq

# Ждём готовности служб
Write-Host "⏳ Ожидание готовности служб..." -ForegroundColor Yellow
Start-Sleep 10

# Проверяем PostgreSQL
Write-Host "🔍 Проверка PostgreSQL..." -ForegroundColor Yellow
$maxAttempts = 30
$attempt = 0
do {
    $attempt++
    try {
        docker-compose exec postgres pg_isready -U ridehail_user -d ridehail_db
        if ($LASTEXITCODE -eq 0) { break }
    } catch {}
    Start-Sleep 1
} while ($attempt -lt $maxAttempts)

# Проверяем RabbitMQ
Write-Host "🔍 Проверка RabbitMQ..." -ForegroundColor Yellow
$maxAttempts = 30
$attempt = 0
do {
    $attempt++
    try {
        $response = Invoke-RestMethod -Uri "http://localhost:15672/api/overview" -Credential (New-Object PSCredential("guest", (ConvertTo-SecureString "guest" -AsPlainText -Force))) -ErrorAction SilentlyContinue
        if ($response) { break }
    } catch {}
    Start-Sleep 1
} while ($attempt -lt $maxAttempts)

Write-Host "✅ Инфраструктура готова!" -ForegroundColor Green

# Запускаем миграции
Write-Host "📊 Выполнение миграций..." -ForegroundColor Yellow
docker-compose exec postgres psql -U ridehail_user -d ridehail_db -f /docker-entrypoint-initdb.d/001_initial_schema.sql

Write-Host ""
Write-Host "🎯 Система готова к тестированию!" -ForegroundColor Green
Write-Host ""
Write-Host "Доступные сервисы:" -ForegroundColor Cyan
Write-Host "- PostgreSQL: localhost:5432"
Write-Host "- RabbitMQ Management: http://localhost:15672 (guest/guest)"
Write-Host ""
Write-Host "Для запуска сервисов используйте:" -ForegroundColor Cyan
Write-Host "  go run cmd/driver-service/main.go    # Порт 3001"
Write-Host "  go run cmd/ride-service/main.go      # Порт 3000" 
Write-Host "  go run cmd/admin-service/main.go     # Порт 3004"
Write-Host ""
Write-Host "Тестовые файлы:" -ForegroundColor Cyan
Write-Host "  - test_requests.http - HTTP API тесты"
Write-Host "  - websocket_test_client.html - WebSocket тесты"

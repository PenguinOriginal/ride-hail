# PowerShell скрипт для быстрого тестирования админ-сервиса

Write-Host "🧪 Тестирование перенесённой регистрации драйверов..." -ForegroundColor Green

# Собираем админ-сервис
Write-Host "📦 Сборка админ-сервиса..." -ForegroundColor Yellow
go build -o admin-service.exe cmd/admin-service/main.go
if ($LASTEXITCODE -ne 0) {
    Write-Host "❌ Ошибка сборки админ-сервиса!" -ForegroundColor Red
    exit 1
}

Write-Host "✅ Админ-сервис собран успешно!" -ForegroundColor Green

# Собираем драйвер-сервис
Write-Host "📦 Сборка драйвер-сервиса..." -ForegroundColor Yellow  
go build -o driver-service.exe cmd/driver-service/main.go
if ($LASTEXITCODE -ne 0) {
    Write-Host "❌ Ошибка сборки драйвер-сервиса!" -ForegroundColor Red
    exit 1
}

Write-Host "✅ Драйвер-сервис собран успешно!" -ForegroundColor Green

# Информация о изменениях
Write-Host ""
Write-Host "🎯 Изменения в системе:" -ForegroundColor Cyan
Write-Host "✅ Регистрация драйверов перенесена с драйвер-сервиса на админ-сервис"
Write-Host "✅ Эндпоинт /drivers/register удалён из драйвер-сервиса"  
Write-Host "✅ Добавлены новые эндпоинты в админ-сервис:"
Write-Host "   - POST /admin/drivers/register"
Write-Host "   - POST /admin/drivers/{id}/verify"
Write-Host "   - GET /admin/drivers"
Write-Host "   - GET /admin/drivers/{id}"

Write-Host ""
Write-Host "🚀 Для запуска сервисов:" -ForegroundColor Cyan
Write-Host "   .\admin-service.exe    # Порт 3004"
Write-Host "   .\driver-service.exe   # Порт 3001"

Write-Host ""
Write-Host "📋 Тестирование:" -ForegroundColor Cyan
Write-Host "   - Используйте test_requests.http для HTTP API тестов"
Write-Host "   - Регистрация драйверов теперь доступна только через админ-сервис"
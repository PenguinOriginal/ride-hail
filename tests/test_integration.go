package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"ride-hail/internal/config"
	"ride-hail/internal/database"
	"ride-hail/internal/logger"
)

func main() {
	fmt.Println("🧪 Запуск интеграционных тестов ride-hail системы...")

	// Загружаем конфигурацию
	cfg, err := config.LoadEnv()
	if err != nil {
		fmt.Printf("❌ Ошибка загрузки конфигурации: %v\n", err)
		os.Exit(1)
	}

	log := logger.NewLogger("test-runner", "integration_test", cfg.LogLevel)

	// Тест подключения к базе данных
	fmt.Println("\n1. 🗄️ Тестирование подключения к базе данных...")
	if err := testDatabase(cfg, log); err != nil {
		fmt.Printf("❌ Тест БД провален: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("✅ База данных подключена")

	// Тест API endpoints (если сервисы запущены)
	fmt.Println("\n2. 🌐 Тестирование API endpoints...")
	if err := testAPIEndpoints(); err != nil {
		fmt.Printf("⚠️ Некоторые API недоступны: %v\n", err)
		fmt.Println("💡 Убедитесь, что сервисы запущены:")
		fmt.Println("   go run cmd/driver-service/main.go &")
		fmt.Println("   go run cmd/ride-service/main.go &")
		fmt.Println("   go run cmd/admin-service/main.go &")
	} else {
		fmt.Println("✅ API endpoints доступны")
	}

	fmt.Println("\n🎉 Тестирование завершено!")
}

func testDatabase(cfg *config.Config, log *logger.Logger) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	db, err := database.NewDB(cfg, log)
	if err != nil {
		return fmt.Errorf("не удалось подключиться к БД: %w", err)
	}
	defer db.Close()

	// Тестируем простой запрос
	var count int
	query := "SELECT COUNT(*) FROM roles"
	if err := db.Pool.QueryRow(ctx, query).Scan(&count); err != nil {
		return fmt.Errorf("не удалось выполнить тестовый запрос: %w", err)
	}

	if count == 0 {
		return fmt.Errorf("таблица roles пуста - возможно, миграции не выполнены")
	}

	fmt.Printf("   📊 Найдено ролей в БД: %d\n", count)
	return nil
}

func testAPIEndpoints() error {
	services := map[string]string{
		"driver-service": "http://localhost:3001/health",
		"ride-service":   "http://localhost:3000/health",
		"admin-service":  "http://localhost:3004/health",
	}

	client := &http.Client{Timeout: 5 * time.Second}
	errors := []string{}

	for serviceName, url := range services {
		resp, err := client.Get(url)
		if err != nil {
			errors = append(errors, fmt.Sprintf("%s недоступен: %v", serviceName, err))
			continue
		}
		resp.Body.Close()

		if resp.StatusCode == 200 {
			fmt.Printf("   ✅ %s: OK\n", serviceName)
		} else {
			errors = append(errors, fmt.Sprintf("%s вернул статус %d", serviceName, resp.StatusCode))
		}
	}

	if len(errors) > 0 {
		return fmt.Errorf("ошибки API: %v", errors)
	}

	return nil
}

// Простой HTTP клиент для тестирования API
func makeJSONRequest(method, url string, payload interface{}) (*http.Response, error) {
	var body io.Reader
	if payload != nil {
		jsonData, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		body = bytes.NewBuffer(jsonData)
	}

	req, err := http.NewRequest(method, url, body)
	if err != nil {
		return nil, err
	}

	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	client := &http.Client{Timeout: 10 * time.Second}
	return client.Do(req)
}

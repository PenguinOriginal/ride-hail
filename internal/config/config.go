package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
)

type Config struct {
	ServiceName string
	LogLevel    string

	ServicePortDriver string
	WSPortDriver      string

	ServicePortRide string

	ServicePortAdmin string

	JWTSecret string

	DBHost string
	DBPort int

	DBPassword string
	DBUser     string
	DBName     string
	DBPoolMax  int

	RBHost     string
	RBPort     int
	RBUser     string
	RBPassword string
}

func LoadEnv() (*Config, error) {
	cfg := &Config{
		ServiceName:       getEnv("SERVICE_NAME", "driver-service"),
		LogLevel:          getEnv("LOG_LEVEL", "INFO"),
		ServicePortDriver: getEnv("SERVICE_PORT_DRIVER", "3001"),
		WSPortDriver:      getEnv("WS_PORT_DRIVER", "8080"),
		ServicePortRide:   getEnv("SERVICE_PORT_RIDE", "3000"),
		ServicePortAdmin:  getEnv("SERVICE_PORT_ADMIN", "3004"),
		DBHost:            getEnv("DB_HOST", "localhost"),
		DBUser:            getEnv("DB_USER", "ridehail_user"),
		DBPassword:        getEnv("DB_PASSWORD", "ridehail_pass"),
		DBName:            getEnv("DB_NAME", "ridehail_db"),
		RBHost:            getEnv("RABBITMQ_HOST", "rabbitmq"),
		RBUser:            getEnv("RABBITMQ_USER", "guest"),
		RBPassword:        getEnv("RABBITMQ_PASSWORD", "guest"),
		JWTSecret:         getEnv("JWT_SECRET", "your-secret-key-change-in-production"),
	}
	dbPortStr := getEnv("DB_PORT", "5432")
	dbPort, err := strconv.Atoi(dbPortStr)
	if err != nil {
		return nil, fmt.Errorf("invalid DB_PORT: %v", err)
	}
	cfg.DBPort = dbPort

	rbPortStr := getEnv("RABBITMQ_PORT", "5672")
	rbPort, err := strconv.Atoi(rbPortStr)
	if err != nil {
		return nil, fmt.Errorf("invalid RABBITMQ_PORT: %v", err)
	}
	cfg.RBPort = rbPort

	dbPoolMaxString := getEnv("DB_POOL_MAX", "5")
	max, err := strconv.Atoi(dbPoolMaxString)
	if err != nil {
		return nil, errors.New("DB_POOL_MAX must be a valid integer")
	}
	cfg.DBPoolMax = max

	if cfg.JWTSecret == "your-secret-key-change-in-production" {
		fmt.Printf("WARNING: Using default JWT_SECRET. CHANGE IT IN PRODUCTION!\n")
	}

	return cfg, nil
}
func getEnv(key, fallback string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return fallback
}

// DatabaseURL возвращает строку подключения к базе данных
func (c *Config) DatabaseURL() string {
	return fmt.Sprintf("postgres://%s:%s@%s:%d/%s?sslmode=disable&pool_max_conns=%d",
		c.DBUser, c.DBPassword, c.DBHost, c.DBPort, c.DBName, c.DBPoolMax)
}

func (c *Config) RabbitMQURL() string {
	return fmt.Sprintf("amqp://%s:%s@%s:%d/",
		c.RBUser, c.RBPassword, c.RBHost, c.RBPort)
}
	
package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"time"

	adminAPI "ride-hail/internal/admin-service/api"
	adminRepo "ride-hail/internal/admin-service/repository"
	adminRouter "ride-hail/internal/admin-service/router"
	adminService "ride-hail/internal/admin-service/service"
	"ride-hail/internal/auth"
	"ride-hail/internal/config"
	"ride-hail/internal/database"
	"ride-hail/internal/logger"
	"ride-hail/internal/rabbitmq"
	"ride-hail/internal/shutdown"
)

func main() {
	cfg, err := config.LoadEnv()
	if err != nil {
		fmt.Println("FATAL: Error to load config")
		os.Exit(1)
	}

	log := logger.NewLogger("admin-service", "main_startup", cfg.LogLevel)
	log.Info("Starting admin service startup process...")

	coordinator := shutdown.NewCoordinator(log)

	// Database connection
	db, err := database.NewDB(cfg, log)
	if err != nil {
		log.Error("Error to connect database", err)
		os.Exit(1)
	}
	defer db.Close()
	coordinator.AddService("Database", db)

	// RabbitMQ connection
	rabbit := rabbitmq.NewRabbitMQService(cfg, log, db.Pool)
	if err := rabbit.Connect(); err != nil {
		log.Error("Failed to connect to RabbitMQ. Exiting.", err)
		rabbit.Close()
		os.Exit(1)
	}
	defer rabbit.Close()
	coordinator.AddService("RabbitMQ", rabbit)

	// Initialize JWT service
	jwtService := auth.NewJWTService(cfg.JWTSecret)
	jwtMiddleware := auth.NewJWTMiddleware(jwtService, log)

	// Initialize services
	repo := adminRepo.NewAdminRepository(db, log)
	service := adminService.NewAdminService(rabbit, repo, jwtService, log)

	// Initialize API and router
	adminApi := adminAPI.NewAdminApi(service, log)
	router := adminRouter.NewRouter(adminApi, jwtMiddleware, log)

	// Setup HTTP server
	mux := router.SetupRoutes()
	handler := router.LoggingMiddleware(mux)
	handler = router.CORSMiddleware(handler)

	port := cfg.ServicePortAdmin
	if port == "" {
		port = "3004"
	}

	httpServer := &http.Server{
		Addr:         fmt.Sprintf(":%s", port),
		Handler:      handler,
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  15 * time.Second,
	}

	// Start HTTP server
	go func() {
		log.Info("Starting HTTP server", logger.F("port", port))
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Error("HTTP server failed to start", err)
			os.Exit(1)
		}
	}()

	// Wait for shutdown signal
	coordinator.WithAndShutdown()

	// Graceful shutdown
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		log.Error("HTTP server forced shutdown", err)
	}

	log.Info("Admin service shutdown completed")
}

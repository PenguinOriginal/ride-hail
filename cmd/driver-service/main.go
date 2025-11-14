package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"time"

	"ride-hail/internal/auth"
	"ride-hail/internal/config"
	"ride-hail/internal/database"
	driverAPI "ride-hail/internal/driver-service/api"
	driverMessaging "ride-hail/internal/driver-service/messaging" // Используем один алиас
	driverRepo "ride-hail/internal/driver-service/repository"
	driverRouter "ride-hail/internal/driver-service/router"
	driverService "ride-hail/internal/driver-service/service"
	driverWS "ride-hail/internal/driver-service/websocket"
	"ride-hail/internal/logger"
	"ride-hail/internal/rabbitmq"
	"ride-hail/internal/shutdown"
)

func main() {
	cfg, err := config.LoadEnv()
	if err != nil {
		fmt.Println("FATAL:Error to load config")
		os.Exit(1)
	}

	log := logger.NewLogger(cfg.ServiceName, "main_startup", cfg.LogLevel)
	log.Info("Starting service startup process...")

	coordinator := shutdown.NewCoordinator(log)
	db, err := database.NewDB(cfg, log)
	if err != nil {
		log.Error("Error to connect database %v \n", err)
		os.Exit(1)
	}
	defer db.Close()
	coordinator.AddService("Database", db)

	rabbit := rabbitmq.NewRabbitMQService(cfg, log, db.Pool)
	if err := rabbit.Connect(); err != nil {
		log.Error("Failed to connect to RabbitMQ. Exiting.", err)
		rabbit.Close()
		os.Exit(1)
	}
	defer rabbit.Close()
	coordinator.AddService("RabbitMQ", rabbit)

	// Initialize Driver Service Business Logic
	repo := driverRepo.NewDriverRepository(db, log)
	rateLimiter := driverService.NewLocationRateLimiter()

	// Initialize JWT service
	jwtService := auth.NewJWTService(cfg.JWTSecret)

	go func() {
		ticker := time.NewTicker(1 * time.Hour)
		defer ticker.Stop()
		for range ticker.C {
			rateLimiter.CleanupOldEntries()
			log.Debug("Rate limiter cleanup completed")
		}
	}()

	service := driverService.NewDriverService(rabbit, repo, log, rateLimiter, jwtService)

	// Initialize WebSocket Hub
	hub := driverWS.NewHub(log)
	go hub.Run()

	coordinator.AddService("WebSocket Hub", hub)
	
	// 1. КОНФИГУРАЦИЯ QUEUE И BINDING
	if err := rabbit.DeclareQueue("driver_matching", true, false, false, false, nil); err != nil {
		log.Error("Failed to declare driver_matching queue", err)
		os.Exit(1)
	}
	// Привязка к exchange
	if err := rabbit.BindQueue("driver_matching", "ride.request.*", "ride_topic", false, nil); err != nil {
		log.Error("Failed to bind driver_matching queue", err)
		os.Exit(1)
	}

	log.Info("Driver matching queue configured",
		logger.F("exchange", "ride_topic"),
		logger.F("routing_key", "ride.request.*"))

	// 2. Инициализация RabbitMQ Consumer (ОДИН РАЗ)
	rideConsumer := driverMessaging.NewRideRequestConsumer(
		rabbit,
		service,
		hub, // Передаем Hub
		log,
	)
	
	go func() {
		// Используем StartConsuming из driverMessaging
		if err := rideConsumer.StartConsuming(context.Background()); err != nil { 
			log.Error("Failed to start ride request consumer", err)
		}
	}()

	// 3. Инициализация WebSocket handler с Consumer'ом
	wsHandler := driverWS.NewWSHandler(hub, log, jwtService, rideConsumer)

	jwtMiddleware := auth.NewJWTMiddleware(jwtService, log)
	verificationMiddleware := auth.NewVerificationMiddleware(jwtService, service, log)
	api := driverAPI.NewDriverApi(service, log)
	router := driverRouter.NewRouter(api, wsHandler, jwtMiddleware, verificationMiddleware, log)

	// Setup HTTP server with proper routing
	mux := router.SetupRoutes()

	// Apply middleware
	handler := router.LoggingMiddleware(mux)
	handler = router.CORSMiddleware(handler)

	httpServer := &http.Server{
		Addr:         fmt.Sprintf(":%s", cfg.ServicePortDriver),
		Handler:      handler,
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	go func() {
		log.Info("HTTP Server starting", logger.F("port", cfg.ServicePortDriver))
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Error("Could not listen on port. Fatal error.", err, logger.F("port", cfg.ServicePortDriver))
		}
	}()

	coordinator.WithAndShutdown()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		log.Error("HTTP Server forced to shutdown (timeout/error)", err)
	} else {
		log.Info("HTTP Server shut down gracefully")
	}

	log.Info(fmt.Sprintf("%s finished and exited.", cfg.ServiceName))
}
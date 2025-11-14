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
	"ride-hail/internal/logger"
	"ride-hail/internal/rabbitmq"
	"ride-hail/internal/ride-service/api"
	"ride-hail/internal/ride-service/consumers"
	"ride-hail/internal/ride-service/repository"
	"ride-hail/internal/ride-service/router"
	"ride-hail/internal/ride-service/service"
	"ride-hail/internal/ride-service/websocket"
	"ride-hail/internal/shutdown"
)

type httpServerAdapter struct {
	server *http.Server
	log    *logger.Logger
}

func (h *httpServerAdapter) Close() {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	if err := h.server.Shutdown(ctx); err != nil {
		h.log.Error("Failed to shutdown HTTP server gracefully", err)
	}
}

func main() {
	cfg, err := config.LoadEnv()
	if err != nil {
		fmt.Fprintf(os.Stderr, "FATAL: Error to load config: %v\n", err)
		os.Exit(1)
	}

	log := logger.NewLogger(cfg.ServiceName, "main_startup", cfg.LogLevel)
	log.Info("Starting Ride Service...")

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

	// No need for SetDB anymore - DB pool passed in constructor

	// Declare queues
	if err := rabbit.DeclareQueue("driver_responses", true, false, false, false, nil); err != nil {
		log.Error("Failed to declare driver_responses queue", err)
		os.Exit(1)
	}

	if err := rabbit.BindQueue("driver_responses", "driver.response.*", "driver_topic", false, nil); err != nil {
		log.Error("Failed to bind driver_responses queue", err)
		os.Exit(1)
	}

	if err := rabbit.DeclareQueue("location_updates_ride", true, false, false, false, nil); err != nil {
		log.Error("Failed to declare location_updates_ride queue", err)
		os.Exit(1)
	}

	if err := rabbit.BindQueue("location_updates_ride", "", "location_fanout", false, nil); err != nil {
		log.Error("Failed to bind location_updates_ride queue", err)
		os.Exit(1)
	}

	// Repository
	repo := repository.NewRideRepository(db.Pool)

	// WebSocket Hub
	hub := websocket.NewHub()
	go hub.Run()

	// Service
	svc := service.NewRideService(repo, rabbit, hub, log)
	ctx := context.Background()
	// Start consumers
	driverConsumer := consumers.NewDriverResponseConsumer(rabbit, svc, log)
	if err := driverConsumer.Start(ctx); err != nil {
		log.Error("Failed to start driver response consumer", err)
		os.Exit(1)
	}

	locationConsumer := consumers.NewLocationUpdateConsumer(rabbit, svc, log)
	if err := locationConsumer.Start(ctx); err != nil {
		log.Error("Failed to start location update consumer", err)
		os.Exit(1)
	}

	// API handlers
	handlers := api.NewRideAPI(svc)

	// JWT Service for WebSocket authentication
	jwtService := auth.NewJWTService(cfg.JWTSecret)

	// WebSocket Handler
	wsHandler := websocket.NewWSHandler(hub, jwtService, log)

	// Router
	r := router.NewRouter(handlers, wsHandler)

	// HTTP server
	server := &http.Server{
		Addr:    fmt.Sprintf(":%s", cfg.ServicePortRide),
		Handler: r,
	}

	serverAdapter := &httpServerAdapter{
		server: server,
		log:    log,
	}

	go func() {
		log.Info(fmt.Sprintf("Ride Service listening on port %s", cfg.ServicePortRide))
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Error("Failed to start server", err)
		}
	}()

	coordinator.AddService("HTTP Server", serverAdapter)
	coordinator.WithAndShutdown()
}

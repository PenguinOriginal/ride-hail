package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"time"

	"ride-hail/internal/config"
	"ride-hail/internal/database"
	"ride-hail/internal/logger"
	"ride-hail/internal/rabbitmq"
	"ride-hail/internal/ride-service/api"
	"ride-hail/internal/ride-service/repository"
	"ride-hail/internal/ride-service/router"
	"ride-hail/internal/ride-service/service"
	"ride-hail/internal/ride-service/websocket"
	"ride-hail/internal/shutdown"
)

// httpServerAdapter adapts http.Server to implement Shutdownable interface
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
	log.Info("Starting service startup process...")

	coordinator := shutdown.NewCoordinator(log)
	db, err := database.NewDB(cfg, log)
	if err != nil {
		log.Error("Error to connect database %v \n", err)
		os.Exit(1)
	}
	defer db.Close()
	coordinator.AddService("Database", db)

	rabbit := rabbitmq.NewRabbitMQService(cfg, log)
	if err := rabbit.Connect(); err != nil {
		log.Error("Failed to connect to RabbitMQ. Exiting.", err)
		rabbit.Close()
		os.Exit(1)
	}
	defer rabbit.Close()
	coordinator.AddService("RabbitMQ", rabbit)

	repo := repository.NewRideRepository(db.Pool)

	svc := service.NewRideService(repo, rabbit)

	hub := websocket.NewHub()
	go hub.Run()

	handlers := api.NewRideAPI(svc)

	r := router.NewRouter(handlers)

	// Create HTTP server
	server := &http.Server{
		Addr:    fmt.Sprintf(":%s", cfg.ServicePortRide),
		Handler: r,
	}

	// Create server adapter
	serverAdapter := &httpServerAdapter{
		server: server,
		log:    log,
	}

	// Start server
	go func() {
		log.Info(fmt.Sprintf("Starting ride service on port %s", cfg.ServicePortRide))
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Error("Failed to start server", err)
		}
	}()

	// Add HTTP server adapter to shutdown coordinator
	coordinator.AddService("HTTP Server", serverAdapter)

	// Start graceful shutdown coordinator
	coordinator.WithAndShutdown()
}

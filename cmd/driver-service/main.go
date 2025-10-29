package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"ride-hail/internal/config"
	"ride-hail/internal/database"
	"ride-hail/internal/logger"
	"ride-hail/internal/rabbitmq"
	"ride-hail/internal/shutdown"
	"time"
)

func main() {
	cfg, err := config.LoadEnv()
	if err != nil {
		fmt.Println("FATAL:Error to load config %v\n", err)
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

	//Бизнес логика

	httpServer := &http.Server{
		Addr: fmt.Sprintf(":%s", cfg.ServicePortDriver),
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/health" {
				// Проверка здоровья БД (критичный компонент)
				if db.HealthCheck(r.Context()) == nil {
					w.WriteHeader(http.StatusOK)
					fmt.Fprintf(w, `{"status": "ok"}`)
					return
				}
				w.WriteHeader(http.StatusServiceUnavailable)
				fmt.Fprintf(w, `{"status": "degraded", "detail": "DB not available"}`)
				return
			}
			w.WriteHeader(http.StatusNotFound)
		}),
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

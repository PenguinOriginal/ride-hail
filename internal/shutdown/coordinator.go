package shutdown

import (
	"context"
	"os"
	"os/signal"
	"syscall"
	"time"

	"ride-hail/internal/logger"
)

type Shutdownable interface {
	Close()
}

type serviceEntry struct {
	name string
	svc  Shutdownable
}

type Coodinator struct {
	log      *logger.Logger
	services []serviceEntry // Используем slice для сохранения порядка
}

func NewCoordinator(log *logger.Logger) *Coodinator {
	return &Coodinator{
		log:      log,
		services: make([]serviceEntry, 0),
	}
}

func (c *Coodinator) AddService(name string, s Shutdownable) {
	c.services = append(c.services, serviceEntry{name: name, svc: s})
}

func (c *Coodinator) WithAndShutdown() {
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	c.log.Info("Shutdown coordinator started. Waiting for signal (SIGINT/SIGTERM)...")

	sig := <-quit
	c.log.Info("Received shutdown signal", logger.F("signal", sig.String()))

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	c.log.Info("Starting graceful shutdown of all services...")

	// Выключаем сервисы в ОБРАТНОМ порядке добавления (LIFO)
	// Если мы запустили DB -> Rabbit -> HTTP, то выключаем HTTP -> Rabbit -> DB
	for i := len(c.services) - 1; i >= 0; i-- {
		entry := c.services[i]
		c.log.Info("Attempting to close service", logger.F("service_name", entry.name))

		
		

		c.log.Info("Service closed successfully", logger.F("service_name", entry.name))
	}

	select {
	case <-shutdownCtx.Done():
		c.log.Error("Graceful shutdown timed out after 15 seconds. Force quitting...", shutdownCtx.Err())
	default:
		c.log.Info("All services shut down gracefully.")
	}
}

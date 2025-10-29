package shutdown

import (
	"context"
	"os"
	"os/signal"
	"ride-hail/internal/logger"
	"syscall"
	"time"
)

type Shutdownable interface {
	Close()
}

type Coodinator struct {
	log     *logger.Logger
	service map[string]Shutdownable
}

func NewCoordinator(log *logger.Logger) *Coodinator {
	return &Coodinator{
		log:     log,
		service: map[string]Shutdownable{},
	}
}

func (c *Coodinator) AddService(name string, s Shutdownable) {
	c.service[name] = s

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

	for name, service := range c.service {
		c.log.Info("Attempting to close service", logger.F("service_name", name))
		service.Close()
		c.log.Info("Service closed successfully", logger.F("service_name", name))
	}

	select {
	case <-shutdownCtx.Done():
		c.log.Error("Graceful shutdown timed out after 15 seconds. Force quitting...", shutdownCtx.Err())
	default:
		c.log.Info("All services shut down gracefully.")
	}
}

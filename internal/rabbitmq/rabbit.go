package rabbitmq

import (
	"context"
	"ride-hail/internal/config"
	"ride-hail/internal/logger"
	"time"

	"github.com/rabbitmq/amqp091-go"
)

type RabbitMQService struct {
	cfg         *config.Config
	log         *logger.Logger
	conn        *amqp091.Connection
	channel     *amqp091.Channel
	isConnected bool
}

func NewRabbitMQService(cfg *config.Config, log *logger.Logger) *RabbitMQService {
	return &RabbitMQService{
		cfg: cfg,
		log: log.WithAction("rabbitMq_service"),
	}

}

func (r *RabbitMQService) Connect() error {
	r.log.Info("Attempting to connect to RabbitMQ...")

	for i := 0; i < 5; i++ {
		conn, err := amqp091.Dial(r.cfg.RabbitMQURL())
		if err == nil {
			r.conn = conn
			r.isConnected = true
			r.log.Info("Succesfully connected to RabbitMQ ", logger.F("host", r.cfg.RBHost))

			go r.reconnectMonitor()

			return r.initChannel()
		}
		r.log.Error("Failed to connect to RabbitMQ, retrying...", err, logger.F("attempt", i+1))
		time.Sleep(5 * time.Second)
	}
	return amqp091.ErrClosed
}
func (r *RabbitMQService) initChannel() error {
	if !r.isConnected {
		return amqp091.ErrClosed

	}
	channel, err := r.conn.Channel()
	if err != nil {
		r.log.Error("Failed to open a channel", err)
		return err
	}
	r.channel = channel
	r.log.Info("RabbitMQ channel initialized successfull")

	err = channel.ExchangeDeclare(
		"ride_topic",
		"topic",
		true,
		false,
		false,
		false,
		nil,
	)
	if err != nil {
		r.log.Error("Failed to declare ride_topic exchange", err)
		return err
	}
	err = channel.ExchangeDeclare(
		"driver_topic",
		"topic",
		true,
		false,
		false,
		false,
		nil,
	)
	if err != nil {
		r.log.Error("Failed to declare ride topic exchange", err)
		return err
	}
	err = channel.ExchangeDeclare(
		"location_fanout",
		"fanout",
		true,
		false,
		false,
		false,
		nil,
	)
	if err != nil {
		r.log.Error("Failed to declare loacltion fanout topic", err)
		return err
	}
	r.log.Info("RabbitMQ exchanges declared successfully (ride_topic, driver_topic, location_fanout)")

	return nil
}

func (r *RabbitMQService) reconnectMonitor() {
	closeErrors := make(chan *amqp091.Error)
	if r.conn != nil {
		closeErrors = r.conn.NotifyClose(closeErrors)
	}
	err := <-closeErrors
	r.isConnected = false
	if err != nil {
		r.log.Error("RabbitMQ connection dropped, attempting to reconnect...", err)
	} else {
		r.log.Info("RabbitMQ connection closed gracefully")
		return
	}
	for {
		time.Sleep(5 * time.Second)
		if r.Connect() == nil {
			r.log.Info("RabbitMQ reconnected successfully")
			return
		}
		r.log.Error("RabbitMQ reconnection failed, retrying in 5 seconds...", err)
	}
}

func (r *RabbitMQService) Publish(exchange, routingKey string, body []byte) error {
	if !r.isConnected || r.channel == nil {
		r.log.Error("Cannot publish, RabbitMQ is not connected or channel is nil", amqp091.ErrClosed)
		return amqp091.ErrClosed
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	err := r.channel.PublishWithContext(
		ctx,
		exchange,
		routingKey,
		false,
		false,
		amqp091.Publishing{
			ContentType: "application/json",
			Body:        body,
			Timestamp:   time.Now(),
		},
	)
	if err != nil {
		r.log.Error("Failed to publish message", err, logger.F("exchange", exchange), logger.F("routing_key", routingKey))
		return err
	}
	r.log.Info("Message published successfully", logger.F("exchange", exchange), logger.F("routing_key", routingKey))

	return err
}

func (r *RabbitMQService) GetChannel() *amqp091.Channel {
	return r.channel
}

func (r *RabbitMQService) Close() {
	if r.conn == nil {
		if r.channel != nil {
			err := r.channel.Close()
			if err != nil && err != amqp091.ErrClosed {
				r.log.Error("Error closing RabbitMQ channel", err)
			}
		}
		err := r.channel.Close()
		if err != nil && err != amqp091.ErrClosed {
			r.log.Error("Error closing RabbitMQ connection", err)
		}
		r.isConnected = false
		r.log.Info("RabbitMQ connection closed")
	}
}

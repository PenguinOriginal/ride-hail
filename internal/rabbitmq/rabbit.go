package rabbitmq

import (
	"context"
	"time"

	"ride-hail/internal/config"
	"ride-hail/internal/logger"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rabbitmq/amqp091-go"
)

type RabbitMQService struct {
	cfg         *config.Config
	log         *logger.Logger
	conn        *amqp091.Connection
	channel     *amqp091.Channel
	db          *pgxpool.Pool
	isConnected bool
}

func NewRabbitMQService(cfg *config.Config, log *logger.Logger, db *pgxpool.Pool) *RabbitMQService {
	return &RabbitMQService{
		cfg: cfg,
		log: log.WithAction("rabbitmq_service"),
		db:  db,
	}
}

func (r *RabbitMQService) Connect() error {
	r.log.Info("Attempting to connect to RabbitMQ...")

	for i := 0; i < 5; i++ {
		conn, err := amqp091.Dial(r.cfg.RabbitMQURL())
		if err == nil {
			r.conn = conn
			r.isConnected = true
			r.log.Info("Successfully connected to RabbitMQ", logger.F("host", r.cfg.RBHost))

			go r.reconnectMonitor()

			if err := r.initChannel(); err != nil {
				return err
			}
			// ✅ Запуск авто-реконнекта
			r.autoReconnect()
			return nil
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
	r.log.Info("RabbitMQ channel initialized successfully")

	// Declare exchanges
	exchanges := []struct {
		name string
		typ  string
	}{
		{"ride_topic", "topic"},
		{"driver_topic", "topic"},
		{"location_fanout", "fanout"},
	}

	for _, ex := range exchanges {
		err = channel.ExchangeDeclare(
			ex.name,
			ex.typ,
			true,
			false,
			false,
			false,
			nil,
		)
		if err != nil {
			r.log.Error("Failed to declare exchange", err, logger.F("exchange", ex.name))
			return err
		}
	}

	r.log.Info("RabbitMQ exchanges declared successfully")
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

func (r *RabbitMQService) autoReconnect() {
	go func() {
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			if r.conn == nil || r.conn.IsClosed() {
				r.log.Error("RabbitMQ connection lost, attempting reconnect", nil)
				if err := r.Connect(); err != nil {
					r.log.Error("RabbitMQ reconnect failed", err)
				} else {
					r.log.Info("RabbitMQ reconnected successfully")
				}
			}
		}
	}()
}

func (r *RabbitMQService) Publish(exchange, routingKey string, body []byte) error {
	if !r.isConnected || r.channel == nil {
		r.log.Error("Cannot publish, RabbitMQ is not connected", amqp091.ErrClosed)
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
		r.log.Error("Failed to publish message", err,
			logger.F("exchange", exchange),
			logger.F("routing_key", routingKey))
		return err
	}
	r.log.Info("Message published successfully",
		logger.F("exchange", exchange),
		logger.F("routing_key", routingKey))

	return nil
}

func (r *RabbitMQService) GetChannel() *amqp091.Channel {
	return r.channel
}

func (r *RabbitMQService) Close() {
	if r.conn != nil {
		if r.channel != nil {
			err := r.channel.Close()
			if err != nil && err != amqp091.ErrClosed {
				r.log.Error("Error closing RabbitMQ channel", err)
			}
		}
		err := r.conn.Close()
		if err != nil && err != amqp091.ErrClosed {
			r.log.Error("Error closing RabbitMQ connection", err)
		}
		r.isConnected = false
		r.log.Info("RabbitMQ connection closed")
	}
}

func (r *RabbitMQService) DeclareQueue(name string, durable, autoDelete, exclusive, noWait bool, args amqp091.Table) error {
	if !r.isConnected || r.channel == nil {
		return amqp091.ErrClosed
	}

	_, err := r.channel.QueueDeclare(name, durable, autoDelete, exclusive, noWait, args)
	if err != nil {
		r.log.Error("Failed to declare queue", err, logger.F("queue", name))
		return err
	}

	r.log.Info("Queue declared successfully", logger.F("queue", name))
	return nil
}

func (r *RabbitMQService) BindQueue(queueName, routingKey, exchange string, noWait bool, args amqp091.Table) error {
	if !r.isConnected || r.channel == nil {
		return amqp091.ErrClosed
	}

	err := r.channel.QueueBind(queueName, routingKey, exchange, noWait, args)
	if err != nil {
		r.log.Error("Failed to bind queue", err,
			logger.F("queue", queueName),
			logger.F("exchange", exchange),
			logger.F("routing_key", routingKey))
		return err
	}

	r.log.Info("Queue bound successfully",
		logger.F("queue", queueName),
		logger.F("exchange", exchange),
		logger.F("routing_key", routingKey))
	return nil
}

func (r *RabbitMQService) ConsumeMessages(queueName, consumer string, autoAck, exclusive, noLocal, noWait bool, args amqp091.Table) (<-chan amqp091.Delivery, error) {
	if !r.isConnected || r.channel == nil {
		return nil, amqp091.ErrClosed
	}

	msgs, err := r.channel.Consume(queueName, consumer, autoAck, exclusive, noLocal, noWait, args)
	if err != nil {
		r.log.Error("Failed to start consuming", err, logger.F("queue", queueName))
		return nil, err
	}

	r.log.Info("Started consuming messages", logger.F("queue", queueName))
	return msgs, nil
}

func (r *RabbitMQService) SetDB(db *pgxpool.Pool) {
	r.db = db
}

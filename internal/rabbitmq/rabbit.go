package rabbitmq

import (
	"context"
	"sync"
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
	mu          sync.RWMutex // Добавлен мьютекс для защиты conn и channel
}

func NewRabbitMQService(cfg *config.Config, log *logger.Logger, db *pgxpool.Pool) *RabbitMQService {
	return &RabbitMQService{
		cfg: cfg,
		log: log.WithAction("rabbitmq_service"),
		db:  db,
	}
}

func (r *RabbitMQService) Connect() error {
	// Используем Lock для записи (изменение состояния соединения)
	r.mu.Lock()
	defer r.mu.Unlock()

	r.log.Info("Attempting to connect to RabbitMQ...")

	for i := 0; i < 5; i++ {
		conn, err := amqp091.Dial(r.cfg.RabbitMQURL())
		if err == nil {
			r.conn = conn
			r.isConnected = true
			r.log.Info("Successfully connected to RabbitMQ", logger.F("host", r.cfg.RBHost))

			// Запускаем монитор в отдельной горутине (он сам будет брать блокировки когда нужно)
			go r.reconnectMonitor()

			if err := r.initChannelUnsafe(); err != nil { // Используем внутренний метод без лока
				return err
			}
			// Запуск авто-реконнекта
			r.autoReconnect()
			return nil
		}
		r.log.Error("Failed to connect to RabbitMQ, retrying...", err, logger.F("attempt", i+1))
		time.Sleep(5 * time.Second)
	}
	return amqp091.ErrClosed
}

// initChannelUnsafe инициализирует канал, предполагая, что блокировка уже взята вызывающим кодом
func (r *RabbitMQService) initChannelUnsafe() error {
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
	// Получаем канал уведомлений. Нам нужен Read Lock чтобы безопасно прочитать r.conn
	r.mu.RLock()
	if r.conn == nil {
		r.mu.RUnlock()
		return
	}
	closeErrors := r.conn.NotifyClose(make(chan *amqp091.Error))
	r.mu.RUnlock()

	err := <-closeErrors

	// Соединение упало, теперь нужен Write Lock чтобы обновить статус
	r.mu.Lock()
	r.isConnected = false
	r.mu.Unlock()

	if err != nil {
		r.log.Error("RabbitMQ connection dropped, attempting to reconnect...", err)
	} else {
		r.log.Info("RabbitMQ connection closed gracefully")
		return
	}

	// Пытаемся переподключиться (Connect сам возьмет Lock)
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
			r.mu.RLock()
			closed := r.conn == nil || r.conn.IsClosed()
			r.mu.RUnlock()

			if closed {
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
	// Используем RLock для чтения (публикации)
	r.mu.RLock()
	defer r.mu.RUnlock()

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
	// Убрал лог Info для каждого сообщения, чтобы не засорять логи под нагрузкой,
	// но можно вернуть, если нужно.
	return nil
}

func (r *RabbitMQService) Close() {
	r.mu.Lock()
	defer r.mu.Unlock()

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

// Остальные методы (DeclareQueue, BindQueue, ConsumeMessages)
// тоже должны использовать r.mu.RLock() / r.mu.RUnlock()

func (r *RabbitMQService) DeclareQueue(name string, durable, autoDelete, exclusive, noWait bool, args amqp091.Table) error {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if !r.isConnected || r.channel == nil {
		return amqp091.ErrClosed
	}

	_, err := r.channel.QueueDeclare(name, durable, autoDelete, exclusive, noWait, args)
	if err != nil {
		r.log.Error("Failed to declare queue", err, logger.F("queue", name))
		return err
	}
	return nil
}

func (r *RabbitMQService) BindQueue(queueName, routingKey, exchange string, noWait bool, args amqp091.Table) error {
	r.mu.RLock()
	defer r.mu.RUnlock()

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
	return nil
}

func (r *RabbitMQService) ConsumeMessages(queueName, consumer string, autoAck, exclusive, noLocal, noWait bool, args amqp091.Table) (<-chan amqp091.Delivery, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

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


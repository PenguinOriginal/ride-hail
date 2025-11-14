package database

import (
	"context"
	"time"

	"ride-hail/internal/config"
	"ride-hail/internal/logger"

	"github.com/jackc/pgx/v5/pgxpool"
)

type DB struct {
	Pool *pgxpool.Pool
	Log  logger.Logger
}

func NewDB(cfg *config.Config, log *logger.Logger) (*DB, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	connString := cfg.DatabaseURL()

	dbConfig, err := pgxpool.ParseConfig(connString)
	if err != nil {
		log.Error("Failed to parse database config string", err, logger.F("conn_string", connString))
		return nil, err
	}
	pool, err := pgxpool.NewWithConfig(ctx, dbConfig)
	if err != nil {
		log.Error("Error create new database connect", err, logger.F("db_name", cfg.DBName))
		return nil, err
	}

	if err := pool.Ping(ctx); err != nil {
		log.Error("Failed to ping database", err, logger.F("db_ping", cfg.DBName))
		return nil, err
	}

	log.Info("Successfully connected and pinged database",
		logger.F("db_host", cfg.DBHost),
		logger.F("max_conns", dbConfig.MaxConns))

	db := &DB{
		Pool: pool,
		Log:  *log.WithAction("database_pool"),
	}

	// Автоматический реконнект
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			ctxCheck, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			if err := db.Pool.Ping(ctxCheck); err != nil {
				db.Log.Error("Lost connection to database, attempting reconnect", err)
				newPool, err := pgxpool.NewWithConfig(context.Background(), dbConfig)
				if err == nil {
					db.Pool.Close()
					db.Pool = newPool
					db.Log.Info("Database pool reconnected successfully")
				} else {
					db.Log.Error("Failed to reconnect database pool", err)
				}
			}
			cancel()
		}
	}()

	return db, nil
}

func (d *DB) Close() {
	if d.Pool != nil {
		d.Pool.Close()
		d.Log.Info("Database connection pool closed successfully")
	}
}

func (d *DB) HealthCheck(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	if err := d.Pool.Ping(ctx); err != nil {
		d.Log.Error("Database health check failed", err)
		return err
	}
	return nil
}

func (d *DB) GetPool() *pgxpool.Pool {
	return d.Pool
}

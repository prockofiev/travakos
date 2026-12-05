package database

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

type DB struct {
	Pool *pgxpool.Pool
	ctx  context.Context
}

func (db *DB) Init(ctx context.Context) error {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		return fmt.Errorf("Не задана переменная DATABASE_URL")
	}

	db.ctx = ctx
	err := db.Connect(dbURL)

	if err != nil {
		return fmt.Errorf("Ошибка подключения к БД: %w", err)
	}

	fmt.Println("Подключение к БД выполнено.")

	err = db.Migrate(dbURL)

	if err != nil {
		return fmt.Errorf("Ошибка выполнения миграций: %w", err)
	}

	fmt.Println("Миграции применены.")

	return nil
}

func (db *DB) Connect(dbURL string) error {
	pool, err := pgxpool.New(db.ctx, dbURL)
	if err != nil {
		return fmt.Errorf("ошибка создания пула: %w", err)
	}

	db.Pool = pool
	pingCtx, cancel := context.WithTimeout(db.ctx, 5*time.Second)
	defer cancel()

	if err := db.Pool.Ping(pingCtx); err != nil {
		db.Close()
		return fmt.Errorf("БД недоступна: %w", err)
	}

	return nil
}

func (db *DB) Migrate(dbURL string) error {
	sqlDB, err := sql.Open("pgx", dbURL)
	if err != nil {
		return fmt.Errorf("ошибка открытия соединения для миграций: %w", err)
	}
	defer sqlDB.Close()

	if err := sqlDB.PingContext(db.ctx); err != nil {
		return fmt.Errorf("БД недоступна для миграций: %w", err)
	}

	if err := goose.SetDialect("postgres"); err != nil {
		return fmt.Errorf("ошибка настройки Goose: %w", err)
	}

	if err := goose.UpContext(db.ctx, sqlDB, "migrations"); err != nil {
		return fmt.Errorf("ошибка применения миграций: %w", err)
	}

	return nil
}

func (db *DB) Close() {
	db.Pool.Close()
}

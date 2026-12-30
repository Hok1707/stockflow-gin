package stockflow

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

func openDatabase(ctx context.Context) (*pgxpool.Pool, error) {
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, errors.New("cannot load .env")
	}
	password := os.Getenv("POSTGRES_PASSWORD")
	if password == "" {
		return nil, errors.New("set POSTGRES_PASSWORD or run from the stockflow directory with .env")
	}
	// These local-only connection settings match compose.yaml and the Goose script.
	cfg, err := pgxpool.ParseConfig("host=127.0.0.1 port=15432 user=stockflow dbname=stockflow sslmode=disable")
	if err != nil {
		return nil, errors.New("invalid PostgreSQL configuration")
	}
	cfg.ConnConfig.Password = password
	cfg.MaxConns = 5
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("create connection pool: %w", err)
	}

	// Constructing a pool alone does not verify that PostgreSQL is reachable.
	check, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.Ping(check); err != nil {
		pool.Close()
		return nil, fmt.Errorf("connect to local StockFlow database: %w", err)
	}
	return pool, nil
}

func readiness(ping func(context.Context) error) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		if err := ping(ctx); err != nil {
			failure(c, http.StatusServiceUnavailable, apiError{Code: "DATABASE_UNAVAILABLE", Message: "Database unavailable"})
			return
		}
		success(c, http.StatusOK, "Service ready", gin.H{"database": "ok"})
	}
}

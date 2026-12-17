package backend

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func port(key string, fallback int) (int, error) {
	s, set := os.LookupEnv(key)
	if !set {
		return fallback, nil
	}
	n, err := strconv.ParseUint(s, 10, 16)
	if err != nil || n == 0 {
		return 0, fmt.Errorf("%s must be a port in 1..65535", key)
	}
	return int(n), nil
}

func ListenAddress() (string, error) {
	p, err := port("ROCHAIN_HTTP_PORT", 8080)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("127.0.0.1:%d", p), nil
}

// Open creates a lazy pool so the API can start even during a database outage.
func Open(ctx context.Context) (*pgxpool.Pool, error) {
	p, err := port("ROCHAIN_DB_PORT", 55432)
	if err != nil {
		return nil, err
	}
	password := os.Getenv("ROCHAIN_DB_PASSWORD")
	if password == "" {
		return nil, errors.New("ROCHAIN_DB_PASSWORD required")
	}
	cfg, err := pgxpool.ParseConfig(fmt.Sprintf(
		"host=127.0.0.1 port=%d user=rochain_local dbname=postgres sslmode=disable", p))
	if err != nil {
		return nil, errors.New("invalid local PostgreSQL configuration")
	}
	cfg.ConnConfig.Password = password
	cfg.ConnConfig.ConnectTimeout = time.Second
	cfg.MaxConns = 4
	return pgxpool.NewWithConfig(ctx, cfg)
}

// Seed is explicit and separate from migrations. Never reset an existing economy.
func Seed(ctx context.Context, db *pgxpool.Pool) (int64, error) {
	tag, err := db.Exec(ctx, `INSERT INTO economies(economy_id, display_name)
        VALUES ('eco_01', 'Sandbox A'), ('eco_02', 'Sandbox B')
        ON CONFLICT (economy_id) DO NOTHING`)
	return tag.RowsAffected(), err
}

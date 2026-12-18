// Package integrity audits one economy without mutating its projections.
package integrity

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"rochain/internal/assets"
	"rochain/internal/coins"
)

func Check(ctx context.Context, db *pgxpool.Pool, eco string) error {
	return CheckEnvironment(ctx, db, eco, "development")
}

func CheckEnvironment(ctx context.Context, db *pgxpool.Pool, eco, environment string) error {
	opts := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	return pgx.BeginTxFunc(ctx, db, opts, func(tx pgx.Tx) error {
		var exists bool
		err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM economies WHERE economy_id=$1 AND environment=$2)", eco, environment).Scan(&exists)
		if err != nil {
			return err
		}
		if !exists {
			return errors.New("unknown economy in requested environment")
		}
		if err := coins.Check(ctx, tx, eco); err != nil {
			return err
		}
		return assets.Check(ctx, tx, eco)
	})
}

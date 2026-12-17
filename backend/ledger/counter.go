package ledger

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"

	"github.com/jackc/pgx/v5"
)

const CounterLimit int64 = 1000000

// Increment is a disposable example of a single-stream command.
func Increment(ctx context.Context, tx pgx.Tx, economy, op string, actor, amount int64) (json.RawMessage, error) {
	return increment(ctx, tx, economy, op, actor, amount, nil)
}

// Reward binds the one-point test effect to the exact authorized lease.
func Reward(ctx context.Context, tx pgx.Tx, economy, op string, actor int64, instance, lease string) (json.RawMessage, error) {
	return increment(ctx, tx, economy, op, actor, 1, []string{instance, lease})
}

func increment(ctx context.Context, tx pgx.Tx, economy, op string, actor, amount int64, proof []string) (json.RawMessage, error) {
	if amount <= 0 {
		return nil, errors.New("invalid amount")
	}
	c := Command{Economy: economy, Operation: op, Action: "counter.increment", Actor: actor,
		Terms: append([]string{strconv.FormatInt(amount, 10)}, proof...)}
	stream := "counter/" + strconv.FormatInt(actor, 10)
	return Execute(ctx, tx, c, []string{stream}, func(inner pgx.Tx) (Outcome, error) {
		if _, err := inner.Exec(ctx, `INSERT INTO test_counters(economy_id,actor_id,value)
            VALUES($1,$2,0) ON CONFLICT DO NOTHING`, economy, actor); err != nil {
			return Outcome{}, err
		}
		var current int64
		err := inner.QueryRow(ctx, `SELECT value FROM test_counters
            WHERE economy_id=$1 AND actor_id=$2 FOR UPDATE`, economy, actor).Scan(&current)
		if err != nil {
			return Outcome{}, err
		}
		if amount > CounterLimit-current {
			return Outcome{Rejection: "COUNTER_LIMIT"}, nil
		}
		next := current + amount
		_, err = inner.Exec(ctx, `UPDATE test_counters SET value=$3 WHERE economy_id=$1 AND actor_id=$2`, economy, actor, next)
		return Outcome{Fields: map[string]string{"value": strconv.FormatInt(next, 10)}}, err
	})
}

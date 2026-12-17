package market

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"rochain/backend/ledger"
)

// Step closes one unsafe order or matches one serial. All progress is in SQL.
// Rebuild the earliest crossing from durable arrival order, then price/time.
func Step(ctx context.Context, db *pgxpool.Pool, e string) (bool, error) {
	worked := false
	err := ledger.Transact(ctx, db, func(tx pgx.Tx) error {
		worked = false
		if err := lock(ctx, tx, e); err != nil {
			return err
		}
		if done, err := closeDue(ctx, tx, e); err != nil || done {
			worked = done
			return err
		}
		if err := notify(ctx, tx, e); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, "SELECT id FROM market_orders WHERE economy_id=$1 AND state='active' AND side<>'locked' ORDER BY seq", e)
		if err != nil {
			return err
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		for _, id := range ids {
			o, err := read(ctx, tx, e, id)
			if err != nil {
				return err
			}
			_, err = o.check(ctx, tx, e)
			var d denial
			if errors.As(err, &d) {
				worked = true
				_, err = Run(ctx, tx, e, o.Actor, sub(id, "end"), "expire", Fields{"order": id})
				return err
			}
			if err != nil {
				return err
			}
		}
		var ask, bid string
		var buyer int64
		err = tx.QueryRow(ctx, `SELECT a.id,b.id,b.actor_id FROM market_orders a JOIN market_orders b
 USING(economy_id,definition_id,trait)
 WHERE a.economy_id=$1 AND a.side='ask' AND b.side='bid' AND a.state='active' AND b.state='active'
 AND a.price<=b.price AND a.actor_id<>b.actor_id
 ORDER BY greatest(a.seq,b.seq),a.price,b.price DESC,a.seq,b.seq LIMIT 1`, e).Scan(&ask, &bid, &buyer)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		raw, err := Run(ctx, tx, e, buyer, sub(ask, "match/"+bid), "match", Fields{"order": ask, "bid": bid})
		if err != nil {
			return err
		}
		var r Fields
		if err = json.Unmarshal(raw, &r); err != nil {
			return err
		}
		if r["status"] != "committed" {
			return errors.New("match failed revalidation")
		}
		worked = true
		return nil
	})
	return worked && err == nil, err
}

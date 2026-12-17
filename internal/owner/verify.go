package owner

import (
	"context"
	"crypto/sha256"
	"fmt"
	"github.com/jackc/pgx/v5"
	"rochain/backend/ledger"
)

// Check all chains in one stable snapshot and bind the private JSON to its committed digest.
func (c *console) verifyStreams(ctx context.Context, e string) error {
	return pgx.BeginTxFunc(ctx, c.db, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT economy_id,stream_id,sequence,head_hash FROM ledger_streams WHERE economy_id=$1", e)
		if err != nil {
			return err
		}
		heads, err := pgx.CollectRows(rows, pgx.RowToStructByPos[ledger.Head])
		if err != nil {
			return err
		}
		var records int
		for _, h := range heads {
			events, err := ledger.Events(ctx, tx, e, h.Stream)
			if err != nil {
				return err
			}
			bodies, err := ledger.Verify(h, events)
			if err != nil {
				return err
			}
			if h.Stream != "owner/records" {
				continue
			}
			for _, b := range bodies {
				var id, value string
				err = tx.QueryRow(ctx, "SELECT target,after_value FROM owner_changes WHERE economy_id=$1 AND operation=$2 AND action='record'", e, b.Result["operationId"]).Scan(&id, &value)
				digest := fmt.Sprintf("%x", sha256.Sum256([]byte(value)))
				if err != nil || b.Action != "owner.record" || len(b.Terms) != 2 || b.Terms[0] != id || b.Terms[1] != digest || b.Result["digest"] != digest {
					return invalid
				}
				records++
			}
		}
		var count int
		if err = tx.QueryRow(ctx, "SELECT count(*) FROM owner_changes WHERE economy_id=$1 AND action='record'", e).Scan(&count); err != nil {
			return err
		}
		if count != records {
			return invalid
		}
		return nil
	})
}

package assets

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"rochain/backend/ledger"
)

// Check compares the entire asset projection to the ledger in the caller's
// read-only snapshot. It never repairs or reissues a missing asset.
func Check(ctx context.Context, tx pgx.Tx, eco string) error {
	type catalogRow struct {
		definition    string
		issued, limit int64
	}
	rows, err := tx.Query(ctx, "SELECT definition_id,issued,coalesce(lifetime_cap,0) FROM asset_catalog WHERE economy_id=$1 ORDER BY definition_id", eco)
	if err != nil {
		return err
	}
	definitions, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (catalogRow, error) {
		var d catalogRow
		err := row.Scan(&d.definition, &d.issued, &d.limit)
		return d, err
	})
	if err != nil {
		return err
	}
	for _, d := range definitions {
		items := make(map[string]itemState)
		head := ledger.Head{Economy: eco, Stream: stream(d.definition)}
		var supply Supply
		err := tx.QueryRow(ctx, "SELECT sequence,head_hash FROM ledger_streams WHERE economy_id=$1 AND stream_id=$2", eco, head.Stream).Scan(&head.Sequence, &head.Hash)
		if err == nil {
			events, err := ledger.Events(ctx, tx, eco, head.Stream)
			if err != nil {
				return err
			}
			supply, err = replay(head, events, d.definition, items)
			if err != nil {
				return err
			}
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if supply.Issued != d.issued || (d.limit > 0 && d.issued > d.limit) {
			return errors.New("asset supply drift")
		}
		err = checkItems(ctx, tx, eco, d.definition, items)
		if err != nil {
			return err
		}
	}
	var mismatch bool
	err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM asset_budgets b WHERE b.economy_id=$1
        AND b.used<>(SELECT count(*) FROM asset_instances i WHERE i.economy_id=b.economy_id
        AND i.definition_id=b.definition_id AND i.issuer_id=b.issuer_id))`, eco).Scan(&mismatch)
	if err != nil {
		return err
	}
	if mismatch {
		return errors.New("asset allowance drift")
	}
	return checkCraft(ctx, tx, eco)
}

func checkItems(ctx context.Context, tx pgx.Tx, eco, def string, items map[string]itemState) error {
	rows, err := tx.Query(ctx, `SELECT instance_id,coalesce(holder_id::text,''),version,custody,serial::text,
        definition_version::text,issuer_id,source_event,reward_slot::text,minted_to::text,mint_operation
        FROM asset_instances WHERE economy_id=$1 AND definition_id=$2`, eco, def)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, custody string
		var actual itemState
		if err := rows.Scan(&id, &actual.holder, &actual.version, &custody, &actual.serial, &actual.revision,
			&actual.issuer, &actual.source, &actual.slot, &actual.mintedTo, &actual.operation); err != nil {
			return err
		}
		actual.closed = custody != "held"
		expected, ok := items[id]
		if !ok || actual != expected || (custody == "burned") != (actual.holder == "") {
			return errors.New("asset custody or provenance mismatch")
		}
		delete(items, id)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(items) != 0 {
		return errors.New("missing asset instance")
	}
	return nil
}

package assets

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"rochain/backend/ledger"
	"strings"
)

// Replay transformations in commit order. A consumed serial can never be born later.
func checkCraft(ctx context.Context, tx pgx.Tx, e string) error {
	h := ledger.Head{Economy: e, Stream: "craft/units"}
	var remaining int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM craft_units WHERE economy_id=$1", e).Scan(&remaining); err != nil {
		return err
	}
	err := tx.QueryRow(ctx, "SELECT sequence,head_hash FROM ledger_streams WHERE economy_id=$1 AND stream_id=$2", e, h.Stream).Scan(&h.Sequence, &h.Hash)
	if errors.Is(err, pgx.ErrNoRows) && remaining == 0 {
		return nil
	}
	if err != nil {
		return err
	}
	events, err := ledger.Events(ctx, tx, e, h.Stream)
	if err != nil {
		return err
	}
	bodies, err := ledger.Verify(h, events)
	if err != nil {
		return err
	}
	drift := errors.New("craft lineage drift")
	spent := map[string]bool{}
	for _, b := range bodies {
		if b.Result["status"] == "rejected" {
			continue
		}
		if len(b.Terms) < 5 || len(b.Terms)%2 != 1 {
			return drift
		}
		var inputs, outputs []string
		err = tx.QueryRow(ctx, `SELECT array_agg(u.instance_id ORDER BY u.slot) FILTER(WHERE NOT u.output),
 array_agg(u.instance_id ORDER BY u.slot) FILTER(WHERE u.output)
 FROM craft_units u JOIN asset_instances i USING(economy_id,instance_id)
 JOIN craft_recipes r USING(economy_id)
 WHERE u.economy_id=$1 AND u.operation_id=$2 AND r.recipe=$3 AND r.revision::text=$4 AND r.issuer=$5
 AND ((u.output AND i.source_event=$6 AND i.reward_slot=u.slot AND i.definition_id=r.product AND i.definition_version=r.product_version AND i.issuer_id=r.issuer)
 OR (NOT u.output AND i.custody='burned' AND i.definition_id=r.material AND i.definition_version=r.material_version))
 GROUP BY r.consume,r.produce HAVING count(*) FILTER(WHERE u.output)=r.produce AND count(*) FILTER(WHERE NOT u.output)=r.consume`, e, b.Result["operationId"], b.Terms[0], b.Terms[1], b.Terms[2], b.Result["transactionId"]).Scan(&inputs, &outputs)
		if err != nil {
			return err
		}
		if len(inputs)*2+3 != len(b.Terms) || strings.Join(outputs, ",") != b.Result["outputs"] {
			return drift
		}
		for i, id := range inputs {
			if spent[id] || b.Terms[3+2*i] != id {
				return drift
			}
			spent[id] = true
		}
		for _, id := range outputs {
			if spent[id] {
				return drift
			}
		}
		remaining -= len(inputs) + len(outputs)
	}
	if remaining != 0 {
		return drift
	}
	return nil
}

package ledger

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"slices"

	"github.com/jackc/pgx/v5"
)

var ErrConflict = errors.New("operation already bound to another actor or intent")
var errReject = errors.New("roll back rejected effects")

// A nonempty rejection code discards the savepoint's writes but finalizes the
// command. Ordinary errors instead roll back the entire outer transaction.
type Outcome struct {
	Rejection string
	Fields    map[string]string
}

func Receipt(ctx context.Context, tx pgx.Tx, economy, op string, actor int64) (json.RawMessage, error) {
	var result json.RawMessage
	err := tx.QueryRow(ctx, `SELECT result FROM operation_receipts
        WHERE economy_id=$1 AND operation_id=$2 AND actor_id=$3`, economy, op, actor).Scan(&result)
	return result, err
}

// Execute runs inside Transact after authorization. Never expose the returned
// bytes until Transact reports a successful commit.
func Execute(ctx context.Context, tx pgx.Tx, c Command, streams []string, apply func(pgx.Tx) (Outcome, error)) (json.RawMessage, error) {
	return ExecuteWithID(ctx, tx, c, streams, func(inner pgx.Tx, _ string) (Outcome, error) { return apply(inner) })
}

// ExecuteWithID passes the claim's transaction ID to dependent journal legs.
// The ID, receipt, events and all writes share the caller's commit boundary.
func ExecuteWithID(ctx context.Context, tx pgx.Tx, c Command, streams []string, apply func(pgx.Tx, string) (Outcome, error)) (json.RawMessage, error) {
	if len(streams) == 0 || c.Action == "" {
		return nil, errors.New("action and stream required")
	}
	intent := c.Digest()
	var transaction string
	err := tx.QueryRow(ctx, `INSERT INTO command_claims(economy_id,operation_id,actor_id,encoding_version,intent_hash)
        VALUES($1,$2,$3,$4,$5) ON CONFLICT(economy_id,operation_id) DO NOTHING
        RETURNING transaction_id::text`, c.Economy, c.Operation, c.Actor, Version, intent).Scan(&transaction)
	if errors.Is(err, pgx.ErrNoRows) {
		// The unique index waited for any other claimant. Under READ COMMITTED
		// this next statement sees its finalized receipt, or a scope mismatch.
		var matches bool
		err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM command_claims
            WHERE economy_id=$1 AND operation_id=$2 AND actor_id=$3 AND intent_hash=$4 AND encoding_version=$5)`,
			c.Economy, c.Operation, c.Actor, intent, Version).Scan(&matches)
		if err != nil {
			return nil, err
		}
		if !matches {
			return nil, ErrConflict
		}
		return Receipt(ctx, tx, c.Economy, c.Operation, c.Actor)
	}
	if err != nil {
		return nil, err
	}

	order := slices.Clone(streams)
	slices.Sort(order)
	var events []Event
	for _, stream := range slices.Compact(order) {
		e := Event{Economy: c.Economy, Stream: stream, Transaction: transaction, ID: rand.Text(), Version: Version}
		if _, err = tx.Exec(ctx, `INSERT INTO ledger_streams(economy_id,stream_id) VALUES($1,$2)
            ON CONFLICT DO NOTHING`, c.Economy, stream); err != nil {
			return nil, err
		}
		err = tx.QueryRow(ctx, `SELECT sequence+1,head_hash FROM ledger_streams
            WHERE economy_id=$1 AND stream_id=$2 FOR UPDATE`, c.Economy, stream).Scan(&e.Sequence, &e.Previous)
		if err != nil {
			return nil, err
		}
		events = append(events, e)
	}
	var out Outcome
	err = pgx.BeginFunc(ctx, tx, func(savepoint pgx.Tx) error {
		var applyErr error
		out, applyErr = apply(savepoint, transaction)
		if applyErr != nil {
			return applyErr
		}
		if out.Rejection != "" {
			return errReject
		}
		return nil
	})
	if err != nil && !errors.Is(err, errReject) {
		return nil, err
	}

	result := map[string]string{"operationId": c.Operation, "transactionId": transaction, "status": "committed"}
	if out.Rejection != "" {
		result["status"], result["code"] = "rejected", out.Rejection
	} else {
		for k, v := range out.Fields {
			if _, reserved := result[k]; reserved {
				return nil, errors.New("reserved receipt field")
			}
			result[k] = v
		}
	}
	payload, err := json.Marshal(Body{c.Action, c.Terms, intent, result})
	if err != nil {
		return nil, err
	}
	for _, e := range events {
		if err := e.append(ctx, tx, payload); err != nil {
			return nil, err
		}
	}
	var final json.RawMessage
	err = tx.QueryRow(ctx, `INSERT INTO operation_receipts(economy_id,operation_id,actor_id,transaction_id,result)
        VALUES($1,$2,$3,$4,$5) RETURNING result`, c.Economy, c.Operation, c.Actor, transaction, result).Scan(&final)
	return final, err
}

func (e Event) append(ctx context.Context, tx pgx.Tx, payload []byte) error {
	e.PayloadHash = hash("rochain/payload/v1", string(payload))
	e.Hash = e.digest()
	_, err := tx.Exec(ctx, `INSERT INTO ledger_events(economy_id,stream_id,sequence,event_id,
        transaction_id,encoding_version,previous_hash,payload,payload_hash,event_hash)
        VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		e.Economy, e.Stream, e.Sequence, e.ID, e.Transaction, e.Version, e.Previous, payload, e.PayloadHash, e.Hash)
	if err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `UPDATE ledger_streams SET sequence=$3,head_hash=$4
        WHERE economy_id=$1 AND stream_id=$2 AND sequence=$3-1 AND head_hash=$5`,
		e.Economy, e.Stream, e.Sequence, e.Hash, e.Previous)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return errors.New("stream head changed")
	}
	_, err = tx.Exec(ctx, "INSERT INTO ledger_outbox(economy_id,event_id) VALUES($1,$2)", e.Economy, e.ID)
	return err
}

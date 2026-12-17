package ledger

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Head struct {
	Economy, Stream string
	Sequence        int64
	Hash            string
}

const columns = `e.economy_id,e.stream_id,e.sequence,e.event_id,e.transaction_id::text,
    e.encoding_version,e.previous_hash,e.payload,e.payload_hash,e.event_hash`

func readEvent(row pgx.CollectableRow) (Event, error) {
	var e Event
	err := row.Scan(&e.Economy, &e.Stream, &e.Sequence, &e.ID, &e.Transaction,
		&e.Version, &e.Previous, &e.Payload, &e.PayloadHash, &e.Hash)
	return e, err
}

// Load takes a consistent snapshot even while other sessions append.
func Load(ctx context.Context, db *pgxpool.Pool, economy, stream string) (Head, []Event, error) {
	h := Head{Economy: economy, Stream: stream}
	var events []Event
	options := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	err := pgx.BeginTxFunc(ctx, db, options, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT sequence,head_hash FROM ledger_streams
            WHERE economy_id=$1 AND stream_id=$2`, economy, stream).Scan(&h.Sequence, &h.Hash)
		if err != nil {
			return err
		}
		events, err = Events(ctx, tx, economy, stream)
		return err
	})
	return h, events, err
}

// Events requires a consistent snapshot or a locked head. Verify before use.
func Events(ctx context.Context, tx pgx.Tx, economy, stream string) ([]Event, error) {
	rows, err := tx.Query(ctx, `SELECT `+columns+` FROM ledger_events e
        WHERE e.economy_id=$1 AND e.stream_id=$2 ORDER BY e.sequence`, economy, stream)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, readEvent)
}

// Pending and Acknowledge belong to a trusted worker, outside request transactions.
// Leave unacknowledged deliveries pending for redelivery.
func Pending(ctx context.Context, db *pgxpool.Pool, economy string, limit int) ([]Event, error) {
	if limit < 1 || limit > 1000 {
		return nil, errors.New("invalid outbox page size")
	}
	rows, err := db.Query(ctx, `SELECT `+columns+` FROM ledger_outbox o JOIN ledger_events e
        USING(economy_id,event_id) WHERE o.economy_id=$1 AND o.delivered_at IS NULL
        ORDER BY e.stream_id,e.sequence LIMIT $2`, economy, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, readEvent)
}

func Acknowledge(ctx context.Context, db *pgxpool.Pool, economy, id string) error {
	_, err := db.Exec(ctx, `UPDATE ledger_outbox SET delivered_at=clock_timestamp()
        WHERE economy_id=$1 AND event_id=$2 AND delivered_at IS NULL`, economy, id)
	return err
}

// Verify validates the entire stream before returning any projection inputs.
// A caller can supply an independently retained head to detect a shortened tail.
func Verify(expected Head, events []Event) ([]Body, error) {
	prev := genesis
	seen := make(map[string]string)
	var bodies []Body
	for _, e := range events {
		if e.Economy != expected.Economy || e.Stream != expected.Stream || e.Version != Version ||
			e.PayloadHash != hash("rochain/payload/v1", string(e.Payload)) || e.Hash != e.digest() {
			return nil, fmt.Errorf("invalid event at sequence %d", e.Sequence)
		}
		if old, ok := seen[e.ID]; ok {
			if old != e.Hash {
				return nil, errors.New("event ID reused")
			}
			continue
		}
		if e.Sequence != int64(len(bodies))+1 || e.Previous != prev {
			return nil, fmt.Errorf("broken chain at sequence %d", e.Sequence)
		}
		var b Body
		if err := json.Unmarshal(e.Payload, &b); err != nil {
			return nil, err
		}
		canonical, err := json.Marshal(b)
		if err != nil || !bytes.Equal(canonical, e.Payload) || b.Result["transactionId"] != e.Transaction {
			return nil, fmt.Errorf("invalid payload at sequence %d", e.Sequence)
		}
		seen[e.ID], prev = e.Hash, e.Hash
		bodies = append(bodies, b)
	}
	if expected.Sequence != int64(len(bodies)) || expected.Hash != prev {
		return nil, errors.New("stream head mismatch")
	}
	return bodies, nil
}

func ReplayCounter(head Head, events []Event, actor int64) (int64, error) {
	if head.Stream != "counter/"+strconv.FormatInt(actor, 10) {
		return 0, errors.New("wrong actor stream")
	}
	bodies, err := Verify(head, events)
	if err != nil {
		return 0, err
	}
	var value int64
	for _, b := range bodies {
		if b.Action != "counter.increment" || (len(b.Terms) != 1 && !(len(b.Terms) == 3 && b.Terms[0] == "1" && b.Terms[1] != "" && b.Terms[2] != "")) {
			return 0, errors.New("invalid counter intent")
		}
		command := Command{Economy: head.Economy, Operation: b.Result["operationId"], Actor: actor, Action: b.Action, Terms: b.Terms}
		n, err := strconv.ParseInt(b.Terms[0], 10, 64)
		if err != nil || n <= 0 || strconv.FormatInt(n, 10) != b.Terms[0] || command.Digest() != b.IntentHash {
			return 0, errors.New("counter intent mismatch")
		}
		if n > CounterLimit-value {
			if b.Result["status"] != "rejected" || b.Result["code"] != "COUNTER_LIMIT" {
				return 0, errors.New("invalid rejection")
			}
			continue
		}
		value += n
		if b.Result["status"] != "committed" || b.Result["value"] != strconv.FormatInt(value, 10) {
			return 0, errors.New("counter value mismatch")
		}
	}
	return value, nil
}

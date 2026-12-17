package checkpoint

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"rochain/backend/ledger"
	"slices"
	"time"
)

// Worker runs separately from trading. Down simulates an unreachable mock.
type Worker struct {
	DB              *pgxpool.Pool
	Economy, Stream string
	Key             ed25519.PrivateKey
	Down            bool
}
type Status struct{ Published, Pending int64 }

func (w Worker) Status(ctx context.Context) (Status, error) {
	var s Status
	err := w.DB.QueryRow(ctx, `SELECT coalesce(max(c.last_seq),0),s.sequence-coalesce(max(c.last_seq),0)
 FROM ledger_streams s LEFT JOIN local_checkpoints c USING(economy_id,stream_id)
 WHERE s.economy_id=$1 AND s.stream_id=$2 GROUP BY s.sequence`, w.Economy, w.Stream).Scan(&s.Published, &s.Pending)
	return s, err
}
func (w Worker) Genesis() Anchor {
	b, _ := json.Marshal([]string{w.Economy, w.Stream})
	return Anchor{Channel: digest("rochain/channel/v1|" + string(b))}
}

var Offline = errors.New("mock publisher unavailable")

// Step verifies the ledger and every prior batch before extending a stream.
// One range per tick. Repeated deliveries cannot replace a signed range.
func (w Worker) Step(ctx context.Context) (Batch, error) {
	if len(w.Key) != ed25519.PrivateKeySize {
		return Batch{}, Invalid
	}
	h, events, err := ledger.Load(ctx, w.DB, w.Economy, w.Stream)
	if err != nil {
		return Batch{}, err
	}
	if _, err = ledger.Verify(h, events); err != nil {
		return Batch{}, err
	}
	records := make([]string, len(events))
	for i, e := range events {
		records[i] = e.Hash
	}
	a := w.Genesis()
	rows, err := w.DB.Query(ctx, `SELECT first_seq,last_seq,batch FROM local_checkpoints WHERE economy_id=$1 AND stream_id=$2 ORDER BY first_seq`, w.Economy, w.Stream)
	if err != nil {
		return Batch{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var old Batch
		var first, last int64
		if err = rows.Scan(&first, &last, &old); err != nil {
			return Batch{}, err
		}
		if old.Signed.check(w.Key.Public().(ed25519.PublicKey), a) != nil || first != old.Signed.Header.First || last != old.Signed.Header.Last || last > h.Sequence || !slices.Equal(old.Records, records[first-1:last]) {
			return Batch{}, Invalid
		}
		if _, err = old.Prove(first); err != nil {
			return Batch{}, err
		}
		a = old.Signed.Anchor()
	}
	if rows.Err() != nil {
		return Batch{}, rows.Err()
	}
	if a.Last == h.Sequence {
		return Batch{}, nil
	}
	b, err := Build(w.Key, a, records[a.Last:min(h.Sequence, a.Last+Limit)])
	if err != nil {
		return Batch{}, err
	}
	if w.Down {
		return Batch{}, Offline
	}
	tag, err := w.DB.Exec(ctx, "INSERT INTO local_checkpoints VALUES($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING", w.Economy, w.Stream, a.Last+1, b.Signed.Header.Last, b)
	if err != nil || tag.RowsAffected() == 0 {
		return Batch{}, err
	}
	return b, nil
}
func (w Worker) Run(ctx context.Context, interval time.Duration) error {
	if interval <= 0 {
		return Invalid
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if _, err := w.Step(ctx); err != nil && !errors.Is(err, Offline) && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		}
	}
}

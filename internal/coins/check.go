package coins

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5"
	"rochain/backend/ledger"
)

// Check only reads. Call it in the same snapshot as the asset checker.
func Check(ctx context.Context, tx pgx.Tx, eco string) error {
	checks := []struct{ problem, query string }{
		{"negative or invalid balance", `SELECT 1 FROM coin_accounts WHERE economy_id=$1 AND
            ((kind<>'source' AND balance<0) OR (kind='source' AND balance>0)
             OR balance NOT BETWEEN -9007199254740991 AND 9007199254740991)`},
		{"unbalanced postings", `SELECT 1 FROM coin_postings WHERE economy_id=$1
            GROUP BY currency,transaction_id HAVING sum(amount)<>0 OR count(*)<2`},
		{"balance differs from journal", `SELECT 1 FROM coin_accounts a LEFT JOIN coin_postings p
            USING(economy_id,currency,owner_id,kind) WHERE a.economy_id=$1
            GROUP BY a.currency,a.owner_id,a.kind,a.balance HAVING a.balance<>coalesce(sum(p.amount),0)`},
		{"held balance differs from reservations", `SELECT 1 FROM
            (SELECT currency,actor_id,sum(amount) total FROM coin_holds WHERE economy_id=$1 AND state='held'
                GROUP BY currency,actor_id) h FULL JOIN
            (SELECT currency,owner_id AS actor_id,balance FROM coin_accounts WHERE economy_id=$1 AND kind='held') a
            USING(currency,actor_id) WHERE coalesce(h.total,0)<>coalesce(a.balance,0)`},
	}
	for _, check := range checks {
		var bad bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS("+check.query+")", eco).Scan(&bad); err != nil {
			return err
		}
		if bad {
			return errors.New(check.problem)
		}
	}
	h := ledger.Head{Economy: eco, Stream: Stream}
	var history []ledger.Body
	err := tx.QueryRow(ctx, "SELECT sequence,head_hash FROM ledger_streams WHERE economy_id=$1 AND stream_id=$2",
		eco, Stream).Scan(&h.Sequence, &h.Hash)
	if err == nil {
		events, err := ledger.Events(ctx, tx, eco, Stream)
		if err != nil {
			return err
		}
		history, err = ledger.Verify(h, events)
		if err != nil {
			return err
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	return compareHistory(ctx, tx, eco, history)
}

type reservation struct {
	actor, amount         int64
	opened, closed, state string
}

func decode(eco string, b ledger.Body) (Command, error) {
	t := b.Terms
	if len(t) != 7 || t[0] != "COIN" {
		return Command{}, ErrInvalid
	}
	c := Command{Economy: eco, Operation: b.Result["operationId"], Action: b.Action, Authority: t[2], HoldID: t[4]}
	for i, dest := range [...]*int64{1: &c.Actor, 3: &c.Amount, 5: &c.Recipient, 6: &c.FeeBPS} {
		if dest == nil {
			continue
		}
		n, err := strconv.ParseInt(t[i], 10, 64)
		if err != nil || decimal(n) != t[i] {
			return Command{}, ErrInvalid
		}
		*dest = n
	}
	if !c.valid() || c.intent().Digest() != b.IntentHash {
		return Command{}, ErrInvalid
	}
	return c, nil
}

func compareHistory(ctx context.Context, tx pgx.Tx, eco string, history []ledger.Body) error {
	type legID struct {
		transaction string
		account
	}
	expected := make(map[legID]int64)
	holds := make(map[string]reservation)
	issued := make(map[string]int64)
	running := make(map[account]int64)
	for i, b := range history {
		c, err := decode(eco, b)
		if err != nil {
			return fmt.Errorf("invalid COIN intent at sequence %d", i+1)
		}
		r := b.Result
		if r["status"] == "rejected" {
			continue
		}
		if r["status"] != "committed" || r["currency"] != "COIN" {
			return errors.New("invalid coin receipt")
		}
		transaction := r["transactionId"]
		amount := c.Amount
		switch c.Action {
		case Issue:
			issued[c.Authority] += amount
		case Reserve:
			if r["holdId"] != c.Operation {
				return errors.New("invalid reservation receipt")
			}
			holds[c.Operation] = reservation{c.Actor, amount, transaction, "", "held"}
		case Release, Consume:
			h, ok := holds[c.HoldID]
			if !ok || h.actor != c.Actor || h.state != "held" || r["holdId"] != c.HoldID {
				return errors.New("invalid hold transition")
			}
			h.state, h.closed = "released", transaction
			if c.Action == Consume {
				h.state = "consumed"
			}
			amount, holds[c.HoldID] = h.amount, h
		}
		if r["amount"] != decimal(amount) {
			return errors.New("receipt amount drift")
		}
		legs, fee := c.legs(amount)
		if c.Action == Consume && (r["fee"] != decimal(fee) || r["net"] != decimal(amount-fee)) {
			return errors.New("receipt fee drift")
		}
		for _, p := range legs {
			expected[legID{transaction, p.account}] = p.amount
			value := running[p.account] + p.amount
			if value > MaxUnits || value < -MaxUnits || (p.kind != "source" && value < 0) {
				return errors.New("invalid historical balance")
			}
			running[p.account] = value
		}
	}

	rows, err := tx.Query(ctx, `SELECT transaction_id::text,owner_id,kind,amount FROM coin_postings
        WHERE economy_id=$1 AND currency='COIN'`, eco)
	if err != nil {
		return err
	}
	var key legID
	var amount int64
	_, err = pgx.ForEachRow(rows, []any{&key.transaction, &key.owner, &key.kind, &amount}, func() error {
		if expected[key] != amount {
			return errors.New("unexpected journal leg")
		}
		delete(expected, key)
		return nil
	})
	if err != nil {
		return err
	}
	if len(expected) != 0 {
		return errors.New("missing journal leg")
	}

	rows, err = tx.Query(ctx, `SELECT hold_id,actor_id,amount,opened_by::text,coalesce(closed_by::text,''),state
        FROM coin_holds WHERE economy_id=$1 AND currency='COIN'`, eco)
	if err != nil {
		return err
	}
	var holdID string
	var actual reservation
	_, err = pgx.ForEachRow(rows, []any{&holdID, &actual.actor, &actual.amount, &actual.opened, &actual.closed, &actual.state}, func() error {
		if holds[holdID] != actual {
			return errors.New("hold history mismatch")
		}
		delete(holds, holdID)
		return nil
	})
	if err != nil {
		return err
	}
	if len(holds) != 0 {
		return errors.New("missing hold")
	}
	rows, err = tx.Query(ctx, "SELECT issuer_id,used FROM coin_budgets WHERE economy_id=$1", eco)
	if err != nil {
		return err
	}
	var issuer string
	var used int64
	_, err = pgx.ForEachRow(rows, []any{&issuer, &used}, func() error {
		if issued[issuer] != used {
			return errors.New("issuer usage drift")
		}
		delete(issued, issuer)
		return nil
	})
	if err != nil {
		return err
	}
	if len(issued) != 0 {
		return errors.New("missing issuer record")
	}
	return nil
}

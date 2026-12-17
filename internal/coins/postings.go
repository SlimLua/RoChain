package coins

import (
	"cmp"
	"context"
	"errors"
	"slices"

	"github.com/jackc/pgx/v5"
)

type account struct {
	owner int64
	kind  string
}
type posting struct {
	account
	amount int64
}

// Split before multiplying. Even a maximum-unit hold fits in int64.
func feeFor(amount, bps int64) int64 {
	return (amount/10000)*bps + (amount%10000)*bps/10000
}

func (c Command) legs(n int64) ([]posting, int64) {
	available, held := account{c.Actor, "available"}, account{c.Actor, "held"}
	switch c.Action {
	case Issue:
		return []posting{{account{0, "source"}, -n}, {available, n}}, 0
	case Sink:
		return []posting{{available, -n}, {account{0, "sink"}, n}}, 0
	case Reserve:
		return []posting{{available, -n}, {held, n}}, 0
	case Release:
		return []posting{{held, -n}, {available, n}}, 0
	case Consume:
		fee := feeFor(n, c.FeeBPS)
		legs := []posting{{held, -n}, {account{c.Recipient, "available"}, n - fee}}
		if fee > 0 {
			legs = append(legs, posting{account{0, "fee"}, fee})
		}
		return legs, fee
	}
	return nil, 0
}

func post(ctx context.Context, tx pgx.Tx, eco, id string, legs []posting) (string, error) {
	// At most three bounded legs. The total cannot overflow int64.
	if len(legs) < 2 || len(legs) > 3 {
		return "", ErrInvalid
	}
	var sum int64
	for _, p := range legs {
		if p.amount == 0 || p.amount > MaxUnits || p.amount < -MaxUnits {
			return "", ErrInvalid
		}
		sum += p.amount
	}
	if sum != 0 {
		return "", errors.New("unbalanced coin command")
	}
	slices.SortFunc(legs, func(a, b posting) int {
		if a.owner != b.owner {
			return cmp.Compare(a.owner, b.owner)
		}
		return cmp.Compare(a.kind, b.kind)
	})
	// Every leg runs inside the ledger savepoint. A rejected debit also rolls
	// back earlier credits, account creation and any issuer budget consumption.
	for _, p := range legs {
		if _, err := tx.Exec(ctx, `INSERT INTO coin_accounts(economy_id,owner_id,kind)
            VALUES($1,$2,$3) ON CONFLICT DO NOTHING`, eco, p.owner, p.kind); err != nil {
			return "", err
		}
		var old int64
		if err := tx.QueryRow(ctx, `SELECT balance FROM coin_accounts WHERE economy_id=$1
            AND currency='COIN' AND owner_id=$2 AND kind=$3 FOR UPDATE`, eco, p.owner, p.kind).Scan(&old); err != nil {
			return "", err
		}
		next := old + p.amount
		if next > MaxUnits || next < -MaxUnits {
			return "BALANCE_LIMIT", nil
		}
		if p.kind != "source" && next < 0 {
			return "INSUFFICIENT_FUNDS", nil
		}
		tag, err := tx.Exec(ctx, `UPDATE coin_accounts SET balance=$4 WHERE economy_id=$1
            AND currency='COIN' AND owner_id=$2 AND kind=$3`, eco, p.owner, p.kind, next)
		if err != nil {
			return "", err
		}
		if tag.RowsAffected() != 1 {
			return "", errors.New("lost locked coin account")
		}
		if _, err = tx.Exec(ctx, `INSERT INTO coin_postings(economy_id,transaction_id,owner_id,kind,amount)
            VALUES($1,$2,$3,$4,$5)`, eco, id, p.owner, p.kind, p.amount); err != nil {
			return "", err
		}
	}
	return "", nil
}

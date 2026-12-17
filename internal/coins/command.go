// Package coins handles the sandbox's single earned currency in integer units.
package coins

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"rochain/backend/ledger"
)

const (
	MaxUnits int64 = 1<<53 - 1
	Stream         = "currency/COIN"
	Issue          = "coin.issue"
	Sink           = "coin.sink"
	Reserve        = "coin.reserve"
	Release        = "coin.release"
	Consume        = "coin.consume"
)

var ErrInvalid = errors.New("invalid coin command")
var identifier = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

func decimal(v int64) string { return strconv.FormatInt(v, 10) }

// SetAllowance is operator-only. Raising or lowering the ceiling never resets use.
func SetAllowance(ctx context.Context, db *pgxpool.Pool, eco, issuer string, limit int64) error {
	if limit < 0 || limit > MaxUnits {
		return ErrInvalid
	}
	_, err := db.Exec(ctx, `INSERT INTO coin_budgets(economy_id,issuer_id,allowance) VALUES($1,$2,$3)
        ON CONFLICT (economy_id,issuer_id) DO UPDATE SET allowance=excluded.allowance`, eco, issuer, limit)
	return err
}

type Command struct {
	Economy, Operation, Action string
	Actor                      int64
	// Only issue and sink carry a server key ID. Only reserve, issue and sink take an amount.
	Authority string
	Amount    int64
	// Release and consume resolve the original amount under lock.
	HoldID string
	// Only trusted internal settlement can specify the destination and fee.
	Recipient, FeeBPS int64
}

func (c Command) valid() bool {
	if !identifier.MatchString(c.Economy) || !identifier.MatchString(c.Operation) || c.Actor < 1 {
		return false
	}
	if c.Action != Consume && (c.Recipient != 0 || c.FeeBPS != 0) {
		return false
	}
	switch c.Action {
	case Issue, Sink, Reserve:
		if c.Amount <= 0 || c.Amount > MaxUnits || c.HoldID != "" {
			return false
		}
		if c.Action == Reserve {
			return c.Authority == ""
		}
		return identifier.MatchString(c.Authority)
	case Release, Consume:
		if c.Amount != 0 || c.Authority != "" || !identifier.MatchString(c.HoldID) {
			return false
		}
		return c.Action == Release || (c.Recipient > 0 && c.Actor != c.Recipient && c.FeeBPS >= 0 && c.FeeBPS < 10000)
	default:
		return false
	}
}

func (c Command) intent() ledger.Command {
	return ledger.Command{Economy: c.Economy, Operation: c.Operation, Actor: c.Actor, Action: c.Action,
		Terms: []string{"COIN", decimal(c.Actor), c.Authority, decimal(c.Amount), c.HoldID, decimal(c.Recipient), decimal(c.FeeBPS)}}
}

// Run requires the authenticated server context for source and sink actions.
// Consume is internal only. HTTP callers cannot supply the recipient or fee.
func Run(ctx context.Context, tx pgx.Tx, c Command) (json.RawMessage, error) {
	if !c.valid() {
		return nil, ErrInvalid
	}
	return ledger.ExecuteWithID(ctx, tx, c.intent(), []string{Stream}, func(inner pgx.Tx, id string) (ledger.Outcome, error) {
		return c.apply(ctx, inner, id)
	})
}

func reject(code string) (ledger.Outcome, error) { return ledger.Outcome{Rejection: code}, nil }

func (c Command) apply(ctx context.Context, tx pgx.Tx, transaction string) (ledger.Outcome, error) {
	amount := c.Amount
	switch c.Action {
	case Issue:
		tag, err := tx.Exec(ctx, `UPDATE coin_budgets SET used=used+$3
            WHERE economy_id=$1 AND issuer_id=$2 AND allowance-used>=$3`, c.Economy, c.Authority, amount)
		if err != nil {
			return ledger.Outcome{}, err
		}
		if tag.RowsAffected() != 1 {
			return reject("ISSUER_LIMIT")
		}
	case Release, Consume:
		err := tx.QueryRow(ctx, `SELECT amount FROM coin_holds WHERE economy_id=$1 AND currency='COIN'
            AND hold_id=$2 AND actor_id=$3 AND state='held' FOR UPDATE`, c.Economy, c.HoldID, c.Actor).Scan(&amount)
		if errors.Is(err, pgx.ErrNoRows) {
			return reject("NOT_AVAILABLE")
		}
		if err != nil {
			return ledger.Outcome{}, err
		}
	}

	legs, fee := c.legs(amount)
	code, err := post(ctx, tx, c.Economy, transaction, legs)
	if err != nil {
		return ledger.Outcome{}, err
	}
	if code != "" {
		return reject(code)
	}
	fields := map[string]string{"currency": "COIN", "amount": decimal(amount)}
	switch c.Action {
	case Reserve:
		_, err = tx.Exec(ctx, `INSERT INTO coin_holds(economy_id,hold_id,actor_id,amount,opened_by)
            VALUES($1,$2,$3,$4,$5)`, c.Economy, c.Operation, c.Actor, amount, transaction)
		fields["holdId"] = c.Operation
	case Release, Consume:
		state := "released"
		if c.Action == Consume {
			state = "consumed"
			fields["fee"], fields["net"] = decimal(fee), decimal(amount-fee)
		}
		fields["holdId"] = c.HoldID
		tag, closeErr := tx.Exec(ctx, `UPDATE coin_holds SET state=$4,closed_by=$5
            WHERE economy_id=$1 AND currency='COIN' AND hold_id=$2 AND actor_id=$3 AND state='held'`,
			c.Economy, c.HoldID, c.Actor, state, transaction)
		if closeErr != nil {
			return ledger.Outcome{}, closeErr
		}
		if tag.RowsAffected() != 1 {
			return ledger.Outcome{}, errors.New("lost locked hold")
		}
	}
	return ledger.Outcome{Fields: fields}, err
}

func Balance(ctx context.Context, tx pgx.Tx, eco string, actor int64) (map[string]string, error) {
	if actor <= 0 {
		return nil, ErrInvalid
	}
	var available, held int64
	err := tx.QueryRow(ctx, `SELECT coalesce(max(balance) FILTER(WHERE kind='available'),0),
        coalesce(max(balance) FILTER(WHERE kind='held'),0)
        FROM coin_accounts WHERE economy_id=$1 AND currency='COIN' AND owner_id=$2`, eco, actor).Scan(&available, &held)
	return map[string]string{"currency": "COIN", "available": decimal(available), "held": decimal(held)}, err
}

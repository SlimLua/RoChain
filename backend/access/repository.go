package access

import (
	"context"
	"errors"
	"strconv"

	"github.com/jackc/pgx/v5"
	"rochain/backend/ledger"
	"rochain/internal/assets"
	"rochain/internal/coins"
	"rochain/internal/market"
)

// Settings and role expire at transaction end, including on pooled connections.
func (p *request) restrict(ctx context.Context, tx pgx.Tx) error {
	if _, err := tx.Exec(ctx, "SET LOCAL ROLE rochain_request"); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `SELECT set_config('rochain.economy',$1,true),
	    set_config('rochain.environment',$2,true), set_config('rochain.key_id',$3,true),
	    set_config('rochain.generation',$4,true), set_config('rochain.actor','',true),
	    set_config('rochain.capability',$5,true)`,
		p.Economy, Environment, p.KeyID, strconv.FormatInt(p.generation, 10), string(p.capability))
	return err
}

// Only an authenticated, session.open-capable server can assert the Roblox
// player on entry. All subsequent player operations resolve the stored actor.
func (p *principal) resolveActor(ctx context.Context, tx pgx.Tx, session string) error {
	err := tx.QueryRow(ctx, `SELECT actor_id FROM actor_sessions
        WHERE economy_id=$1 AND key_id=$2 AND generation=$3
          AND token_hash=$4 AND expires_at>clock_timestamp()`,
		p.Economy, p.KeyID, p.generation, digest(session)).Scan(&p.actor)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrDenied
	}
	if err == nil {
		_, err = tx.Exec(ctx, "SELECT set_config('rochain.actor',$1,true)", strconv.FormatInt(p.actor, 10))
	}
	return err
}

func (q *request) execute(ctx context.Context, tx pgx.Tx) (response, error) {
	if err := q.restrict(ctx, tx); err != nil {
		return response{}, err
	}
	if q.operation != "" || q.capability == ReadCoins {
		if err := q.resolveActor(ctx, tx, q.session); err != nil {
			return response{}, err
		}
	}
	switch q.capability {
	case Market:
		if q.value == "chart" {
			report, err := market.Chart(ctx, tx, q.Economy, q.input)
			if market.IsDenied(err) {
				return denied, nil
			}
			return response{200, report}, err
		}
		if q.value == "page" {
			page, err := market.Page(ctx, tx, q.Economy, q.actor, q.input)
			return response{200, page}, err
		}
		result, err := market.Run(ctx, tx, q.Economy, q.actor, q.operation, q.value, q.input)
		return response{200, result}, err
	case Inventory:
		return q.inventory(ctx, tx)
	case OpenSession:
		session := randomToken(32)
		_, err := tx.Exec(ctx, `INSERT INTO actor_sessions
            (economy_id,key_id,generation,token_hash,actor_id,expires_at)
            VALUES($1,$2,$3,$4,$5,clock_timestamp()+interval '5 minutes')`,
			q.Economy, q.KeyID, q.generation, digest(session), q.value)
		return response{201, map[string]string{"session": session}}, err

	case IncrementCounter:
		result, err := ledger.Increment(ctx, tx, q.Economy, q.operation, q.actor, q.number("amount"))
		return response{200, result}, err
	case ReadReceipt:
		result, err := ledger.Receipt(ctx, tx, q.Economy, q.operation, q.actor)
		return response{200, result}, err
	case ReadCoins:
		result, err := coins.Balance(ctx, tx, q.Economy, q.actor)
		return response{200, result}, err
	case IssueCoins, SinkCoins, ReserveCoins, ReleaseCoins:
		c := coins.Command{Economy: q.Economy, Actor: q.actor, Operation: q.operation, Action: string(q.capability)}
		if q.capability == IssueCoins || q.capability == SinkCoins {
			c.Authority = q.KeyID
		}
		if q.capability == ReleaseCoins {
			c.HoldID = q.input["holdId"]
		} else {
			c.Amount = q.number("amount")
		}
		result, err := coins.Run(ctx, tx, c)
		return response{200, result}, err
	case MintAsset:
		result, err := assets.Mint(ctx, tx, q.operation, assets.Reward{
			Economy: q.Economy, Definition: q.input["definitionId"], Issuer: q.KeyID,
			Source: q.input["sourceEvent"], Revision: q.number("definitionVersion"), Slot: q.number("rewardSlot"), Actor: q.actor,
		})
		return response{200, result}, err
	case QuarantineAsset, BurnAsset:
		change := assets.Change{Economy: q.Economy, Operation: q.operation, Actor: q.actor,
			Definition: q.input["definitionId"], Instance: q.input["instanceId"], ExpectedVersion: q.number("expectedVersion")}
		act := assets.Burn
		if q.capability == QuarantineAsset {
			act = assets.Quarantine
		}
		result, err := act(ctx, tx, change)
		return response{200, result}, err
	case ReadSupply:
		result, err := assets.Report(ctx, tx, q.Economy, q.value)
		return response{200, result}, err

	case InspectIssuer:
		return response{200, map[string]string{"issuerId": q.KeyID, "economyId": q.Economy}}, nil

	case ReadRegistry, WriteRegistry:
		var name string
		var row pgx.Row
		if q.capability == WriteRegistry {
			row = tx.QueryRow(ctx, `UPDATE economies SET display_name=$3
                WHERE economy_id=$1 AND environment=$2 RETURNING display_name`, q.Economy, Environment, q.value)
		} else {
			row = tx.QueryRow(ctx, `SELECT display_name FROM economies WHERE economy_id=$1 AND environment=$2`,
				q.Economy, Environment)
		}
		err := row.Scan(&name)
		return response{200, map[string]string{"economyId": q.Economy, "displayName": name}}, err
	}
	return response{}, ErrDenied
}

// exactFields and decimal have already checked the canonical range.
func (q *request) number(key string) int64 {
	n, _ := strconv.ParseInt(q.input[key], 10, 64)
	return n
}

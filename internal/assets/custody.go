package assets

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
	"rochain/backend/ledger"
)

type Change struct {
	Economy, Operation, Definition, Instance string
	Actor, ExpectedVersion                   int64
	Settlement                               bool
}

func Burn(ctx context.Context, tx pgx.Tx, c Change) (json.RawMessage, error) {
	return change(ctx, tx, c, "asset.burn", 0)
}

func Quarantine(ctx context.Context, tx pgx.Tx, c Change) (json.RawMessage, error) {
	return change(ctx, tx, c, "asset.quarantine", 0)
}

// Transfer is an internal operation for trusted settlement code only.
// There is deliberately no HTTP handler or client capability for transfers.
func Transfer(ctx context.Context, tx pgx.Tx, c Change, recipient int64) (json.RawMessage, error) {
	if recipient < 1 || recipient == c.Actor {
		return nil, ErrInvalid
	}
	return change(ctx, tx, c, "asset.transfer", recipient)
}

func change(ctx context.Context, tx pgx.Tx, c Change, action string, recipient int64) (json.RawMessage, error) {
	if !id.MatchString(c.Instance) || !id.MatchString(c.Definition) || c.Actor < 1 || c.ExpectedVersion < 1 {
		return nil, ErrInvalid
	}
	cmd := ledger.Command{Economy: c.Economy, Operation: c.Operation, Actor: c.Actor, Action: action,
		Terms: []string{c.Definition, c.Instance, number(c.ExpectedVersion), number(c.Actor)}}
	if action == "asset.transfer" {
		cmd.Terms = append(cmd.Terms, number(recipient))
	}
	return ledger.Execute(ctx, tx, cmd, []string{stream(c.Definition)}, func(inner pgx.Tx) (ledger.Outcome, error) {
		var current int64
		err := inner.QueryRow(ctx, `SELECT current_version FROM asset_catalog
            WHERE economy_id=$1 AND definition_id=$2 FOR SHARE`, c.Economy, c.Definition).Scan(&current)
		if errors.Is(err, pgx.ErrNoRows) {
			return reject("NOT_AVAILABLE")
		}
		if err != nil {
			return ledger.Outcome{}, err
		}

		var version, revision int64
		var holder *int64
		var custody string
		var leased bool
		err = inner.QueryRow(ctx, `SELECT definition_version,version,holder_id,custody,(escrow IS NOT NULL OR COALESCE(lease_until>clock_timestamp(),false))
            FROM asset_instances WHERE economy_id=$1 AND definition_id=$2 AND instance_id=$3 FOR UPDATE`,
			c.Economy, c.Definition, c.Instance).Scan(&revision, &version, &holder, &custody, &leased)
		if errors.Is(err, pgx.ErrNoRows) {
			return reject("NOT_AVAILABLE")
		}
		if err != nil {
			return ledger.Outcome{}, err
		}
		if holder == nil || (action != "asset.quarantine" && *holder != c.Actor) {
			return reject("NOT_AVAILABLE")
		}
		if version != c.ExpectedVersion {
			return reject("STALE_TERMS")
		}
		if custody != "held" || leased {
			return reject("RESTRICTED")
		}

		switch action {
		case "asset.burn":
			custody, holder = "burned", nil
		case "asset.quarantine":
			custody = "quarantined"
		case "asset.transfer":
			var managed bool
			if err := inner.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM market_rules WHERE economy_id=$1 AND definition_id IN ($2,'*'))", c.Economy, c.Definition).Scan(&managed); err != nil {
				return ledger.Outcome{}, err
			}
			if managed && !c.Settlement {
				return reject("RESTRICTED")
			}
			var eligible bool
			err = inner.QueryRow(ctx, `SELECT a.tradable AND b.tradable FROM asset_versions a
                JOIN asset_versions b USING(economy_id,definition_id)
                WHERE a.economy_id=$1 AND a.definition_id=$2 AND a.definition_version=$3 AND b.definition_version=$4`,
				c.Economy, c.Definition, revision, current).Scan(&eligible)
			if err != nil {
				return ledger.Outcome{}, err
			}
			if !eligible {
				return reject("RESTRICTED")
			}
			holder = &recipient
		default:
			return ledger.Outcome{}, ErrInvalid
		}
		tag, err := inner.Exec(ctx, `UPDATE asset_instances SET version=version+1,custody=$4,holder_id=$5,lease_generation=NULL,lease_id=NULL,lease_until=NULL
            WHERE economy_id=$1 AND instance_id=$2 AND version=$3 AND custody='held' AND (lease_until IS NULL OR lease_until<=clock_timestamp())`,
			c.Economy, c.Instance, version, custody, holder)
		if err != nil {
			return ledger.Outcome{}, err
		}
		if tag.RowsAffected() != 1 {
			return ledger.Outcome{}, errors.New("custody changed under lock")
		}
		return ledger.Outcome{Fields: map[string]string{
			"definitionId": c.Definition, "instanceId": c.Instance, "version": number(version + 1), "custody": custody,
		}}, nil
	})
}

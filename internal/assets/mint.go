package assets

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
	"rochain/backend/ledger"
)

func stream(definition string) string { return "assets/" + definition }

func reject(code string) (ledger.Outcome, error) { return ledger.Outcome{Rejection: code}, nil }

// Mint binds the trusted server identity, player and exact source terms. The
// caller cannot choose an instance ID or request a specific serial.
func Mint(ctx context.Context, tx pgx.Tx, op string, r Reward) (json.RawMessage, error) {
	if !id.MatchString(r.Definition) || !id.MatchString(r.Source) || !id.MatchString(r.Issuer) ||
		r.Actor < 1 || r.Slot < 1 || r.Revision < 1 {
		return nil, ErrInvalid
	}
	cmd := ledger.Command{Economy: r.Economy, Actor: r.Actor, Operation: op, Action: "asset.mint",
		Terms: []string{r.Definition, number(r.Revision), r.Issuer, r.Source, number(r.Slot), number(r.Actor)}}
	return ledger.Execute(ctx, tx, cmd, []string{stream(r.Definition)}, func(inner pgx.Tx) (ledger.Outcome, error) {
		var version, issued, cap int64
		err := inner.QueryRow(ctx, `SELECT current_version,issued,coalesce(lifetime_cap,0) FROM asset_catalog
            WHERE economy_id=$1 AND definition_id=$2 FOR UPDATE`, r.Economy, r.Definition).Scan(&version, &issued, &cap)
		if errors.Is(err, pgx.ErrNoRows) {
			return reject("NOT_AVAILABLE")
		}
		if err != nil {
			return ledger.Outcome{}, err
		}
		if version != r.Revision {
			return reject("STALE_TERMS")
		}

		var approved, claimed bool
		err = inner.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM asset_rewards
            WHERE economy_id=$1 AND source_event=$2 AND reward_slot=$3 AND definition_id=$4
            AND definition_version=$5 AND issuer_id=$6 AND actor_id=$7),
            EXISTS(SELECT 1 FROM asset_instances WHERE economy_id=$1 AND source_event=$2 AND reward_slot=$3)`,
			r.Economy, r.Source, r.Slot, r.Definition, r.Revision, r.Issuer, r.Actor).Scan(&approved, &claimed)
		if err != nil {
			return ledger.Outcome{}, err
		}
		if !approved {
			return reject("RESTRICTED")
		}
		if claimed {
			return reject("REWARD_CLAIMED")
		}
		if cap > 0 && issued >= cap {
			return reject("SUPPLY_CAP")
		}

		tag, err := inner.Exec(ctx, `UPDATE asset_budgets SET used=used+1
            WHERE economy_id=$1 AND definition_id=$2 AND issuer_id=$3 AND (allowance IS NULL OR used<allowance)`, r.Economy, r.Definition, r.Issuer)
		if err != nil {
			return ledger.Outcome{}, err
		}
		if tag.RowsAffected() != 1 {
			return reject("ISSUER_LIMIT")
		}

		serial := issued + 1
		tag, err = inner.Exec(ctx, `UPDATE asset_catalog SET issued=$3
            WHERE economy_id=$1 AND definition_id=$2 AND issued=$4`, r.Economy, r.Definition, serial, issued)
		if err != nil {
			return ledger.Outcome{}, err
		}
		if tag.RowsAffected() != 1 {
			return ledger.Outcome{}, errors.New("serial allocator changed")
		}
		instance := rand.Text()
		_, err = inner.Exec(ctx, `INSERT INTO asset_instances
            (economy_id,instance_id,definition_id,definition_version,serial,source_event,reward_slot,
             issuer_id,minted_to,holder_id,mint_operation)
            VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$9,$10)`,
			r.Economy, instance, r.Definition, r.Revision, serial, r.Source, r.Slot, r.Issuer, r.Actor, op)
		return ledger.Outcome{Fields: map[string]string{
			"definitionId": r.Definition, "definitionVersion": number(r.Revision),
			"instanceId": instance, "serial": number(serial), "version": "1", "custody": "held",
		}}, err
	})
}

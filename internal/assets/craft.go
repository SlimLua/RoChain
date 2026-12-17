package assets

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"rochain/backend/ledger"
	"slices"
	"strings"
)

type Unit struct {
	ID      string
	Version int64
}
type Transformation struct {
	Economy, Operation, Issuer, Recipe string
	Revision, Actor                    int64
	Inputs                             []Unit
}

// Regroup only changes presentation. No unit is created or destroyed.
func Regroup(stacks [][]Unit, sizes ...int) ([][]Unit, error) {
	var all []Unit
	for _, s := range stacks {
		all = append(all, s...)
	}
	if len(all) == 0 || len(all) > 16 {
		return nil, ErrInvalid
	}
	slices.SortFunc(all, func(a, b Unit) int { return strings.Compare(a.ID, b.ID) })
	for i, u := range all {
		if !id.MatchString(u.ID) || u.Version < 1 || i > 0 && all[i-1].ID == u.ID {
			return nil, ErrInvalid
		}
	}
	var out [][]Unit
	for _, n := range sizes {
		if n < 1 || n > len(all) {
			return nil, ErrInvalid
		}
		out = append(out, all[:n:n])
		all = all[n:]
	}
	if len(all) != 0 {
		return nil, ErrInvalid
	}
	return out, nil
}

func Craft(ctx context.Context, tx pgx.Tx, c Transformation) (json.RawMessage, error) {
	groups, err := Regroup([][]Unit{c.Inputs}, len(c.Inputs))
	if err != nil || !id.MatchString(c.Recipe) || !id.MatchString(c.Operation) || c.Revision < 1 || c.Actor < 1 {
		return nil, ErrInvalid
	}
	inputs := groups[0]
	terms := []string{c.Recipe, number(c.Revision), c.Issuer}
	for _, u := range inputs {
		terms = append(terms, u.ID, number(u.Version))
	}
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,708))", c.Economy); err != nil {
		return nil, err
	}
	cmd := ledger.Command{Economy: c.Economy, Actor: c.Actor, Operation: c.Operation, Action: "craft.transform", Terms: terms}
	return ledger.ExecuteWithID(ctx, tx, cmd, []string{"craft/units"}, func(t pgx.Tx, tid string) (ledger.Outcome, error) {
		var material, product string
		var mv, pv int64
		var consume, produce int
		var tradable bool
		err := t.QueryRow(ctx, `SELECT r.material,r.material_version,r.consume,r.product,r.product_version,r.produce,v.tradable
 FROM craft_recipes r JOIN access_keys k ON k.economy_id=r.economy_id AND k.key_id=r.issuer
 JOIN asset_versions v ON v.economy_id=r.economy_id AND v.definition_id=r.product AND v.definition_version=r.product_version
 JOIN market_members m ON m.economy_id=r.economy_id AND m.actor_id=$5
 WHERE r.economy_id=$1 AND recipe=$2 AND revision=$3 AND issuer=$4 AND k.revoked_at IS NULL AND 'asset.mint'=ANY(k.capabilities)
 AND NOT m.blocked AND m.valid_until>now() AND (m.hold_until IS NULL OR m.hold_until<=now())
 AND m.capacity>=produce-consume+(SELECT count(*) FROM asset_instances WHERE economy_id=$1 AND holder_id=$5)
 +(SELECT count(*) FROM deals WHERE economy_id=$1 AND leader=$5 AND state='active')
 AND NOT EXISTS(SELECT FROM craft_recipes WHERE economy_id=$1 AND recipe=$2 AND revision>$3)
 FOR SHARE OF k,m`, c.Economy, c.Recipe, c.Revision, c.Issuer, c.Actor).Scan(&material, &mv, &consume, &product, &pv, &produce, &tradable)
		if errors.Is(err, pgx.ErrNoRows) || err == nil && consume != len(inputs) {
			return reject("RESTRICTED")
		}
		if err != nil {
			return ledger.Outcome{}, err
		}
		record := func(output bool, slot int, item string) error {
			_, err := t.Exec(ctx, "INSERT INTO craft_units(economy_id,operation_id,output,slot,instance_id) VALUES($1,$2,$3,$4,$5)", c.Economy, c.Operation, output, slot, item)
			return err
		}
		// Derive private leg IDs from the fresh parent transaction, never client input.
		leg := func(i int) string {
			return fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("craft/%s/%d", tid, i))))
		}
		for i, u := range inputs {
			var ok bool
			err = t.QueryRow(ctx, `SELECT (NOT $5 OR (a.tradable AND b.tradable)) AND a.origin='earned' AND b.origin=a.origin
 AND (i.traded_at IS NULL OR i.traded_at+make_interval(secs=>coalesce((SELECT max(cooldown) FROM market_rules WHERE economy_id=$1 AND definition_id IN ('*',$3)),0))<=now())
 FROM asset_instances i JOIN asset_versions a USING(economy_id,definition_id,definition_version)
 JOIN asset_catalog c USING(economy_id,definition_id)
 JOIN asset_versions b ON b.economy_id=c.economy_id AND b.definition_id=c.definition_id AND b.definition_version=c.current_version
 WHERE i.economy_id=$1 AND i.instance_id=$2 AND i.definition_id=$3 AND i.definition_version=$4 FOR UPDATE OF i FOR SHARE OF c`, c.Economy, u.ID, material, mv, tradable).Scan(&ok)
			if errors.Is(err, pgx.ErrNoRows) || err == nil && !ok {
				return reject("RESTRICTED")
			}
			if err != nil {
				return ledger.Outcome{}, err
			}
			raw, err := Burn(ctx, t, Change{Economy: c.Economy, Operation: leg(-i - 1), Definition: material, Instance: u.ID, Actor: c.Actor, ExpectedVersion: u.Version})
			if err != nil {
				return ledger.Outcome{}, err
			}
			var r map[string]string
			if err = json.Unmarshal(raw, &r); err != nil {
				return ledger.Outcome{}, err
			}
			if r["status"] != "committed" {
				return reject("INPUT_UNAVAILABLE")
			}
			if err = record(false, i+1, u.ID); err != nil {
				return ledger.Outcome{}, err
			}
		}
		var outputs []string
		for i := 1; i <= produce; i++ {
			_, err = t.Exec(ctx, "INSERT INTO asset_rewards VALUES($1,$2,$3,$4,$5,$6,$7)", c.Economy, tid, i, product, pv, c.Issuer, c.Actor)
			if err != nil {
				return ledger.Outcome{}, err
			}
			raw, err := Mint(ctx, t, leg(i), Reward{Economy: c.Economy, Issuer: c.Issuer, Source: tid, Definition: product, Revision: pv, Slot: int64(i), Actor: c.Actor})
			if err != nil {
				return ledger.Outcome{}, err
			}
			var r map[string]string
			if err = json.Unmarshal(raw, &r); err != nil {
				return ledger.Outcome{}, err
			}
			if r["status"] != "committed" {
				return reject("OUTPUT_UNAVAILABLE")
			}
			if err = record(true, i, r["instanceId"]); err != nil {
				return ledger.Outcome{}, err
			}
			outputs = append(outputs, r["instanceId"])
		}
		return ledger.Outcome{Fields: map[string]string{"outputs": strings.Join(outputs, ","), "consumed": number(int64(consume))}}, nil
	})
}

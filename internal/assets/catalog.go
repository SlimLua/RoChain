// Package assets owns the serialized collectible lifecycle. All command
// functions use the caller's transaction and the M03 operation claim.
package assets

import (
	"context"
	"errors"
	"regexp"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var id = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
var ErrInvalid = errors.New("invalid asset parameters")

func number(n int64) string { return strconv.FormatInt(n, 10) }

// Catalog is the trusted provisioning interface. Requests cannot publish
// versions, create source events or assign themselves an allowance.
type Catalog struct{ DB *pgxpool.Pool }

// Definition.Cap zero means unlimited issuance subject to issuer permissions.
type Definition struct {
	Economy, ID, Name string
	Version, Cap      int64
	Tradable          bool
}

func (c Catalog) Publish(ctx context.Context, d Definition) error {
	if !id.MatchString(d.Economy) || !id.MatchString(d.ID) || d.Name == "" || d.Cap < 0 || d.Version < 1 {
		return ErrInvalid
	}
	return pgx.BeginFunc(ctx, c.DB, func(tx pgx.Tx) error {
		if d.Version == 1 {
			_, err := tx.Exec(ctx, `INSERT INTO asset_catalog(economy_id,definition_id,current_version,lifetime_cap)
                VALUES($1,$2,1,NULLIF($3::bigint,0))`, d.Economy, d.ID, d.Cap)
			if err != nil {
				return err
			}
		} else {
			tag, err := tx.Exec(ctx, `UPDATE asset_catalog SET current_version=$3
                WHERE economy_id=$1 AND definition_id=$2 AND current_version=$4 AND lifetime_cap IS NOT DISTINCT FROM NULLIF($5::bigint,0)`,
				d.Economy, d.ID, d.Version, d.Version-1, d.Cap)
			if err != nil {
				return err
			}
			if tag.RowsAffected() != 1 {
				return ErrInvalid
			}
		}
		_, err := tx.Exec(ctx, `INSERT INTO asset_versions(economy_id,definition_id,definition_version,display_name,tradable)
            VALUES($1,$2,$3,$4,$5)`, d.Economy, d.ID, d.Version, d.Name, d.Tradable)
		return err
	})
}

// SetAllowance sets a lifetime ceiling. Prior use survives key rotation and revisions.
func (c Catalog) SetAllowance(ctx context.Context, eco, definition, issuer string, limit int64) error {
	_, err := c.DB.Exec(ctx, `INSERT INTO asset_budgets(economy_id,definition_id,issuer_id,allowance)
        VALUES($1,$2,$3,$4) ON CONFLICT (economy_id,definition_id,issuer_id)
        DO UPDATE SET allowance=excluded.allowance`, eco, definition, issuer, limit)
	return err
}

// SetUnlimitedAllowance grants an issuer unlimited use only on an uncapped definition.
// Existing usage is preserved. SetAllowance still accepts zero to pause an unused issuer.
func (c Catalog) SetUnlimitedAllowance(ctx context.Context, eco, definition, issuer string) error {
	tag, err := c.DB.Exec(ctx, `INSERT INTO asset_budgets(economy_id,definition_id,issuer_id,allowance)
 SELECT economy_id,definition_id,$3,NULL FROM asset_catalog WHERE economy_id=$1 AND definition_id=$2 AND lifetime_cap IS NULL
 ON CONFLICT (economy_id,definition_id,issuer_id) DO UPDATE SET allowance=NULL`, eco, definition, issuer)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return pgx.ErrNoRows
	}
	return nil
}

type Reward struct {
	Economy, Definition, Issuer, Source string
	Revision, Slot, Actor               int64
}

func (c Catalog) Authorize(ctx context.Context, r Reward) error {
	_, err := c.DB.Exec(ctx, `INSERT INTO asset_rewards
        (economy_id,source_event,reward_slot,definition_id,definition_version,issuer_id,actor_id)
        VALUES($1,$2,$3,$4,$5,$6,$7)`, r.Economy, r.Source, r.Slot, r.Definition, r.Revision, r.Issuer, r.Actor)
	return err
}

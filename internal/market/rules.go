// Package market serializes pilot writes per economy. No network work under lock.
package market

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"strconv"
)

type Fields = map[string]string

func num(n int64) string { return strconv.FormatInt(n, 10) }

type Policy struct {
	Version       string
	BPS, Cooldown int64
}
type denial string

func (d denial) Error() string { return string(d) }

const restricted = denial("RESTRICTED")
const stale = denial("STALE_TERMS")

func lock(ctx context.Context, tx pgx.Tx, e string) error {
	_, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,708))", e)
	return err
}
func allowed(mode, route string, exact bool) bool {
	switch mode {
	case "exchange", "protected", "monitored", "open":
		switch route {
		case "ask", "bid":
			return true
		case "exact":
			return exact
		case "direct":
			return mode == "open" || mode == "monitored"
		case "protected":
			return mode == "protected" || mode == "open" || mode == "monitored"
		}
	}
	return false
}

// Review is shared by placement, matching, direct transfer and operator previews.
func Review(ctx context.Context, tx pgx.Tx, e, def, route string, price, qty int64) (Policy, error) {
	var p Policy
	if err := lock(ctx, tx, e); err != nil {
		return p, err
	}
	for _, key := range []string{"*", def} {
		var mode string
		var exact bool
		var rev, lo, hi, max, bps, cd int64
		err := tx.QueryRow(ctx, `SELECT revision,mode,exact,lo,hi,max_units,bps,cooldown FROM market_rules
  WHERE economy_id=$1 AND definition_id=$2 AND pilot`, e, key).Scan(&rev, &mode, &exact, &lo, &hi, &max, &bps, &cd)
		if errors.Is(err, pgx.ErrNoRows) {
			return p, restricted
		}
		if err != nil {
			return p, err
		}
		if !allowed(mode, route, exact) || price < lo || price > hi || qty < 1 || qty > max {
			return p, restricted
		}
		p.Version += num(rev) + "_"
		if cd > p.Cooldown {
			p.Cooldown = cd
		}
		if bps > p.BPS {
			p.BPS = bps
		}
	}
	return p, nil
}
func member(ctx context.Context, tx pgx.Tx, e string, a int64, buy bool) error {
	var ok bool
	err := tx.QueryRow(ctx, `SELECT NOT blocked AND (hold_until IS NULL OR hold_until<=clock_timestamp()) AND valid_until>clock_timestamp() AND
 (NOT $3 OR capacity>(SELECT count(*) FROM asset_instances WHERE economy_id=$1 AND holder_id=$2)+(SELECT count(*) FROM deals WHERE economy_id=$1 AND leader=$2 AND state='active'))
 FROM market_members WHERE economy_id=$1 AND actor_id=$2`, e, a, buy).Scan(&ok)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && !ok {
		return restricted
	}
	return err
}
func asset(ctx context.Context, tx pgx.Tx, e, def, id, trait, escrow string, owner, cd int64) (int64, error) {
	var v int64
	err := tx.QueryRow(ctx, `SELECT i.version FROM asset_instances i
 JOIN asset_catalog c USING(economy_id,definition_id)
 JOIN asset_versions a USING(economy_id,definition_id,definition_version)
 JOIN asset_versions b ON b.economy_id=i.economy_id AND b.definition_id=i.definition_id AND b.definition_version=c.current_version
 WHERE i.economy_id=$1 AND i.definition_id=$2 AND i.instance_id=$3 AND i.holder_id=$4
 AND i.custody='held' AND coalesce(i.escrow,'')=$5 AND a.tradable AND b.tradable AND a.origin='earned' AND b.origin='earned'
 AND ('v'||i.definition_version::text)=$6 AND (i.lease_until IS NULL OR i.lease_until<=clock_timestamp())
 AND (i.traded_at IS NULL OR i.traded_at+make_interval(secs=>$7)<=clock_timestamp()) FOR UPDATE OF i`, e, def, id, owner, escrow, trait, cd).Scan(&v)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, restricted
	}
	return v, err
}
func fee(n, bps int64) int64 { return n * bps / 10000 }

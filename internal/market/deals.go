package market

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"regexp"
	"rochain/internal/assets"
	"rochain/internal/coins"
	"strings"
)

type leg struct {
	id      string
	version int64
}
type deal struct {
	id, kind, digest, state, hold           string
	owner, target, leader, amount, revision int64
	due                                     bool
	terms                                   Fields
}

var part = regexp.MustCompile("^[A-Za-z0-9_-]{1,64}$")

func legs(value string) ([]leg, error) {
	var result []leg
	seen := map[string]bool{}
	for _, v := range strings.Split(value, ",") {
		id, ver, _ := strings.Cut(v, ".")
		if !part.MatchString(id) || parse(ver) < 1 || seen[id] || len(result) >= 4 {
			return nil, restricted
		}
		seen[id] = true
		result = append(result, leg{id, parse(ver)})
	}
	return result, nil
}
func loadDeal(ctx context.Context, tx pgx.Tx, e, id string) (deal, error) {
	d := deal{id: id}
	err := tx.QueryRow(ctx, `SELECT kind,owner_id,recipient,terms,digest,revision,state,leader,amount,hold,end_at<=clock_timestamp()
 FROM deals WHERE economy_id=$1 AND id=$2 FOR UPDATE`, e, id).Scan(&d.kind, &d.owner, &d.target, &d.terms, &d.digest, &d.revision, &d.state, &d.leader, &d.amount, &d.hold, &d.due)
	if errors.Is(err, pgx.ErrNoRows) {
		err = stale
	}
	return d, err
}
func enabled(ctx context.Context, tx pgx.Tx, e, def, feature string) error {
	var ok bool
	err := tx.QueryRow(ctx, `SELECT count(*)=2 AND bool_and(pilot AND mode<>'closed' AND CASE $3
 WHEN 'auction' THEN auctions WHEN 'offer' THEN bundles WHEN 'named' THEN named AND bundles AND mode<>'exchange'
 WHEN 'watch' THEN discovery ELSE false END) FROM market_rules WHERE economy_id=$1 AND definition_id IN ('*',$2)`, e, def, feature).Scan(&ok)
	if err != nil {
		return err
	}
	if !ok {
		return restricted
	}
	return nil
}
func (d deal) policy(ctx context.Context, tx pgx.Tx, e string) (Policy, error) {
	f := d.terms
	feature := d.kind
	route := "ask"
	if d.target != 0 {
		feature = "named"
		route = "protected"
	}
	if d.kind == "auction" {
		route = "exact"
	}
	if err := enabled(ctx, tx, e, f["definition"], feature); err != nil {
		return Policy{}, err
	}
	give, _ := legs(f["give"])
	want, _ := legs(f["want"])
	price := parse(f["price"])
	if price == 0 && d.kind == "offer" {
		price = 2
	}
	p, err := Review(ctx, tx, e, f["definition"], route, price, int64(max(len(give), len(want))))
	if err != nil {
		return p, err
	}
	if p.Version != f["policy"] {
		return p, stale
	}
	return p, member(ctx, tx, e, d.owner, false)
}
func (d deal) key(id string) string { return sub(d.digest, id) }
func (d deal) unlock(ctx context.Context, tx pgx.Tx, e, state string) error {
	give, _ := legs(d.terms["give"])
	for _, l := range give {
		o, err := read(ctx, tx, e, d.key(l.id))
		if err != nil {
			return err
		}
		if err = clear(ctx, tx, e, o, state); err != nil {
			return err
		}
	}
	if d.leader != 0 {
		if err := cash(ctx, tx, e, sub(d.hold, "refund"), coins.Release, d.leader, 0, d.hold, 0, 0); err != nil {
			return err
		}
	}
	_, err := tx.Exec(ctx, "UPDATE deals SET state=$3 WHERE economy_id=$1 AND id=$2", e, d.id, state)
	return err
}
func propose(ctx context.Context, tx pgx.Tx, e string, a int64, op, kind string, f Fields) (Fields, error) {
	d := deal{id: op, kind: kind, owner: a, revision: 1, terms: f}
	if kind == "revise" {
		old, err := loadDeal(ctx, tx, e, f["deal"])
		if err != nil {
			return nil, err
		}
		if old.kind != "offer" || old.owner != a || old.state != "active" || old.due || old.digest != f["digest"] {
			return nil, stale
		}
		if err = old.unlock(ctx, tx, e, "cancelled"); err != nil {
			return nil, err
		}
		d.id, d.kind, d.revision = old.id, "offer", old.revision+1
	}
	price, ttl := parse(f["price"]), parse(f["ttl"])
	if ttl < 1 || ttl > 86400 || price < 0 {
		return nil, restricted
	}
	give, err := legs(f["give"])
	if err != nil {
		return nil, err
	}
	extra := int64(0)
	if d.kind == "offer" {
		d.target = parse(f["recipient"])
		if d.target < 0 || d.target == a {
			return nil, restricted
		}
		want, err := legs(f["want"])
		if err != nil {
			return nil, err
		}
		for _, x := range want {
			for _, y := range give {
				if x.id == y.id {
					return nil, restricted
				}
			}
		}
	} else {
		extra = parse(f["extension"])
		if len(give) != 1 || parse(f["increment"]) < 1 || parse(f["increment"]) > 9999 || parse(f["window"]) < 0 || parse(f["window"]) > 300 || extra < 0 || extra > 900 {
			return nil, restricted
		}
	}
	p, err := d.policy(ctx, tx, e)
	if err != nil {
		return nil, err
	}
	stored := Fields{}
	for key, value := range f {
		stored[key] = value
	}
	stored["bps"] = num(p.BPS)
	raw, err := json.Marshal(stored)
	if err != nil {
		return nil, err
	}
	d.digest = sub(op, string(raw))
	for _, l := range give {
		v, err := asset(ctx, tx, e, f["definition"], l.id, f["trait"], "", a, p.Cooldown)
		if err != nil {
			return nil, err
		}
		if l.version != v {
			return nil, stale
		}
		key := d.key(l.id)
		_, err = tx.Exec(ctx, `INSERT INTO market_orders(economy_id,id,actor_id,definition_id,trait,side,price,qty,policy,bps,expires)
 VALUES($1,$2,$3,$4,$5,'locked',$6,1,$7,$8,clock_timestamp()+make_interval(secs=>$9))`, e, key, a, f["definition"], f["trait"], max(price, 2), p.Version, p.BPS, ttl+extra)
		if err != nil {
			return nil, err
		}
		if _, err = tx.Exec(ctx, `UPDATE asset_instances SET escrow=$3,lease_generation=NULL,lease_until=NULL,lease_id=NULL WHERE economy_id=$1 AND instance_id=$2`, e, l.id, key); err != nil {
			return nil, err
		}
	}
	_, err = tx.Exec(ctx, `INSERT INTO deals(economy_id,id,kind,owner_id,recipient,terms,digest,revision,end_at,hard_end)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,statement_timestamp()+make_interval(secs=>$9),statement_timestamp()+make_interval(secs=>$10))
 ON CONFLICT(economy_id,id) DO UPDATE SET recipient=excluded.recipient,terms=excluded.terms,digest=excluded.digest,revision=excluded.revision,
 state='active',end_at=excluded.end_at,hard_end=excluded.hard_end`, e, d.id, d.kind, a, d.target, raw, d.digest, d.revision, ttl, ttl+extra)
	return Fields{"state": "active", "deal": d.id, "digest": d.digest, "revision": num(d.revision), "bps": num(p.BPS)}, err
}
func room(ctx context.Context, tx pgx.Tx, e string, a, delta int64) error {
	var ok bool
	err := tx.QueryRow(ctx, `SELECT capacity >= $3::bigint+(SELECT count(*) FROM asset_instances WHERE economy_id=$1 AND holder_id=$2)
 +(SELECT count(*) FROM deals WHERE economy_id=$1 AND leader=$2 AND state='active') FROM market_members WHERE economy_id=$1 AND actor_id=$2`, e, a, delta).Scan(&ok)
	if err != nil {
		return err
	}
	if !ok {
		return restricted
	}
	return nil
}
func (d deal) accept(ctx context.Context, tx pgx.Tx, e, op string, a int64, p Policy) (Fields, error) {
	if d.kind != "offer" || d.owner == a || d.target != 0 && d.target != a {
		return nil, restricted
	}
	if err := member(ctx, tx, e, a, false); err != nil {
		return nil, err
	}
	f := d.terms
	give, _ := legs(f["give"])
	want, _ := legs(f["want"])
	delta := int64(len(give) - len(want))
	if err := room(ctx, tx, e, a, delta); err != nil {
		return nil, err
	}
	if err := room(ctx, tx, e, d.owner, -delta); err != nil {
		return nil, err
	}
	if err := d.unlock(ctx, tx, e, "filled"); err != nil {
		return nil, err
	}
	for _, list := range []struct {
		from, to int64
		items    []leg
	}{{d.owner, a, give}, {a, d.owner, want}} {
		for _, l := range list.items {
			v, err := asset(ctx, tx, e, f["definition"], l.id, f["trait"], "", list.from, p.Cooldown)
			if err != nil {
				return nil, err
			}
			if v != l.version {
				return nil, stale
			}
			if err = effect(assets.Transfer(ctx, tx, assets.Change{Economy: e, Actor: list.from, Operation: sub(op, l.id), Definition: f["definition"], Instance: l.id, ExpectedVersion: v, Settlement: true}, list.to)); err != nil {
				return nil, err
			}
		}
	}
	n := parse(f["price"])
	if n > 0 {
		h := sub(op, "bundle_cash")
		if err := cash(ctx, tx, e, h, coins.Reserve, a, n, "", 0, 0); err != nil {
			return nil, err
		}
		if err := cash(ctx, tx, e, sub(h, "pay"), coins.Consume, a, 0, h, d.owner, p.BPS); err != nil {
			return nil, err
		}
	}
	return Fields{"state": "filled", "deal": d.id, "digest": d.digest, "total": num(n), "fee": num(fee(n, p.BPS))}, nil
}
func (d deal) bid(ctx context.Context, tx pgx.Tx, e, op string, a, n int64) (Fields, error) {
	f := d.terms
	if d.kind != "auction" || a == d.owner || a == d.leader || n < parse(f["price"]) || d.leader != 0 && n < d.amount+parse(f["increment"]) {
		return nil, restricted
	}
	if _, err := Review(ctx, tx, e, f["definition"], "exact", n, 1); err != nil {
		return nil, err
	}
	if err := member(ctx, tx, e, a, true); err != nil {
		return nil, err
	}
	h := sub(op, "auction")
	if err := cash(ctx, tx, e, h, coins.Reserve, a, n, "", 0, 0); err != nil {
		return nil, err
	}
	if d.leader != 0 {
		if err := cash(ctx, tx, e, sub(d.hold, "outbid"), coins.Release, d.leader, 0, d.hold, 0, 0); err != nil {
			return nil, err
		}
	}
	var end int64
	err := tx.QueryRow(ctx, `UPDATE deals SET leader=$3,amount=$4,hold=$5,
 end_at=least(hard_end,greatest(end_at,clock_timestamp()+make_interval(secs=>$6)))
 WHERE economy_id=$1 AND id=$2 AND end_at>clock_timestamp()
 RETURNING floor(extract(epoch FROM end_at))::bigint`, e, d.id, a, n, h, parse(f["window"])).Scan(&end)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, stale
	}
	return Fields{"deal": d.id, "state": "leading", "total": num(n), "deadline": num(end)}, err
}
func dealCommand(ctx context.Context, tx pgx.Tx, e string, a int64, op, verb string, f Fields) (Fields, error) {
	d, err := loadDeal(ctx, tx, e, f["deal"])
	if err != nil {
		return nil, err
	}
	if d.state != "active" || d.digest != f["digest"] {
		return nil, stale
	}
	if verb == "withdraw" {
		if d.owner != a || d.leader != 0 {
			return nil, restricted
		}
		return Fields{"state": "cancelled", "deal": d.id}, d.unlock(ctx, tx, e, "cancelled")
	}
	p, err := d.policy(ctx, tx, e)
	if verb == "close" && strings.HasPrefix(op, "mx_") {
		var denialCode denial
		if err != nil && !errors.As(err, &denialCode) {
			return nil, err
		}
		if err == nil && !d.due {
			return nil, stale
		}
		if err == nil && d.kind == "auction" && d.leader > 0 {
			var result Fields
			err = pgx.BeginFunc(ctx, tx, func(inner pgx.Tx) error {
				give, _ := legs(d.terms["give"])
				sell, err := read(ctx, inner, e, d.key(give[0].id))
				if err != nil {
					return err
				}
				sell.Side = "exact"
				sell.Expired = false
				if _, err = inner.Exec(ctx, "UPDATE deals SET state='filled' WHERE economy_id=$1 AND id=$2", e, d.id); err != nil {
					return err
				}
				if err = cash(ctx, inner, e, sub(d.hold, "claim"), coins.Release, d.leader, 0, d.hold, 0, 0); err != nil {
					return err
				}
				result, err = settle(ctx, inner, e, op, sell, Order{Actor: d.leader}, d.amount)
				return err
			})
			if err == nil {
				return result, nil
			}
			if !errors.As(err, &denialCode) {
				return nil, err
			}
		}
		return Fields{"state": "expired", "deal": d.id}, d.unlock(ctx, tx, e, "expired")
	}
	if err != nil {
		return nil, err
	}
	if d.due {
		return nil, stale
	}
	if verb == "bid" {
		return d.bid(ctx, tx, e, op, a, parse(f["price"]))
	}
	if verb == "accept" {
		return d.accept(ctx, tx, e, op, a, p)
	}
	return nil, restricted
}
func closeDue(ctx context.Context, tx pgx.Tx, e string) (bool, error) {
	rows, err := tx.Query(ctx, "SELECT id FROM deals WHERE economy_id=$1 AND state='active' ORDER BY end_at,id", e)
	if err != nil {
		return false, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return false, err
	}
	for _, id := range ids {
		d, err := loadDeal(ctx, tx, e, id)
		if err != nil {
			return false, err
		}
		_, err = d.policy(ctx, tx, e)
		var invalid denial
		if err != nil && !errors.As(err, &invalid) {
			return false, err
		}
		if d.due || err != nil {
			raw, err := Run(ctx, tx, e, d.owner, sub(d.digest, "deadline"), "close", Fields{"deal": id, "digest": d.digest})
			return true, effect(raw, err)
		}
	}
	return false, nil
}

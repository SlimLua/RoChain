package market

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"rochain/backend/ledger"
	"rochain/internal/assets"
	"rochain/internal/coins"
	"sort"
	"strconv"
	"strings"
)

type Order struct {
	ID, Def, Trait, Side, Policy, State, Item  string
	Actor, Price, Qty, Filled, Gross, BPS, Seq int64
	Expired                                    bool
}

func read(ctx context.Context, tx pgx.Tx, e, id string) (Order, error) {
	var o Order
	err := tx.QueryRow(ctx, `SELECT id,o.definition_id,trait,side,policy,state,coalesce(i.instance_id,''),actor_id,price,qty,filled,gross,bps,seq,expires<=clock_timestamp()
 FROM market_orders o LEFT JOIN asset_instances i ON i.economy_id=o.economy_id AND i.escrow=o.id
 WHERE o.economy_id=$1 AND id=$2 FOR UPDATE OF o`, e, id).Scan(&o.ID, &o.Def, &o.Trait, &o.Side, &o.Policy, &o.State, &o.Item, &o.Actor, &o.Price, &o.Qty, &o.Filled, &o.Gross, &o.BPS, &o.Seq, &o.Expired)
	if errors.Is(err, pgx.ErrNoRows) {
		err = stale
	}
	return o, err
}
func sub(op, label string) string {
	return fmt.Sprintf("mx_%x", sha256.Sum256([]byte(op+"/"+label)))[:63]
}
func hold(id string, n int64) string { return sub(id, "hold"+num(n)) }
func parse(s string) int64 {
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || num(n) != s {
		return -1
	}
	return n
}
func effect(raw json.RawMessage, err error) error {
	if err != nil {
		return err
	}
	var f Fields
	if err = json.Unmarshal(raw, &f); err != nil {
		return err
	}
	if f["status"] != "committed" {
		return denial(f["code"])
	}
	return nil
}
func cash(ctx context.Context, tx pgx.Tx, e, op, action string, actor, n int64, h string, to, bps int64) error {
	return effect(coins.Run(ctx, tx, coins.Command{Economy: e, Operation: op, Action: action, Actor: actor, Amount: n, HoldID: h, Recipient: to, FeeBPS: bps}))
}
func (o Order) check(ctx context.Context, tx pgx.Tx, e string) (int64, error) {
	if o.State != "active" || o.Expired {
		return 0, stale
	}
	p, err := Review(ctx, tx, e, o.Def, o.Side, o.Price, o.Qty)
	if err != nil {
		return 0, err
	}
	if p.Version != o.Policy || o.BPS != p.BPS {
		return 0, stale
	}
	if err = member(ctx, tx, e, o.Actor, o.Side == "bid"); err != nil {
		return 0, err
	}
	if o.Side == "bid" {
		return 0, nil
	}
	return asset(ctx, tx, e, o.Def, o.Item, o.Trait, o.ID, o.Actor, p.Cooldown)
}
func clear(ctx context.Context, tx pgx.Tx, e string, o Order, state string) error {
	if o.Side == "bid" {
		for j := o.Filled; j < o.Qty; j++ {
			h := hold(o.ID, j)
			if err := cash(ctx, tx, e, sub(h, "refund"), coins.Release, o.Actor, 0, h, 0, 0); err != nil {
				return err
			}
		}
	} else {
		tag, err := tx.Exec(ctx, "UPDATE asset_instances SET escrow=NULL WHERE economy_id=$1 AND escrow=$2", e, o.ID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return errors.New("missing escrow")
		}
	}
	_, err := tx.Exec(ctx, "UPDATE market_orders SET state=$3 WHERE economy_id=$1 AND id=$2 AND state='active'", e, o.ID, state)
	return err
}
func place(ctx context.Context, tx pgx.Tx, e, op string, a int64, f Fields) (Fields, error) {
	def, side, trait := f["definition"], f["side"], f["trait"]
	n, price, ttl := parse(f["quantity"]), parse(f["price"]), parse(f["ttl"])
	if ttl < 1 || ttl > 86400 || side != "exact" && side != "ask" && side != "bid" || side != "bid" && n != 1 {
		return nil, restricted
	}
	p, err := Review(ctx, tx, e, def, side, price, n)
	if err != nil {
		return nil, err
	}
	if p.Version != f["policy"] {
		return nil, stale
	}
	if err = member(ctx, tx, e, a, side == "bid"); err != nil {
		return nil, err
	}
	if side == "bid" {
		var ok bool
		err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM asset_versions v JOIN asset_catalog c USING(economy_id,definition_id)
    JOIN asset_versions cur ON cur.economy_id=c.economy_id AND cur.definition_id=c.definition_id AND cur.definition_version=c.current_version
    WHERE v.economy_id=$1 AND v.definition_id=$2 AND 'v'||v.definition_version::text=$3 AND v.tradable AND cur.tradable AND v.origin='earned')`, e, def, trait).Scan(&ok)
		if err != nil {
			return nil, err
		}
		if !ok || f["item"] != "none" || f["version"] != "0" {
			return nil, restricted
		}
		for j := int64(0); j < n; j++ {
			if err = cash(ctx, tx, e, hold(op, j), coins.Reserve, a, price, "", 0, 0); err != nil {
				return nil, err
			}
		}
	} else {
		v, err := asset(ctx, tx, e, def, f["item"], trait, "", a, p.Cooldown)
		if err != nil {
			return nil, err
		}
		if v != parse(f["version"]) {
			return nil, stale
		}
	}
	_, err = tx.Exec(ctx, `INSERT INTO market_orders(economy_id,id,actor_id,definition_id,trait,side,price,qty,policy,bps,expires)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,clock_timestamp()+make_interval(secs=>$11))`, e, op, a, def, trait, side, price, n, p.Version, p.BPS, ttl)
	if err != nil {
		return nil, err
	}
	if side != "bid" {
		_, err = tx.Exec(ctx, `UPDATE asset_instances SET escrow=$3,lease_generation=NULL,lease_id=NULL,lease_until=NULL WHERE economy_id=$1 AND instance_id=$2`, e, f["item"], op)
	}
	return Fields{"order": op, "state": "active", "fee": num(fee(price*n, p.BPS))}, err
}
func Run(ctx context.Context, tx pgx.Tx, e string, a int64, op, verb string, f Fields) (json.RawMessage, error) {
	if err := lock(ctx, tx, e); err != nil {
		return nil, err
	}
	terms := []string{}
	for k, v := range f {
		terms = append(terms, k+"="+v)
	}
	sort.Strings(terms)
	cmd := ledger.Command{Economy: e, Actor: a, Operation: op, Action: "market." + verb, Terms: terms}
	return ledger.Execute(ctx, tx, cmd, []string{"market/trades"}, func(inner pgx.Tx) (ledger.Outcome, error) {
		result, err := apply(ctx, inner, e, a, op, verb, f)
		var code denial
		if errors.As(err, &code) {
			return ledger.Outcome{Rejection: string(code)}, nil
		}
		if result != nil {
			result["market"] = verb
			if err == nil {
				err = notify(ctx, inner, e)
			}
		}
		return ledger.Outcome{Fields: result}, err
	})
}
func apply(ctx context.Context, tx pgx.Tx, e string, a int64, op, verb string, f Fields) (Fields, error) {
	switch verb {
	case "offer", "auction", "revise":
		return propose(ctx, tx, e, a, op, verb, f)
	case "withdraw", "accept", "bid", "close":
		return dealCommand(ctx, tx, e, a, op, verb, f)
	case "watch", "mute", "remove":
		return subscribe(ctx, tx, e, a, op, verb, f)
	}
	// Trusted direct settlements carry two independently confirmed intents.
	// The HTTP router never accepts direct trades, approvals or recipients.
	if verb == "direct" || verb == "protected" {
		seller := parse(f["seller"])
		price := parse(f["price"])
		if seller < 1 || f["sellerApproval"] == "" || f["buyerApproval"] == "" || f["sellerApproval"] == f["buyerApproval"] {
			return nil, restricted
		}
		p, err := Review(ctx, tx, e, f["definition"], verb, price, 1)
		if err != nil {
			return nil, err
		}
		offer := Order{Actor: seller, Price: price, Qty: 1, Def: f["definition"], Trait: f["trait"], Side: verb,
			Item: f["item"], Policy: f["policy"], BPS: p.BPS, State: "active"}
		v, err := offer.check(ctx, tx, e)
		if err != nil {
			return nil, err
		}
		if v != parse(f["version"]) {
			return nil, stale
		}
		return settle(ctx, tx, e, op, offer, Order{Actor: a}, price)
	}
	if verb == "place" {
		return place(ctx, tx, e, op, a, f)
	}
	if verb == "seen" {
		tag, err := tx.Exec(ctx, "UPDATE market_activity SET seen=true WHERE economy_id=$1 AND actor_id=$2 AND sale=$3", e, a, f["sale"])
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() != 1 {
			return nil, restricted
		}
		return Fields{"state": "seen"}, nil
	}
	o, err := read(ctx, tx, e, f["order"])
	if err != nil {
		return nil, err
	}
	if verb == "cancel" || verb == "expire" {
		if o.Side == "locked" || a != o.Actor {
			return nil, restricted
		}
		if o.State == "active" {
			state := "cancelled"
			if o.Expired {
				state = "expired"
			}
			if verb == "expire" && !strings.HasPrefix(op, "mx_") {
				return nil, restricted
			}
			if err = clear(ctx, tx, e, o, state); err != nil {
				return nil, err
			}
			o.State = state
		}
		return Fields{"order": o.ID, "state": o.State}, nil
	}
	if verb == "buy" {
		if o.Side != "exact" || o.Policy != f["policy"] || o.Price != parse(f["price"]) || o.Item != f["item"] {
			return nil, stale
		}
		return settle(ctx, tx, e, op, o, Order{Actor: a}, o.Price)
	}
	if verb == "match" && strings.HasPrefix(op, "mx_") {
		b, err := read(ctx, tx, e, f["bid"])
		if err != nil {
			return nil, err
		}
		if o.Side != "ask" || b.Side != "bid" || b.Def != o.Def || b.Trait != o.Trait || o.Price > b.Price || a != b.Actor {
			return nil, restricted
		}
		price := o.Price
		if b.Seq < o.Seq {
			price = b.Price
		}
		return settle(ctx, tx, e, op, o, b, price)
	}
	return nil, restricted
}
func settle(ctx context.Context, tx pgx.Tx, e, op string, s, b Order, price int64) (Fields, error) {
	if s.Actor == b.Actor {
		return nil, restricted
	}
	version, err := s.check(ctx, tx, e)
	if err != nil {
		return nil, err
	}
	if err = member(ctx, tx, e, b.Actor, true); err != nil {
		return nil, err
	}
	charge := fee(price, s.BPS)
	if b.ID != "" {
		if _, err = b.check(ctx, tx, e); err != nil {
			return nil, err
		}
		charge = fee(b.Gross+price, b.BPS) - fee(b.Gross, b.BPS)
		if err = cash(ctx, tx, e, sub(op, "unlock"), coins.Release, b.Actor, 0, hold(b.ID, b.Filled), 0, 0); err != nil {
			return nil, err
		}
	}
	h := sub(op, "payment")
	if err = cash(ctx, tx, e, h, coins.Reserve, b.Actor, price, "", 0, 0); err != nil {
		return nil, err
	}
	// Exact integer rate for this leg (pilot prices never exceed 9999).
	rate := (charge*10000 + price - 1) / price
	if err = cash(ctx, tx, e, sub(op, "consume"), coins.Consume, b.Actor, 0, h, s.Actor, rate); err != nil {
		return nil, err
	}
	if s.ID != "" {
		if err = clear(ctx, tx, e, s, "filled"); err != nil {
			return nil, err
		}
	}
	if err = effect(assets.Transfer(ctx, tx, assets.Change{Economy: e, Actor: s.Actor, Operation: sub(op, "move"), Definition: s.Def, Instance: s.Item, ExpectedVersion: version, Settlement: true}, b.Actor)); err != nil {
		return nil, err
	}
	_, err = tx.Exec(ctx, `UPDATE market_orders SET filled=filled+1,gross=gross+$4,state=CASE WHEN filled+1=qty THEN 'filled' ELSE 'active' END
 WHERE economy_id=$1 AND id IN ($2,$3)`, e, s.ID, b.ID, price)
	if err != nil {
		return nil, err
	}
	_, err = tx.Exec(ctx, `INSERT INTO market_activity(economy_id,actor_id,sale,direction,instance_id,amount,fee)
 VALUES($1,$2,$4,'sold',$5,$6,$7),($1,$3,$4,'bought',$5,$6,$7)`, e, s.Actor, b.Actor, op, s.Item, price, charge)
	if s.ID == "" {
		s.ID = op
	}
	return Fields{"order": s.ID, "state": "filled", "item": s.Item, "total": num(price), "fee": num(charge), "net": num(price - charge)}, err
}

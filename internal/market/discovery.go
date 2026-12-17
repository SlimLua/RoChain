package market

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
)

func subscribe(ctx context.Context, tx pgx.Tx, e string, a int64, op, v string, f Fields) (Fields, error) {
	if v == "watch" {
		if err := enabled(ctx, tx, e, f["definition"], "watch"); err != nil {
			return nil, err
		}
		cap, delay := parse(f["price"]), parse(f["cooldown"])
		if cap < 2 || cap > 9999 || delay < 1 || delay > 86400 {
			return nil, restricted
		}
		tag, err := tx.Exec(ctx, `INSERT INTO searches(economy_id,actor_id,id,definition_id,trait,ceiling,cooldown)
   SELECT $1,$2,$3,$4,$5,$6,$7 WHERE (SELECT count(*) FROM searches WHERE economy_id=$1 AND actor_id=$2)<8`, e, a, op, f["definition"], f["trait"], cap, delay)
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() != 1 {
			return nil, restricted
		}
		return Fields{"state": "watching", "watch": op}, nil
	}
	if v == "remove" {
		_, err := tx.Exec(ctx, "DELETE FROM searches WHERE economy_id=$1 AND actor_id=$2 AND id=$3", e, a, f["watch"])
		return Fields{"state": "removed"}, err
	}
	if f["muted"] != "yes" && f["muted"] != "no" {
		return nil, restricted
	}
	tag, err := tx.Exec(ctx, "UPDATE searches SET muted=$4 WHERE economy_id=$1 AND actor_id=$2 AND id=$3", e, a, f["watch"], f["muted"] == "yes")
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() != 1 {
		return nil, restricted
	}
	return Fields{"state": "updated"}, nil
}

// Recompute only from the committed book plus the current command. The
// economy lock serializes threshold transitions, including concurrent workers.
func notify(ctx context.Context, tx pgx.Tx, e string) error {
	_, err := tx.Exec(ctx, `WITH prices AS (
 SELECT s.actor_id,s.id,s.inside,s.muted,s.last_sent,s.cooldown,
 (SELECT min(o.price) FROM market_orders o WHERE o.economy_id=s.economy_id
 AND o.definition_id=s.definition_id AND o.trait=s.trait AND o.side IN ('ask','exact')
 AND o.actor_id<>s.actor_id AND o.state='active' AND o.expires>now() AND o.price<=s.ceiling
 AND o.policy=g.revision::text||'_'||d.revision::text||'_') AS price
 FROM searches s JOIN market_rules d USING(economy_id,definition_id)
 JOIN market_rules g ON g.economy_id=s.economy_id AND g.definition_id='*'
 WHERE s.economy_id=$1 AND d.discovery AND g.discovery AND d.pilot AND g.pilot),
 changes AS (SELECT *,NOT inside AND price IS NOT NULL AND NOT muted AND
 (last_sent IS NULL OR last_sent+make_interval(secs=>cooldown)<=clock_timestamp()) AS send FROM prices),
 updated AS (UPDATE searches s SET inside=c.price IS NOT NULL,last_sent=CASE WHEN c.send THEN clock_timestamp() ELSE s.last_sent END
 FROM changes c WHERE s.economy_id=$1 AND s.actor_id=c.actor_id AND s.id=c.id AND s.inside<>(c.price IS NOT NULL)
 RETURNING s.actor_id,s.id,c.price,c.send)
 INSERT INTO notices(economy_id,actor_id,id,price) SELECT $1,actor_id,id,price FROM updated WHERE send`, e)
	return err
}
func IsDenied(err error) bool { return err == restricted || err == stale }
func Chart(ctx context.Context, tx pgx.Tx, e string, f Fields) (Fields, error) {
	if err := enabled(ctx, tx, e, f["definition"], "watch"); err != nil {
		return nil, err
	}
	interval := parse(f["interval"])
	if interval != 60 && interval != 3600 && interval != 86400 {
		return nil, restricted
	}
	r, err := Insights(ctx, tx, e, f["definition"], f["trait"], interval)
	if err != nil {
		return nil, err
	}
	r.Signals = nil
	if len(r.Candles) > 16 {
		r.Candles = r.Candles[len(r.Candles)-16:]
	}
	b, err := json.Marshal(r)
	if err != nil {
		return nil, err
	}
	var stamp int64
	err = tx.QueryRow(ctx, "SELECT floor(extract(epoch FROM statement_timestamp()))::bigint").Scan(&stamp)
	return Fields{"rows": string(b), "asOf": num(stamp)}, err
}

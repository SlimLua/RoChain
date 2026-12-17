package market

import (
	"context"
	"github.com/jackc/pgx/v5"
)

// Cursor pages are full authoritative slices. Only public fields cross this boundary.
func Page(ctx context.Context, tx pgx.Tx, e string, a int64, f Fields) (Fields, error) {
	var rows []byte
	var stamp string
	var query string
	switch f["view"] {
	case "rules":
		query = `SELECT d.definition_id AS definition,g.revision::text||'_'||d.revision::text||'_' AS policy,
        greatest(g.lo,d.lo)::text AS minimum,least(g.hi,d.hi)::text AS maximum,
        least(g.max_units,d.max_units)::text AS quantity,greatest(g.bps,d.bps)::text AS bps,
        greatest(g.cooldown,d.cooldown)::text AS cooldown,
        g.exact AND d.exact AS exact,g.bundles AND d.bundles AS bundles,
        g.named AND d.named AND g.bundles AND d.bundles AND g.mode<>'exchange' AND d.mode<>'exchange' AS named,
        g.auctions AND d.auctions AND g.exact AND d.exact AS auctions,g.discovery AND d.discovery AS discovery
        FROM market_rules d JOIN market_rules g USING(economy_id)
        WHERE d.economy_id=$1 AND $2::bigint>0 AND $3::bigint=0 AND $4='rules' AND d.definition_id=$5 AND g.definition_id='*'
        AND d.pilot AND g.pilot AND d.mode<>'closed' AND g.mode<>'closed'`
	case "deals":
		query = `SELECT id AS deal,kind,digest,revision::text,terms->>'bps' AS bps,terms-'recipient'-'digest'-'deal' AS terms,
        (owner_id=$2)::text AS mine,(leader=$2)::text AS leading,amount::text AS bid,
        floor(extract(epoch from end_at))::bigint::text AS deadline,floor(extract(epoch from hard_end))::bigint::text AS maximum,
        seq::text AS cursor FROM deals WHERE economy_id=$1 AND (recipient=0 OR recipient=$2 OR owner_id=$2)
        AND state='active' AND end_at>now() AND seq>$3 AND $4='deals' AND ($5='all' OR terms->>'definition'=$5) ORDER BY seq LIMIT 3`
	case "alerts":
		query = `SELECT n.seq::text AS cursor,n.price::text,s.definition_id AS definition,s.trait,n.id AS watch,
        floor(extract(epoch from n.created))::bigint::text AS sent FROM notices n JOIN searches s USING(economy_id,actor_id,id)
        WHERE n.economy_id=$1 AND n.actor_id=$2 AND n.seq>$3 AND $4='alerts' AND $5='all'
        AND n.created>now()-interval '30 days' ORDER BY n.seq LIMIT 10`
	case "searches":
		query = `SELECT id AS watch,definition_id AS definition,trait,ceiling::text,muted::text,cooldown::text FROM searches
        WHERE economy_id=$1 AND actor_id=$2 AND $3::bigint=0 AND $4='searches' AND $5='all' ORDER BY id LIMIT 8`
	case "browse", "mine":
		query = `SELECT o.seq::text AS cursor,o.id AS "order",o.definition_id AS definition,o.trait,o.side,
 o.price::text AS price,o.policy,o.bps::text AS bps,(o.qty-o.filled)::text AS remaining,
 coalesce(i.instance_id,'') AS item,coalesce(i.serial::text,'') AS serial,c.issued::text AS supply,
 coalesce(i.version::text,'') AS version, floor(extract(epoch from o.expires))::bigint::text AS expiry,
 (o.actor_id=$2)::text AS mine
 FROM market_orders o JOIN asset_catalog c USING(economy_id,definition_id)
 LEFT JOIN asset_instances i ON i.economy_id=o.economy_id AND i.escrow=o.id
 WHERE o.economy_id=$1 AND o.seq>$3 AND o.side<>'locked' AND o.state='active' AND o.expires>clock_timestamp()
 AND ($4='browse' OR o.actor_id=$2) AND ($5='all' OR position(lower($5) in lower(o.definition_id))>0)
 ORDER BY o.seq LIMIT 10`
	case "activity":
		query = `SELECT seq::text AS cursor,sale,direction,instance_id AS item,amount::text AS price,fee::text AS fee,seen::text AS seen
 FROM market_activity WHERE economy_id=$1 AND actor_id=$2 AND ($3::bigint=0 OR seq<$3) AND $4='activity' AND $5='all' ORDER BY seq DESC LIMIT 10`
	case "history":
		query = `SELECT seq::text AS cursor,direction,amount::text AS price,floor(extract(epoch from at_time))::bigint::text AS traded
 FROM market_activity WHERE economy_id=$1 AND $2::bigint>0 AND seq>$3 AND $4='history' AND instance_id=$5 AND direction='sold' ORDER BY seq LIMIT 10`
	case "quote":
		query = `SELECT '1' AS cursor,d.definition_id AS definition,'v'||i.definition_version::text AS trait,greatest(d.bps,g.bps)::text AS bps,
 g.revision::text||'_'||d.revision::text||'_' AS policy,greatest(g.lo,d.lo)::text AS minimum,least(g.hi,d.hi)::text AS maximum
 FROM market_rules d JOIN market_rules g USING(economy_id)
 JOIN asset_instances i ON i.economy_id=d.economy_id AND i.definition_id=d.definition_id
 WHERE d.economy_id=$1 AND i.holder_id=$2 AND i.custody='held' AND i.escrow IS NULL AND $3::bigint=0
 AND $4='quote' AND i.instance_id=$5 AND g.definition_id='*' AND d.pilot AND g.pilot AND d.exact AND g.exact AND d.mode<>'closed' AND g.mode<>'closed'`
	default:
		return Fields{"error": "INVALID_REQUEST"}, nil
	}
	err := tx.QueryRow(ctx, `SELECT coalesce(json_agg(p),'[]'),floor(extract(epoch from statement_timestamp()))::bigint::text FROM (`+query+`) p`, e, a, parse(f["cursor"]), f["view"], f["filter"]).Scan(&rows, &stamp)
	return Fields{"rows": string(rows), "asOf": stamp}, err
}

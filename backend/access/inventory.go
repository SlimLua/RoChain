package access

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"rochain/backend/ledger"
)

// The epoch comes from the authenticated session, never from client input.
// Lock the actor head before the instance. An old session may only relinquish
// its own lease after another server has taken over.
func (q *request) inventory(ctx context.Context, tx pgx.Tx) (response, error) {
	var epoch, head int64
	err := tx.QueryRow(ctx, `SELECT epoch FROM actor_sessions WHERE economy_id=$1 AND token_hash=$2 AND expires_at>clock_timestamp()`, q.Economy, digest(q.session)).Scan(&epoch)
	if errors.Is(err, pgx.ErrNoRows) {
		return denied, nil
	}
	if err != nil {
		return response{}, err
	}
	if q.operation == "join" {
		if q.input["cursor"] != "0" {
			return invalid, nil
		}
		_, err = tx.Exec(ctx, `INSERT INTO play_heads VALUES($1,$2,$3)
    ON CONFLICT(economy_id,actor_id) DO UPDATE SET epoch=excluded.epoch WHERE play_heads.epoch<excluded.epoch`, q.Economy, q.actor, epoch)
		if err != nil {
			return response{}, err
		}
	}
	err = tx.QueryRow(ctx, `SELECT epoch FROM play_heads WHERE economy_id=$1 AND actor_id=$2 FOR UPDATE`, q.Economy, q.actor).Scan(&head)
	if errors.Is(err, pgx.ErrNoRows) {
		return denied, nil
	}
	if err != nil {
		return response{}, err
	}
	if head != epoch && q.operation != "release" {
		return denied, nil
	}
	if q.operation == "join" || q.operation == "page" {
		return q.snapshot(ctx, tx, epoch)
	}
	if q.operation == "sync" {
		return q.page(ctx, tx, epoch)
	}

	id, lease := q.input["instanceId"], q.input["leaseId"]
	var version int64
	var active, mine bool
	err = tx.QueryRow(ctx, `SELECT version,coalesce(lease_until>clock_timestamp(),false),
 coalesce(lease_generation=$4 AND lease_id=$5,false) FROM asset_instances
 WHERE economy_id=$1 AND holder_id=$2 AND instance_id=$3 AND custody='held' AND escrow IS NULL FOR UPDATE`,
		q.Economy, q.actor, id, epoch, lease).Scan(&version, &active, &mine)
	if errors.Is(err, pgx.ErrNoRows) {
		return denied, nil
	}
	if err != nil {
		return response{}, err
	}
	switch q.operation {
	case "equip":
		if active || version != q.number("expectedVersion") {
			return denied, nil
		}
		lease = randomToken(16)
	case "release":
		if !mine {
			return denied, nil
		}
		_, err = tx.Exec(ctx, `UPDATE asset_instances SET lease_generation=NULL,lease_until=NULL,lease_id=NULL
   WHERE economy_id=$1 AND instance_id=$2`, q.Economy, id)
		return response{200, map[string]string{"released": lease}}, err
	case "renew", "reward":
		if !active || !mine {
			return denied, nil
		}
	default:
		return invalid, nil
	}
	if q.operation == "reward" {
		result, err := ledger.Reward(ctx, tx, q.Economy, q.input["operationId"], q.actor, id, lease)
		return response{200, result}, err
	}
	tag, err := tx.Exec(ctx, `UPDATE asset_instances SET lease_generation=$3,lease_id=$4,
 lease_until=clock_timestamp()+interval '30 seconds'
 WHERE economy_id=$1 AND instance_id=$2 AND ($5 OR lease_until>clock_timestamp())`, q.Economy, id, epoch, lease, q.operation == "equip")
	if err != nil {
		return response{}, err
	}
	if tag.RowsAffected() != 1 {
		return denied, nil
	}
	return response{200, map[string]string{"instanceId": id, "leaseId": lease, "generation": strconv.FormatInt(epoch, 10), "seconds": "30"}}, nil
}

// Each page projects current ownership for the next 32 changes under one
// statement snapshot. A missing join becomes a tombstone.
func (q *request) page(ctx context.Context, tx pgx.Tx, epoch int64) (response, error) {
	rows, err := tx.Query(ctx, `SELECT b.revision,b.instance_id,coalesce(i.definition_id,''),coalesce(i.version,0),coalesce(i.serial,0)
 FROM bag_changes b LEFT JOIN asset_instances i ON i.economy_id=b.economy_id AND i.instance_id=b.instance_id
 AND i.holder_id=b.actor_id AND i.custody='held' AND i.escrow IS NULL
 WHERE b.economy_id=$1 AND b.actor_id=$2 AND b.revision>$3 ORDER BY b.revision LIMIT 33`, q.Economy, q.actor, q.number("cursor"))
	if err != nil {
		return response{}, err
	}
	defer rows.Close()
	cursor := q.number("cursor")
	records := []string{}
	more := "0"
	for rows.Next() {
		if len(records) == 32 {
			more = "1"
			break
		}
		var id, def string
		var v, s int64
		if err = rows.Scan(&cursor, &id, &def, &v, &s); err != nil {
			return response{}, err
		}
		records = append(records, strings.Join([]string{id, def, strconv.FormatInt(v, 10), strconv.FormatInt(s, 10)}, ":"))
	}
	return response{200, map[string]string{"generation": strconv.FormatInt(epoch, 10), "base": q.input["cursor"], "cursor": strconv.FormatInt(cursor, 10), "items": strings.Join(records, ","), "more": more}}, rows.Err()
}

// Anchor the first page and its high-water mark in one database snapshot.
// Later pages keep this cursor so a final sync catches concurrent changes.
func (q *request) snapshot(ctx context.Context, tx pgx.Tx, epoch int64) (response, error) {
	var cursor int64
	var items []string
	err := tx.QueryRow(ctx, `SELECT CASE WHEN $3='' THEN
 coalesce((SELECT max(revision) FROM bag_changes WHERE economy_id=$1 AND actor_id=$2),0)
 ELSE $4::bigint END,
 ARRAY(SELECT instance_id||':'||definition_id||':'||version::text||':'||serial::text
 FROM asset_instances WHERE economy_id=$1 AND holder_id=$2 AND custody='held' AND escrow IS NULL AND instance_id>$3
 ORDER BY instance_id LIMIT 33)`, q.Economy, q.actor, q.input["after"], q.number("cursor")).Scan(&cursor, &items)
	if err != nil {
		return response{}, err
	}
	more := "0"
	if len(items) > 32 {
		more = "1"
		items = items[:32]
	}
	return response{200, map[string]string{"generation": strconv.FormatInt(epoch, 10), "base": q.input["cursor"], "cursor": strconv.FormatInt(cursor, 10), "items": strings.Join(items, ","), "more": more}}, nil
}

package owner

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"
)

// Only server-selected SQL fragments are concatenated. All explorer input is bound.
func (c *console) browse(ctx context.Context, q request) (json.RawMessage, error) {
	var data json.RawMessage
	args := []any{q.Economy}
	var sql string
	offset, _ := strconv.Atoi(q.Revision)
	if offset < 0 || offset > 10000000 || len(q.Value) > 160 {
		return nil, invalid
	}
	switch q.Action {
	case "feed":
		args = append(args, q.ID)
		sql = recentEvents + ` SELECT coalesce(json_agg(a ORDER BY a.at DESC,a.hash),'[]') FROM events a WHERE NOT EXISTS(SELECT 1 FROM (SELECT hash FROM events ORDER BY at DESC,hash LIMIT 1) h WHERE h.hash=$2)`
	case "wallet":
		holder, ok := number(q.Actor)
		if !ok || holder <= 0 {
			return nil, invalid
		}
		args = append(args, holder)
		sql = `SELECT coalesce(json_agg(a ORDER BY a.name,a.serial::bigint),'[]') FROM (` + itemRows + ` AND i.holder_id=$2)a`
	case "holders":
		sql = `SELECT coalesce(json_agg(a ORDER BY n DESC,holder),'[]') FROM (SELECT holder_id::text holder,count(*) n FROM asset_instances WHERE economy_id=$1 AND custody='held' GROUP BY holder_id)a`
	case "event":
		args = append(args, q.ID)
		sql = `SELECT coalesce(json_agg(a),'[]') FROM (` + eventRows + ` AND (e.event_hash=$2 OR e.previous_hash=$2 OR e.event_hash=(SELECT previous_hash FROM ledger_events WHERE economy_id=$1 AND event_hash=$2 LIMIT 1)))a`
	case "activity", "items", "search":
		cutoff := time.Now()
		if q.Ticket != "" {
			var err error
			cutoff, err = time.Parse(time.RFC3339Nano, q.Ticket)
			if err != nil {
				return nil, invalid
			}
		}
		args = append(args, strings.ToLower(strings.TrimSpace(q.Value)), offset, cutoff)
		if q.Action == "items" || q.Action == "search" {
			args = append(args, q.Definition)
			sql = `SELECT coalesce(json_agg(a),'[]') FROM (` + itemRows + `
 AND i.minted_at<=$4 AND ($5='' OR i.custody=$5)
 AND ($2='' OR lower(i.instance_id)=$2 OR ('#'||i.serial::text)=$2 OR i.holder_id::text=$2 OR strpos(lower(concat_ws(' ',v.display_name,i.definition_id,i.instance_id,i.source_event,n.after_value)), $2)>0)
 ORDER BY i.minted_at DESC,i.instance_id LIMIT 13 OFFSET $3)a`
		} else {
			if q.Value == "" {
				args = []any{q.Economy, offset, cutoff}
				sql = `WITH page AS MATERIALIZED (SELECT * FROM ledger_outbox WHERE economy_id=$1 AND created_at<=$3 ORDER BY created_at DESC,event_id DESC LIMIT 13 OFFSET $2)
 SELECT coalesce(json_agg(a ORDER BY at DESC,hash),'[]') FROM (` + strings.Replace(eventRows, "JOIN ledger_outbox o", "JOIN page o", 1) + `)a`
			} else {
				sql = `SELECT coalesce(json_agg(a),'[]') FROM (` + eventRows + ` AND o.created_at<=$4 AND strpos(lower(concat_ws(' ',e.event_hash,e.stream_id,e.transaction_id,r.actor_id,r.operation_id,r.result->>'instanceId',r.result->>'status',e.payload_hash,oc.target,oc.after_value,convert_from(e.payload,'UTF8')::jsonb->>'action')),$2)>0 ORDER BY o.created_at DESC,o.event_id DESC LIMIT 13 OFFSET $3)a`
			}
		}
	default:
		return nil, invalid
	}
	err := c.db.QueryRow(ctx, sql, args...).Scan(&data)
	return data, err
}

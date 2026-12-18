package owner

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"regexp"
	"rochain/backend/ledger"
	"rochain/internal/assets"
	"strconv"
	"strings"
)

type request struct {
	Economy, ID, Action, Ticket, Definition, Issuer, Actor, Version, Value, Reason, Revision string
}

var invalid = errors.New("invalid or outdated operation")
var ticket = regexp.MustCompile("^[A-Za-z0-9_-]{20,64}$")

const eventRows = `
 SELECT i.serial::text AS serial, v.display_name AS name, o.created_at AS at,e.sequence::text AS seq,e.event_hash AS hash,e.previous_hash AS previous,e.transaction_id::text AS tx,e.payload_hash AS payload,
 oc.action AS edit,oc.after_value AS content,oc.target AS subject,oc.before_value AS prior,e.stream_id AS stream,
 convert_from(e.payload,'UTF8')::jsonb->>'action' AS action,r.actor_id::text AS actor,r.operation_id AS op,
 r.result->>'instanceId' AS id,r.result->>'status' AS status,r.result->>'code' AS code,
 CASE WHEN e.stream_id LIKE 'assets/%' THEN convert_from(e.payload,'UTF8')::jsonb->'terms'->>4 END AS destination
 FROM ledger_events e JOIN ledger_outbox o USING(economy_id,event_id)
 JOIN operation_receipts r USING(economy_id,transaction_id)
 LEFT JOIN owner_changes oc ON oc.economy_id=e.economy_id AND oc.operation=r.operation_id
 LEFT JOIN asset_instances i ON i.economy_id=e.economy_id AND i.instance_id=r.result->>'instanceId'
 LEFT JOIN asset_versions v ON v.economy_id=i.economy_id AND v.definition_id=i.definition_id AND v.definition_version=i.definition_version
 WHERE e.economy_id=$1
`
const itemRows = `
 SELECT i.instance_id AS id,i.definition_id AS def,i.definition_version::text AS edition,i.serial::text AS serial,v.display_name AS name,
 i.holder_id::text AS holder,i.minted_to::text AS original,i.minted_at AS created,i.version::text AS version,i.custody,i.issuer_id AS issuer,i.mint_operation AS mint,
 i.source_event AS source,i.reward_slot::text AS slot,i.escrow,coalesce(i.lease_until>now(),false) AS leased,
 coalesce(n.after_value,'') AS note,coalesce(n.seq::text,'0') AS revision
 FROM asset_instances i JOIN asset_versions v USING(economy_id,definition_id,definition_version)
 LEFT JOIN LATERAL (SELECT seq,after_value FROM owner_changes WHERE economy_id=$1 AND target=i.instance_id AND action='annotate' ORDER BY seq DESC LIMIT 1)n ON true
 WHERE i.economy_id=$1`

var recentEvents = `WITH recent AS MATERIALIZED (
SELECT * FROM ledger_outbox WHERE economy_id=$1 ORDER BY created_at DESC,event_id DESC LIMIT 12
), events AS (` + strings.Replace(eventRows, "JOIN ledger_outbox o", "JOIN recent o", 1) + ")"

func (c *console) read(ctx context.Context, q request) (json.RawMessage, error) {
	var data json.RawMessage
	prefix := recentEvents
	if q.ID != "" {
		prefix = "WITH events AS (" + eventRows + ` AND (r.result->>'instanceId'=$2 OR oc.target=$2))`
	}
	err := c.db.QueryRow(ctx, prefix+`, units AS (`+itemRows+` AND i.instance_id=$2)
SELECT json_build_object('time',now(),
 'totals',(SELECT json_build_object('items',count(*),'held',count(*) FILTER(WHERE custody='held'),'existing',count(*) FILTER(WHERE custody<>'burned'),'quarantined',count(*) FILTER(WHERE custody='quarantined'),'holders',count(distinct holder_id) FILTER(WHERE custody='held'),'transactions',(SELECT count(*) FROM operation_receipts WHERE economy_id=$1 AND transaction_id IS NOT NULL)) FROM asset_instances WHERE economy_id=$1),
 'items',(SELECT coalesce(json_agg(u ORDER BY created DESC,id),'[]') FROM units u),
 'catalog',(SELECT coalesce(json_agg(d),'[]') FROM (
 SELECT c.definition_id AS def,v.display_name AS name,c.current_version::text AS version,c.lifetime_cap::text AS cap,c.issued::text AS issued,coalesce(t.num,'0') AS existing,v.tradable,
 b.issuer_id AS issuer,b.used::text AS used,b.allowance::text AS allowance,k.revoked_at IS NULL AND 'asset.mint'=ANY(k.capabilities) AS enabled,
 coalesce((SELECT max(seq)::text FROM owner_changes WHERE economy_id=$1 AND action='budget' AND target=c.definition_id||'/'||b.issuer_id),'0') AS revision
 FROM asset_catalog c LEFT JOIN (SELECT definition_id,count(*)::text num FROM asset_instances WHERE economy_id=$1 AND custody<>'burned' GROUP BY definition_id)t ON t.definition_id=c.definition_id JOIN asset_versions v ON v.economy_id=c.economy_id AND v.definition_id=c.definition_id AND v.definition_version=c.current_version
 JOIN asset_budgets b ON b.economy_id=c.economy_id AND b.definition_id=c.definition_id
 JOIN access_keys k ON k.economy_id=c.economy_id AND k.key_id=b.issuer_id WHERE c.economy_id=$1 ORDER BY c.definition_id,b.issuer_id)d),
 'events',(SELECT coalesce(json_agg(a),'[]') FROM (SELECT * FROM events ORDER BY at DESC,hash)a),
 'audit',(SELECT coalesce(json_agg(a),'[]') FROM (SELECT seq::text,action,target,actor_id AS actor,reason,before_value AS old,after_value AS value,created AS at,request_id AS ticket,operation FROM owner_changes WHERE economy_id=$1 ORDER BY seq DESC)a),
 'trace',(SELECT coalesce(json_agg(a ORDER BY at DESC),'[]') FROM events a WHERE id=$2 AND stream LIKE 'assets/%'),
 'edits',(SELECT coalesce(json_agg(a ORDER BY at DESC),'[]') FROM (SELECT created AS at,reason,action,after_value AS value FROM owner_changes WHERE economy_id=$1 AND target=$2)a),
 'family',(SELECT coalesce(json_agg(json_build_object('parent',parent,'child',child)),'[]') FROM craft_lineage WHERE economy_id=$1 AND (parent=$2 OR child=$2)),
 'streams',(SELECT coalesce(json_agg(json_build_object('name',stream_id,'head',head_hash,'height',sequence::text,'published',coalesce((SELECT max(last_seq) FROM local_checkpoints l WHERE l.economy_id=$1 AND l.stream_id=s.stream_id),0)::text) ORDER BY sequence DESC),'[]') FROM ledger_streams s WHERE economy_id=$1),
 'hours',(SELECT json_agg(json_build_object('at',bucket,'total',counted)) FROM (
 SELECT bucket,coalesce(max(e.n),0) AS counted FROM generate_series(date_trunc('hour',now())-interval '23 hours',date_trunc('hour',now()),interval '1 hour')bucket
 LEFT JOIN (SELECT date_trunc('hour',o.created_at) AS at,count(*) n FROM ledger_outbox o JOIN ledger_events l USING(economy_id,event_id) JOIN operation_receipts r USING(economy_id,transaction_id) WHERE o.economy_id=$1 AND o.created_at>=date_trunc('hour',now())-interval '23 hours' AND r.result->>'status'='committed' GROUP BY 1)e ON e.at=bucket GROUP BY bucket ORDER BY bucket)bins)
)`, q.Economy, q.ID).Scan(&data)
	return data, err
}
func number(s string) (int64, bool) {
	n, err := strconv.ParseInt(s, 10, 64)
	return n, err == nil && n >= 0 && strconv.FormatInt(n, 10) == s
}

func (c *console) change(ctx context.Context, q request) (map[string]string, error) {
	if !ticket.MatchString(q.Ticket) || len(strings.TrimSpace(q.Reason)) < 3 || len(q.Reason) > 200 || len(q.Value) > 500 {
		return nil, invalid
	}
	raw, _ := json.Marshal(q)
	sum := sha256.Sum256(raw)
	e := q.Economy
	var target string
	err := ledger.Transact(ctx, c.db, func(t pgx.Tx) error {
		if _, err := t.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,708))", e); err != nil {
			return err
		}
		var previous []byte
		err := t.QueryRow(ctx, "SELECT intent,target FROM owner_changes WHERE economy_id=$1 AND request_id=$2", e, q.Ticket).Scan(&previous, &target)
		if err == nil {
			if !bytes.Equal(previous, sum[:]) {
				return invalid
			}
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		err = nil
		var old, value, actor string
		var result json.RawMessage
		op := "owner_" + rand.Text()
		switch q.Action {
		case "define":
			cap, ok := number(q.Version)
			if q.Version == "" {
				cap, ok = 0, true
			}
			if !ok || (cap == 0 && q.Version != "") || !regexp.MustCompile("^[a-zA-Z0-9_-]{1,64}$").MatchString(q.Definition) || strings.TrimSpace(q.Value) == "" || len(q.Value) > 100 {
				return invalid
			}
			target, value, old = q.Definition, q.Value, q.Issuer+"/"+q.Version
			if cap == 0 {
				old = q.Issuer + "/unlimited"
			}
			tag, err := t.Exec(ctx, `INSERT INTO asset_catalog(economy_id,definition_id,current_version,lifetime_cap)
 SELECT $1,$2,1,NULLIF($3::bigint,0) FROM access_keys WHERE economy_id=$1 AND key_id=$4 AND revoked_at IS NULL AND 'asset.mint'=ANY(capabilities) ON CONFLICT DO NOTHING`, e, target, cap, q.Issuer)
			if err != nil || tag.RowsAffected() != 1 {
				return invalid
			}
			if _, err = t.Exec(ctx, "INSERT INTO asset_versions(economy_id,definition_id,definition_version,display_name) VALUES($1,$2,1,$3)", e, target, value); err != nil {
				return err
			}
			if _, err = t.Exec(ctx, "INSERT INTO asset_budgets(economy_id,definition_id,issuer_id,allowance) VALUES($1,$2,$3,NULLIF($4::bigint,0))", e, target, q.Issuer, cap); err != nil {
				return err
			}
		case "record":
			var doc map[string]json.RawMessage
			if json.Unmarshal([]byte(q.Value), &doc) != nil || len(doc) == 0 {
				return invalid
			}
			var a int64
			if err = t.QueryRow(ctx, "SELECT holder_id FROM asset_instances WHERE economy_id=$1 AND instance_id=$2 AND version::text=$3 AND custody='held' FOR UPDATE", e, q.ID, q.Version).Scan(&a); err != nil || strconv.FormatInt(a, 10) != q.Actor {
				return invalid
			}
			actor, target, value = q.Actor, q.ID, q.Value
			old = fmt.Sprintf("%x", sha256.Sum256([]byte(value)))
			_, err = ledger.Execute(ctx, t, ledger.Command{Economy: e, Actor: a, Operation: op, Action: "owner.record", Terms: []string{target, old}}, []string{"owner/records"}, func(pgx.Tx) (ledger.Outcome, error) {
				return ledger.Outcome{Fields: map[string]string{"digest": old}}, nil
			})
		case "reverse":
			var def string
			var a int64
			err = t.QueryRow(ctx, `SELECT i.definition_id,i.holder_id,i.mint_operation FROM asset_instances i
 JOIN owner_changes c ON c.economy_id=i.economy_id AND c.target=i.instance_id AND c.action='mint' AND c.actor_id=i.minted_to::text
 WHERE i.economy_id=$1 AND i.instance_id=$2 AND i.mint_operation=$3 AND i.holder_id=i.minted_to AND i.version=1 AND i.custody='held'
 AND i.escrow IS NULL AND (i.lease_until IS NULL OR i.lease_until<=now()) FOR UPDATE OF i`, e, q.ID, q.Value).Scan(&def, &a, &old)
			if err != nil || strconv.FormatInt(a, 10) != q.Actor || q.Version != "1" {
				return invalid
			}
			target, actor, value = q.ID, q.Actor, "burned"
			result, err = assets.Burn(ctx, t, assets.Change{Economy: e, Operation: op, Actor: a, Definition: def, Instance: target, ExpectedVersion: 1})
		case "annotate", "quarantine":
			target = q.ID
			var custody, def, version, revision string
			var locked bool
			err = t.QueryRow(ctx, `SELECT i.definition_id,i.version::text,i.custody,coalesce(i.holder_id::text,''),i.escrow IS NOT NULL OR coalesce(i.lease_until>clock_timestamp(),false),
 coalesce(n.after_value,''),coalesce(n.seq::text,'0') FROM asset_instances i LEFT JOIN LATERAL
 (SELECT seq,after_value FROM owner_changes WHERE economy_id=$1 AND target=$2 AND action='annotate' ORDER BY seq DESC LIMIT 1)n ON true
 WHERE i.economy_id=$1 AND i.instance_id=$2 FOR UPDATE OF i`, e, target).Scan(&def, &version, &custody, &actor, &locked, &old, &revision)
			if err != nil || version != q.Version || revision != q.Revision || actor != q.Actor {
				return invalid
			}
			if q.Action == "annotate" {
				value = strings.TrimSpace(q.Value)
				if old == value {
					return invalid
				}
			} else {
				if locked || custody != "held" || q.Value != target {
					return invalid
				}
				a, _ := number(actor)
				v, _ := number(version)
				old, value = custody, "quarantined"
				result, err = assets.Quarantine(ctx, t, assets.Change{Economy: e, Actor: a, Definition: def, Operation: op, Instance: target, ExpectedVersion: v})
			}
		case "mint", "budget":
			var used, allowance, cap, version, issued int64
			var revision string
			err = t.QueryRow(ctx, `SELECT b.used,coalesce(b.allowance,-1),coalesce(c.lifetime_cap,0),c.current_version,c.issued,
 coalesce((SELECT max(seq)::text FROM owner_changes WHERE economy_id=$1 AND action='budget' AND target=b.definition_id||'/'||b.issuer_id),'0')
 FROM asset_budgets b JOIN asset_catalog c USING(economy_id,definition_id)
 JOIN access_keys k ON k.economy_id=b.economy_id AND k.key_id=b.issuer_id
 WHERE b.economy_id=$1 AND b.definition_id=$2 AND b.issuer_id=$3 AND k.revoked_at IS NULL AND 'asset.mint'=ANY(k.capabilities) FOR UPDATE OF c,b FOR SHARE OF k`, e, q.Definition, q.Issuer).Scan(&used, &allowance, &cap, &version, &issued, &revision)
			if err != nil || revision != q.Revision || strconv.FormatInt(version, 10) != q.Version {
				return invalid
			}
			if q.Action == "budget" {
				n, ok := number(q.Value)
				if q.Value == "unlimited" && cap == 0 {
					n, ok = -1, true
				}
				if !ok || (n != -1 && n < used) || (cap > 0 && n > cap) || n == allowance {
					return invalid
				}
				old, value, target = strconv.FormatInt(allowance, 10), q.Value, q.Definition+"/"+q.Issuer
				if allowance < 0 {
					old = "unlimited"
				}
				_, err = t.Exec(ctx, "UPDATE asset_budgets SET allowance=NULLIF($4::bigint,-1) WHERE economy_id=$1 AND definition_id=$2 AND issuer_id=$3", e, q.Definition, q.Issuer, n)
			} else {
				a, ok := number(q.Actor)
				if !ok || a < 1 || (allowance >= 0 && used >= allowance) || (cap > 0 && issued >= cap) {
					return invalid
				}
				actor, value = q.Actor, q.Definition
				_, err = t.Exec(ctx, "INSERT INTO asset_rewards(economy_id,source_event,reward_slot,definition_id,definition_version,issuer_id,actor_id) VALUES($1,$2,1,$3,$4,$5,$6)", e, op, q.Definition, version, q.Issuer, a)
				if err != nil {
					return err
				}
				result, err = assets.Mint(ctx, t, op, assets.Reward{Economy: e, Actor: a, Definition: q.Definition, Revision: version, Source: op, Slot: 1, Issuer: q.Issuer})
			}
		default:
			return invalid
		}
		if err != nil {
			return err
		}
		if result != nil {
			var r map[string]string
			if json.Unmarshal(result, &r) != nil || r["status"] != "committed" || r["instanceId"] == "" {
				return invalid
			}
			target = r["instanceId"]
		}
		var operation *string
		if result != nil || q.Action == "record" {
			operation = &op
		}
		_, err = t.Exec(ctx, `INSERT INTO owner_changes(economy_id,request_id,action,target,actor_id,reason,before_value,after_value,intent,operation)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, e, q.Ticket, q.Action, target, actor, q.Reason, old, value, sum[:], operation)
		return err
	})
	return map[string]string{"target": target}, err
}

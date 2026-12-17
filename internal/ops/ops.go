// Package ops is the local operator console. No player or game-server credential grants access.
package ops

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"regexp"
	"rochain/backend/ledger"
	"rochain/internal/coins"
	"rochain/internal/integrity"
	"rochain/internal/market"
)

type Request struct {
	Economy, Staff, Action, Ticket, Definition, Trait, Reason, Item, Issuer string
	Actor, Version, Amount, Seconds                                         int64
}

var denied = errors.New("operator request denied")
var valid = regexp.MustCompile("^[a-zA-Z0-9_-]{1,40}$")

func Execute(ctx context.Context, db *pgxpool.Pool, key string, q Request) (map[string]any, error) {
	e := q.Economy
	if len(key) < 32 || !valid.MatchString(q.Staff) {
		return nil, denied
	}
	digest := sha256.Sum256([]byte(key))
	var result map[string]any
	err := ledger.Transact(ctx, db, func(tx pgx.Tx) error {
		result = map[string]any{}
		var role string
		if err := tx.QueryRow(ctx, "SELECT role FROM operators WHERE economy_id=$1 AND staff=$2 AND digest=$3 FOR SHARE", e, q.Staff, digest[:]).Scan(&role); err != nil {
			return denied
		}
		if q.Action == "dashboard" {
			var data json.RawMessage
			err := tx.QueryRow(ctx, `SELECT json_build_object(
 'supply',(SELECT count(*) FROM asset_instances WHERE economy_id=$1 AND custody<>'burned'),
 'mint24h',(SELECT count(*) FROM asset_instances WHERE economy_id=$1 AND minted_at>now()-interval '24 hours'),
 'burn24h',(SELECT count(*) FROM operation_receipts JOIN ledger_events USING(economy_id,transaction_id) JOIN ledger_outbox USING(economy_id,event_id) WHERE economy_id=$1 AND result->>'custody'='burned' AND created_at>now()-interval '24 hours'),
 'accounts',(SELECT json_object_agg(kind,n) FROM (SELECT kind,sum(balance)::text n FROM coin_accounts WHERE economy_id=$1 GROUP BY kind) a),
 'openOrders',(SELECT count(*) FROM market_orders WHERE economy_id=$1 AND state='active'),
 'recentReviews',(SELECT json_agg(t) FROM (SELECT ticket,action,reason,created FROM operator_log WHERE economy_id=$1 ORDER BY seq DESC LIMIT 40)t))`, e).Scan(&data)
			if err != nil {
				return err
			}
			result["dashboard"] = data
			r, err := market.Insights(ctx, tx, e, q.Definition, q.Trait, 3600)
			result["market"] = r
			return err
		}
		if !valid.MatchString(q.Ticket) || !valid.MatchString(q.Reason) {
			return denied
		}
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,708))", e); err != nil {
			return err
		}
		switch q.Action {
		case "hold", "release", "appeal", "dismiss", "confirm":
			if role != "moderate" || q.Actor < 1 {
				return denied
			}
			if q.Action == "hold" || q.Action == "release" {
				if q.Action == "release" {
					q.Seconds = 0
				} else if q.Seconds < 1 || q.Seconds > 86400 {
					return denied
				}
				tag, err := tx.Exec(ctx, "UPDATE market_members SET hold_until=clock_timestamp()+make_interval(secs=>$3) WHERE economy_id=$1 AND actor_id=$2", e, q.Actor, q.Seconds)
				if err != nil {
					return err
				}
				if tag.RowsAffected() != 1 {
					return denied
				}
			}
		case "stop", "resume":
			if role != "correct" {
				return denied
			}
			tag, err := tx.Exec(ctx, "UPDATE market_rules SET pilot=$3 WHERE economy_id=$1 AND definition_id=$2", e, q.Definition, q.Action == "resume")
			if err != nil {
				return err
			}
			if tag.RowsAffected() != 1 {
				return denied
			}
		case "propose":
			if role != "correct" || q.Actor < 1 || q.Version < 1 {
				return denied
			}
			_, err := tx.Exec(ctx, "INSERT INTO corrections(economy_id,ticket,proposer,actor,item,version,amount,issuer) VALUES($1,$2,$3,$4,$5,$6,$7,$8)", e, q.Ticket, q.Staff, q.Actor, q.Item, q.Version, q.Amount, q.Issuer)
			if err != nil {
				return err
			}
		case "approve":
			if role != "correct" {
				return denied
			}
			var proposer string
			var done bool
			err := tx.QueryRow(ctx, "SELECT proposer,actor,item,version,amount,issuer,settled FROM corrections WHERE economy_id=$1 AND ticket=$2 FOR UPDATE", e, q.Ticket).Scan(&proposer, &q.Actor, &q.Item, &q.Version, &q.Amount, &q.Issuer, &done)
			if err != nil || proposer == q.Staff {
				return denied
			}
			if done {
				result["status"] = "already settled"
				return nil
			}
			var item string
			err = tx.QueryRow(ctx, `SELECT instance_id FROM asset_instances WHERE economy_id=$1 AND instance_id=$2 AND holder_id=$3 AND version=$4 AND escrow IS NULL AND custody='held' AND (lease_until IS NULL OR lease_until<=clock_timestamp()) FOR UPDATE`, e, q.Item, q.Actor, q.Version).Scan(&item)
			if err != nil {
				return denied
			}
			raw, err := coins.Run(ctx, tx, coins.Command{Economy: e, Operation: "mx_correct_" + q.Ticket, Actor: q.Actor, Action: coins.Issue, Amount: q.Amount, Authority: q.Issuer})
			if err != nil {
				return err
			}
			var receipt map[string]string
			if json.Unmarshal(raw, &receipt) != nil || receipt["status"] != "committed" {
				return denied
			}
			result["receipt"] = receipt
			if _, err = tx.Exec(ctx, "UPDATE corrections SET settled=true WHERE economy_id=$1 AND ticket=$2", e, q.Ticket); err != nil {
				return err
			}
		default:
			return denied
		}
		_, err := tx.Exec(ctx, "INSERT INTO operator_log(economy_id,staff,action,ticket,subject,reason) VALUES($1,$2,$3,$4,$5,$6)", e, q.Staff, q.Action, q.Ticket, q.Actor, q.Reason)
		result["status"] = "recorded"
		return err
	})
	if err != nil {
		return nil, err
	}
	if q.Action == "dashboard" {
		result["reconciliationAlert"] = integrity.Check(ctx, db, e) != nil
	}
	return result, nil
}

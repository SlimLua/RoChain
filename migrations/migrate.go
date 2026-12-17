// Package migrations owns the database schema. Released files are append-only.
package migrations

import (
	"context"
	"crypto/sha256"
	"embed"
	"fmt"
	"io/fs"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed *.sql
var scripts embed.FS

type migration struct {
	name, sql, digest string
}

func load() []migration {
	names, err := fs.Glob(scripts, "*.sql")
	if err != nil || len(names) == 0 {
		panic("no embedded migrations")
	}
	var all []migration
	for _, name := range names {
		b, err := scripts.ReadFile(name)
		if err != nil {
			panic(err)
		}
		all = append(all, migration{name, string(b), fmt.Sprintf("%x", sha256.Sum256(b))})
	}
	return all
}

var plan = load()

// Schema metadata belongs to the whole database. No economic data lives here.
func Apply(ctx context.Context, db *pgxpool.Pool) (int, error) {
	applied := 0
	err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		// Serialize bootstrap too, including the first CREATE TABLE.
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(728301)"); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
            name text PRIMARY KEY,
            sha256 text NOT NULL,
            applied_at timestamptz NOT NULL DEFAULT now()
        )`); err != nil {
			return err
		}
		n, err := checkHistory(ctx, tx)
		if err != nil {
			return err
		}
		for _, m := range plan[n:] {
			if _, err := tx.Exec(ctx, m.sql); err != nil {
				return fmt.Errorf("%s: %w", m.name, err)
			}
			if _, err := tx.Exec(ctx, "INSERT INTO schema_migrations(name, sha256) VALUES ($1,$2)", m.name, m.digest); err != nil {
				return err
			}
			applied++
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return applied, nil
}

type queryer interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

func checkHistory(ctx context.Context, q queryer) (int, error) {
	rows, err := q.Query(ctx, `SELECT name, sha256 FROM schema_migrations ORDER BY name COLLATE "C"`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var name, digest string
		if err := rows.Scan(&name, &digest); err != nil {
			return 0, err
		}
		if n >= len(plan) || name != plan[n].name || digest != plan[n].digest {
			return 0, fmt.Errorf("migration history mismatch at %s", name)
		}
		n++
	}
	return n, rows.Err()
}

// Ready consults PostgreSQL on each probe. A cached success cannot hide an outage.
func Ready(ctx context.Context, db *pgxpool.Pool) error {
	n, err := checkHistory(ctx, db)
	if err != nil {
		return err
	}
	if n != len(plan) {
		return fmt.Errorf("pending migrations")
	}
	_, err = db.Exec(ctx, `SELECT e.economy_id,e.display_name,e.environment,u.enabled,
        k.generation,s.expires_at,r.operation_id,r.transaction_id FROM economies e
        LEFT JOIN approved_universes u USING(economy_id,environment)
        LEFT JOIN access_keys k USING(economy_id,environment,universe_id)
        LEFT JOIN actor_sessions s USING(economy_id,key_id)
        LEFT JOIN operation_receipts r USING(economy_id) LIMIT 0`)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `SELECT c.intent_hash,t.value,s.head_hash,e.event_hash,o.delivered_at
        FROM command_claims c, test_counters t, ledger_streams s, ledger_events e, ledger_outbox o LIMIT 0`)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `SELECT c.current_version,v.tradable,b.allowance,r.reward_slot,i.custody
        FROM asset_catalog c,asset_versions v,asset_budgets b,asset_rewards r,asset_instances i LIMIT 0`)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `SELECT b.used,a.balance,p.amount,h.state FROM coin_budgets b,
        coin_accounts a,coin_postings p,coin_holds h LIMIT 0`)
	return err
}

// Package access binds every request to a provisioned economy and server.
package access

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"regexp"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// This binary only runs against disposable development storage.
const Environment = "development"

type Capability string

const (
	Market           Capability = "market.trade"
	Inventory        Capability = "inventory.use"
	OpenSession      Capability = "session.open"
	ReadReceipt      Capability = "receipt.read"
	InspectIssuer    Capability = "issuer.inspect"
	ReadRegistry     Capability = "staff.read"
	WriteRegistry    Capability = "staff.write"
	IncrementCounter Capability = "counter.increment"
	MintAsset        Capability = "asset.mint"
	BurnAsset        Capability = "asset.burn"
	QuarantineAsset  Capability = "asset.quarantine"
	ReadSupply       Capability = "asset.supply"
	IssueCoins       Capability = "coin.issue"
	SinkCoins        Capability = "coin.sink"
	ReserveCoins     Capability = "coin.reserve"
	ReleaseCoins     Capability = "coin.release"
	ReadCoins        Capability = "coin.read"
)

type Binding struct {
	Economy, KeyID, Server, Universe string
}

var identifier = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

func decimal(s string) bool {
	n, err := strconv.ParseInt(s, 10, 64)
	return err == nil && n > 0 && strconv.FormatInt(n, 10) == s
}

func (b Binding) valid() bool {
	return identifier.MatchString(b.Economy) && identifier.MatchString(b.KeyID) &&
		identifier.MatchString(b.Server) && decimal(b.Universe)
}

func digest(secret string) []byte {
	h := sha256.Sum256([]byte(secret))
	return h[:]
}

func randomToken(size int) string {
	b := make([]byte, size)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// Registry is an operator-side interface. Never expose provisioning via a player request.
type Registry struct{ DB *pgxpool.Pool }

var ErrDenied = errors.New("access denied")

func (r Registry) SetUniverse(ctx context.Context, economy, universe string, enabled bool) error {
	if !identifier.MatchString(economy) || !decimal(universe) {
		return ErrDenied
	}
	_, err := r.DB.Exec(ctx, `INSERT INTO approved_universes(economy_id, environment, universe_id, enabled)
        VALUES ($1,$2,$3,$4) ON CONFLICT (economy_id,environment,universe_id)
        DO UPDATE SET enabled=excluded.enabled`, economy, Environment, universe, enabled)
	return err
}

// Issue returns the full bearer once. Only the digest of the random part is stored.
func (r Registry) Issue(ctx context.Context, b Binding, rpm int, caps ...Capability) (string, error) {
	if !b.valid() || len(caps) == 0 || len(caps) > 17 || rpm < 1 || rpm > 10000 {
		return "", ErrDenied
	}
	permissions := make([]string, len(caps))
	for i, cap := range caps {
		switch cap {
		case Market, Inventory, OpenSession, ReadReceipt, InspectIssuer, ReadRegistry, WriteRegistry, IncrementCounter,
			MintAsset, BurnAsset, QuarantineAsset, ReadSupply,
			IssueCoins, SinkCoins, ReserveCoins, ReleaseCoins, ReadCoins:
			permissions[i] = string(cap)
		default:
			return "", ErrDenied
		}
	}
	secret := randomToken(32)
	tag, err := r.DB.Exec(ctx, `INSERT INTO access_keys
        (economy_id, key_id, environment, universe_id, server_id, secret_hash, capabilities, requests_per_minute)
        SELECT economy_id,$4,environment,universe_id,$5,$6,$7,$8 FROM approved_universes
        WHERE economy_id=$1 AND environment=$2 AND universe_id=$3 AND enabled`,
		b.Economy, Environment, b.Universe, b.KeyID, b.Server, digest(secret), permissions, rpm)
	if err != nil {
		return "", err
	}
	if tag.RowsAffected() != 1 {
		return "", ErrDenied
	}
	return b.KeyID + "." + secret, nil
}

// Rotate preserves scope and quota. Only one operator can replace a given generation.
func (r Registry) Rotate(ctx context.Context, economy, keyID string, generation int64) (string, error) {
	secret := randomToken(32)
	tag, err := r.DB.Exec(ctx, `UPDATE access_keys SET secret_hash=$5, generation=generation+1
        WHERE economy_id=$1 AND environment=$2 AND key_id=$3 AND generation=$4 AND revoked_at IS NULL`,
		economy, Environment, keyID, generation, digest(secret))
	if err != nil {
		return "", err
	}
	if tag.RowsAffected() != 1 {
		return "", ErrDenied
	}
	return keyID + "." + secret, nil
}

func (r Registry) Revoke(ctx context.Context, economy, keyID string) error {
	tag, err := r.DB.Exec(ctx, `UPDATE access_keys SET revoked_at=clock_timestamp()
        WHERE economy_id=$1 AND environment=$2 AND key_id=$3 AND revoked_at IS NULL`,
		economy, Environment, keyID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrDenied
	}
	return nil
}

type principal struct {
	Binding
	generation int64
	actor      int64
}

var errLimited = errors.New("quota exhausted")

// Keep the key and allowlist locked through the protected operation. A revocation
// cannot finish between successful validation and commit.
func (p *principal) authorize(ctx context.Context, tx pgx.Tx, secret string, cap Capability) error {
	var granted bool
	err := tx.QueryRow(ctx, `SELECT k.generation,$7=ANY(k.capabilities)
        FROM access_keys k JOIN approved_universes u USING (economy_id,environment,universe_id)
        WHERE k.economy_id=$1 AND k.environment=$2 AND k.key_id=$3 AND k.universe_id=$4
          AND k.server_id=$5 AND k.secret_hash=$6 AND k.revoked_at IS NULL AND u.enabled
        FOR UPDATE OF k FOR SHARE OF u`, p.Economy, Environment, p.KeyID, p.Universe,
		p.Server, digest(secret), string(cap)).Scan(&p.generation, &granted)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrDenied
	}
	if err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `UPDATE access_keys SET
        (requests,window_start) = (SELECT
            CASE WHEN active THEN requests+1 ELSE 1 END,
            CASE WHEN active THEN window_start ELSE statement_timestamp() END
            FROM (SELECT window_start > statement_timestamp()-interval '1 minute' AS active) w)
        WHERE economy_id=$1 AND key_id=$2 AND environment=$3
        AND (window_start IS NULL OR window_start <= statement_timestamp()-interval '1 minute'
            OR requests<requests_per_minute)`,
		p.Economy, p.KeyID, Environment)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errLimited
	}
	if !granted {
		return ErrDenied
	}
	return nil
}

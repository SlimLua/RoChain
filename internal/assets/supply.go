package assets

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5"
	"rochain/backend/ledger"
)

type Supply struct {
	Issued, Circulating, Quarantined, Burned int64
}

// Report replays only the verified ledger outcomes. The catalog supplies
// the configured ceiling, never the counts.
func Report(ctx context.Context, tx pgx.Tx, eco, definition string) (map[string]string, error) {
	h := ledger.Head{Economy: eco, Stream: stream(definition)}
	var cap int64
	if err := tx.QueryRow(ctx, "SELECT coalesce(lifetime_cap,0) FROM asset_catalog WHERE economy_id=$1 AND definition_id=$2", eco, definition).Scan(&cap); err != nil {
		return nil, err
	}
	err := tx.QueryRow(ctx, `SELECT sequence,head_hash FROM ledger_streams
        WHERE economy_id=$1 AND stream_id=$2 FOR SHARE`, eco, h.Stream).Scan(&h.Sequence, &h.Hash)
	var s Supply
	if err == nil {
		events, err := ledger.Events(ctx, tx, eco, h.Stream)
		if err != nil {
			return nil, err
		}
		s, err = Replay(h, events, definition)
		if err != nil {
			return nil, err
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if cap > 0 && s.Issued > cap {
		return nil, errors.New("event supply exceeds cap")
	}
	limit, left := "unlimited", "unlimited"
	if cap > 0 {
		limit, left = number(cap), number(cap-s.Issued)
	}
	return map[string]string{"definitionId": definition, "lifetimeCap": limit, "issued": number(s.Issued),
		"circulating": number(s.Circulating), "quarantined": number(s.Quarantined), "burned": number(s.Burned),
		"remaining": left}, nil
}

func Replay(h ledger.Head, events []ledger.Event, definition string) (Supply, error) {
	return replay(h, events, definition, make(map[string]itemState))
}

type itemState struct {
	holder                                                      string
	version                                                     int64
	closed                                                      bool
	serial, revision, issuer, source, slot, mintedTo, operation string
}

func replay(h ledger.Head, events []ledger.Event, definition string, items map[string]itemState) (Supply, error) {
	if h.Stream != stream(definition) {
		return Supply{}, ErrInvalid
	}
	bodies, err := ledger.Verify(h, events)
	if err != nil {
		return Supply{}, err
	}
	rewards := make(map[[2]string]bool)
	var s Supply
	for i, b := range bodies {
		r, terms := b.Result, b.Terms
		bad := func() error { return fmt.Errorf("invalid asset event at sequence %d", i+1) }
		// Store the authenticated actor in private event terms so we can verify
		// the intent digest and custody without consulting mutable rows.
		actorIndex := 3
		switch b.Action {
		case "asset.mint":
			if len(terms) != 6 {
				return Supply{}, bad()
			}
			actorIndex = 5
		case "asset.transfer":
			if len(terms) != 5 {
				return Supply{}, bad()
			}
		case "asset.burn", "asset.quarantine":
			if len(terms) != 4 {
				return Supply{}, bad()
			}
		default:
			return Supply{}, bad()
		}
		actor := terms[actorIndex]
		actorID, err := strconv.ParseInt(actor, 10, 64)
		cmd := ledger.Command{Economy: h.Economy, Operation: r["operationId"], Actor: actorID, Action: b.Action, Terms: terms}
		if err != nil || actorID < 1 || actor != number(actorID) || terms[0] != definition || cmd.Digest() != b.IntentHash {
			return Supply{}, bad()
		}
		if r["status"] == "rejected" {
			continue
		}
		instance := r["instanceId"]
		item, exists := items[instance]
		if r["status"] != "committed" || r["definitionId"] != definition || !id.MatchString(instance) ||
			item.closed || r["version"] != number(item.version+1) {
			return Supply{}, bad()
		}
		if b.Action == "asset.mint" {
			slot := [2]string{terms[3], terms[4]}
			if exists || rewards[slot] || r["serial"] != number(s.Issued+1) ||
				r["definitionVersion"] != terms[1] || r["custody"] != "held" {
				return Supply{}, bad()
			}
			rewards[slot] = true
			s.Issued++
			s.Circulating++
			items[instance] = itemState{holder: actor, version: 1, serial: r["serial"], revision: terms[1],
				issuer: terms[2], source: terms[3], slot: terms[4], mintedTo: actor, operation: r["operationId"]}
			continue
		}
		if !exists || terms[1] != instance || terms[2] != number(item.version) ||
			(b.Action != "asset.quarantine" && item.holder != actor) {
			return Supply{}, bad()
		}
		switch b.Action {
		case "asset.transfer":
			recipient, err := strconv.ParseInt(terms[4], 10, 64)
			if err != nil || recipient < 1 || number(recipient) != terms[4] || terms[4] == actor || r["custody"] != "held" {
				return Supply{}, bad()
			}
			item.holder = terms[4]
		case "asset.burn":
			if r["custody"] != "burned" {
				return Supply{}, bad()
			}
			item.holder, item.closed = "", true
			s.Burned++
			s.Circulating--
		case "asset.quarantine":
			if r["custody"] != "quarantined" {
				return Supply{}, bad()
			}
			item.closed = true
			s.Quarantined++
			s.Circulating--
		}
		item.version++
		items[instance] = item
	}
	return s, nil
}

// Command live generates synthetic grants only in a newly seeded development sandbox.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5"
	"log"
	"math/rand/v2"
	"os"
	"rochain/backend"
	"rochain/backend/ledger"
	"rochain/internal/assets"
	"time"
)

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
func main() {
	if os.Getenv("ROCHAIN_SIMULATE") != "fresh-sandbox" {
		log.Fatal("Use rochain.ps1 live")
	}
	ctx := context.Background()
	db, err := backend.Open(ctx)
	check(err)
	defer db.Close()
	const eco = "eco_01"
	var ok bool
	check(db.QueryRow(ctx, "SELECT environment='development' AND NOT EXISTS(SELECT FROM asset_instances WHERE economy_id=$1) FROM economies WHERE economy_id=$1", eco).Scan(&ok))
	if !ok {
		log.Fatal("Requires empty development economy")
	}
	names := []string{"Greed Island Ring", "Scarlet Eyes Reliquary", "Blue Planet", "Gon's Fishing Rod", "Killua's Yo-Yo", "Kurapika's Dowsing Chain", "Angel's Breath Card", "Phantom Troupe Coin", "Hunter License", "Skill Hunter", "Hisoka's Playing Card", "Ging's Memory Card", "Thorfinn's Dagger", "Thors' Sword", "Askeladd's Sword", "Thorkell's Dane Axe", "Canute's Sword", "Bjorn's Seax", "Floki's Spear", "Snake's Curved Sword", "Jomsviking Longsword", "Hild's Crossbow", "Garm's Spear"}
	cat := assets.Catalog{DB: db}
	for i, name := range names {
		id := fmt.Sprintf("relic_%02d", i)
		check(cat.Publish(ctx, assets.Definition{Economy: eco, ID: id, Name: name, Version: 1, Tradable: true}))
		check(cat.SetUnlimitedAllowance(ctx, eco, id, "issuer"))
	}

	fmt.Println("ROCHAIN  /  LIVE SIMULATION     eco_01    60 drops + 10 swaps per second    30 minutes")
	fmt.Println("Synthetic players 91000–91249  |  Ctrl+C stops and discards this sandbox")
	type slot struct {
		id, def, name   string
		holder, version int64
	}
	pool := []slot{}
	var minted, trades int
	start := time.Now()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for batch := 0; batch < 18000; batch++ {
		<-ticker.C
		fresh := make([]slot, 6)
		for i := range fresh {
			j := rand.IntN(len(names))
			fresh[i] = slot{"", fmt.Sprintf("relic_%02d", j), names[j], int64(91000 + rand.IntN(250)), 1}
		}
		check(ledger.Transact(ctx, db, func(tx pgx.Tx) error {
			for i, x := range fresh {
				n := int64(batch*6 + i + 1)
				r := assets.Reward{Economy: eco, Issuer: "issuer", Source: "live_relic_drop", Definition: x.def, Revision: 1, Slot: n, Actor: x.holder}
				if _, err := tx.Exec(ctx, "INSERT INTO asset_rewards(economy_id,source_event,reward_slot,definition_id,definition_version,issuer_id,actor_id) VALUES($1,$2,$3,$4,1,$5,$6)", eco, r.Source, n, x.def, r.Issuer, x.holder); err != nil {
					return err
				}
				raw, err := assets.Mint(ctx, tx, fmt.Sprintf("live_drop_%08d", n), r)
				if err != nil {
					return err
				}
				var result map[string]string
				if err = json.Unmarshal(raw, &result); err != nil {
					return err
				}
				if result["status"] != "committed" {
					return fmt.Errorf("mint failed: %s", result["code"])
				}
				fresh[i].id = result["instanceId"]
			}
			return nil
		}))
		minted += len(fresh)
		pool = append(pool, fresh...)
		a, b := rand.IntN(len(pool)), rand.IntN(len(pool))
		if pool[a].holder == pool[b].holder {
			continue
		}
		left, right := pool[a], pool[b]
		err := ledger.Transact(ctx, db, func(tx pgx.Tx) error {
			for leg, x := range []slot{left, right} {
				recipient := right.holder
				if leg == 1 {
					recipient = left.holder
				}
				raw, e := assets.Transfer(ctx, tx, assets.Change{Economy: eco, Operation: fmt.Sprintf("sim_swap_%08d_%d", batch, leg), Definition: x.def, Instance: x.id, Actor: x.holder, ExpectedVersion: x.version, Settlement: true}, recipient)
				if e != nil {
					return e
				}
				var result map[string]string
				if e = json.Unmarshal(raw, &result); e != nil {
					return e
				}
				if result["status"] != "committed" {
					return fmt.Errorf("swap declined: %s", result["code"])
				}
			}
			return nil
		})
		if err != nil {
			log.Print(err)
			continue
		}
		pool[a].holder, pool[b].holder = right.holder, left.holder
		pool[a].version++
		pool[b].version++
		trades++
		fmt.Printf("%s   +6 drops   SWAP   %d  %-24s ↔  %d  %s\n", time.Now().Format("15:04:05.000"), left.holder, left.name, right.holder, right.name)
		if batch%10 == 9 {
			fmt.Printf("   %d minted  |  %d swaps  |  %.0f items/min  |  Search player %d\n", minted, trades, float64(minted)/time.Since(start).Minutes(), left.holder)
		}
	}
	fmt.Println("Simulation complete. Explorer remains open.")
}

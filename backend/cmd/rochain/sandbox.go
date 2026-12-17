package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"

	"rochain/backend/access"
	"rochain/internal/assets"
	"rochain/internal/coins"
)

// Explicit dev-only bootstrap. The launcher removes this directory on exit.
func sandboxKeys(ctx context.Context, registry access.Registry) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(filepath.Dir(exe), "keys.json"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	keys := map[string]map[string]string{}
	for _, eco := range []string{"eco_01", "eco_02"} {
		if err := registry.SetUniverse(ctx, eco, "1001", true); err != nil {
			return err
		}
		keys[eco] = map[string]string{}
		for id, caps := range map[string][]access.Capability{
			"player": {access.Market, access.Inventory, access.OpenSession, access.ReadReceipt, access.IncrementCounter, access.ReadCoins, access.ReserveCoins, access.ReleaseCoins},
			"issuer": {access.InspectIssuer, access.OpenSession, access.ReadReceipt, access.MintAsset, access.BurnAsset, access.IssueCoins, access.SinkCoins, access.ReadCoins},
			"staff":  {access.ReadRegistry, access.WriteRegistry, access.OpenSession, access.ReadReceipt, access.ReadSupply, access.QuarantineAsset},
		} {
			binding := access.Binding{Economy: eco, KeyID: id, Server: "sandbox", Universe: "1001"}
			token, err := registry.Issue(ctx, binding, 120, caps...)
			if err != nil {
				return err
			}
			keys[eco][id] = token
		}
		if err := coins.SetAllowance(ctx, registry.DB, eco, "issuer", 1000000); err != nil {
			return err
		}
		if _, err := registry.DB.Exec(ctx, `INSERT INTO market_rules(economy_id,definition_id,revision,mode,pilot,exact,lo,hi,max_units,bps,cooldown)
            VALUES($1,'*',1,'exchange',true,false,2,9999,4,0,60),($1,'sky_shard',1,'exchange',true,false,2,9999,4,0,60)`, eco); err != nil {
			return err
		}
		if _, err := registry.DB.Exec(ctx, `INSERT INTO market_members(economy_id,actor_id,valid_until,capacity)
            VALUES($1,1234,now()+interval '1 hour',40),($1,5678,now()+interval '1 hour',40)`, eco); err != nil {
			return err
		}
		catalog := assets.Catalog{DB: registry.DB}
		if err := catalog.Publish(ctx, assets.Definition{Economy: eco, ID: "sky_shard", Name: "Sky Shard", Version: 1, Cap: 100, Tradable: true}); err != nil {
			return err
		}
		if err := catalog.SetAllowance(ctx, eco, "sky_shard", "issuer", 10); err != nil {
			return err
		}
		if err := catalog.Authorize(ctx, assets.Reward{Economy: eco, Definition: "sky_shard", Revision: 1, Issuer: "issuer", Source: "quest_001", Slot: 1, Actor: 1234}); err != nil {
			return err
		}
	}
	return json.NewEncoder(f).Encode(keys)
}

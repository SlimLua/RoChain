# Crafting and lineage

Migration 0009 adds trusted backend transformations. No game client or HTTP role can publish a recipe, mint its outputs or write lineage directly.

## Provision a recipe

Publish earned definitions for ore and gem in the same economy. Provision a mint-capable issuer with a gem allowance and a valid member with inventory capacity. In a disposable operator session insert an immutable recipe.

```sql
INSERT INTO craft_recipes
(economy_id, recipe, revision, issuer, material, material_version, consume,
 product, product_version, produce)
VALUES ('craft_lab','forge',1,'ore','ore',1,2,'gem',1,2);
```

Each revision accepts one material definition and version and yields one product definition and version. Counts range from 1 through 16. Publish a higher revision to supersede a recipe. Older confirmed operations remain recoverable. For an emergency stop disable the invoking adapter and revoke a dedicated issuer.

## Confirm and commit

Resolve the actor from the authenticated session, select a server-owned issuer and show the exact input serials, versions, recipe revision and output quantity. Save the operation ID before confirmation. In trusted Go code use [assets.Craft](../internal/assets/craft.go) inside the existing transaction wrapper.

```go
var result json.RawMessage
err := ledger.Transact(ctx, db, func(tx pgx.Tx) error {
    var err error
    result, err = assets.Craft(ctx, tx, assets.Transformation{
        Economy: "craft_lab", Issuer: "ore", Recipe: "forge", Revision: 1,
        Operation: operationID, Actor: actor,
        Inputs: []assets.Unit{{ID: first, Version: 1}, {ID: second, Version: 1}},
    })
    return err
})
```

Use the receipt only after commit. A committed result contains consumed quantity and comma-separated output IDs in slot order. A rejection has no partial effects. A transport or commit error needs recovery against the same operation and terms. A changed selection needs new confirmation.

Inputs are sorted by unique instance ID. Each must be held by the actor, unleased, outside escrow and past its trade cooldown. Both the original and current material definitions must allow trading for a tradable result. Only earned origins are supported. Nontradable outputs retain that restriction through their immutable mint version. Supply caps and issuer allowances still apply to every grant.

## Inspect provenance

```sql
SELECT parent, child FROM craft_lineage
WHERE economy_id='craft_lab' AND operation_id='make'
ORDER BY parent, child;
```

The view connects every consumed unit to each fresh output. Count quantities in craft_units, where each serial occupies one slot. A two-for-two transformation has four edges but consumes two units. Regroup splits or merges display stacks only by redistributing the same distinct IDs. It rejects duplicates, omissions and inflated totals. Always resolve eligibility again inside Craft.

Run the [integrity check](../internal/assets/lineage.go) before resuming after an incident. Replay checks recipe counts, provenance slots, spent inputs, new serial order and receipt agreement. Preserve all history. Repair economic mistakes via reviewed compensation.

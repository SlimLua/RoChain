# Sessions and fast inventory

Use one [player client](../sdk/README.md) on the trusted server. Its key needs `session.open`, `inventory.use` and `receipt.read`. Derive the actor from the invoking player. Persist only reference IDs and pending operation IDs in ordinary progress. A saved entry cannot create ownership or authorize an equip.

```luau
local actor = tostring(player.UserId)
if client.open(actor):await().status ~= "ok" then return end
local bag = assert(client.inventory(actor))
local joined = bag.join(pendingOperationIds, savedSlotIds)
if not joined then return end
-- Replace saved references with joined.references.
-- Keep unresolved entries from joined.receipts pending.
local items = bag.list()
local key = joined.references[1]
if key and items[key] and bag.equip(key) then
    -- In gameplay, check bag.use(key) each time before a local effect.
    -- A local use check never authorizes a durable reward.
end
```

- `bag.list()` returns a shallow copy of frozen records. `bag.use(id)` checks the current local lease. Both run without network I/O. Run `bag.sync()` after custody changes or on a refresh signal.
- Schedule `bag.maintain()` from a separate server task about every five seconds. It renews only equipped items with ten seconds or less of local validity left. Each due lease costs one request before retries. A failed renewal cannot extend local validity. Schedule this work within the server request budget.
- Stop local gameplay effects and call `bag.release(id)` before moving an item. This disables local use before the call yields. Only a matching acknowledgement confirms release. A missing reply leaves the authority in charge of safe expiry. Call `client.forget(actor)` on departure. Reopen and rejoin before the five-minute authentication session expires, releasing equipped items first when possible.
- `bag.reward(id, operationId)` exercises one disposable counter point under a live lease. Use one durable ID for the effect. Recover uncertain outcomes through receipts. This demonstration does not issue coins or assets. Existing issuer commands remain separate trusted operations.

## Authority and ordering

The [migration](../migrations/0006_inventory.sql) assigns a monotonic epoch when a session opens. Joining advances the economy and actor head only if the epoch is newer. Issuer sessions do not move the play head. The [API](../backend/access/inventory.go) locks that head before the asset. It checks actor, custody, version on equip, and exact generation and lease ID for renewal and rewards. A superseded job may relinquish its own lease. It cannot reclaim the head by replaying join.

PostgreSQL grants 30 seconds. The SDK uses 25 seconds measured from before queueing. A renewal arriving after the previous local cutoff cannot reactivate use. A disconnected server can continue purely local effects until its cutoff. A newer job must wait for release or database expiry. Transfer, burn and quarantine check under lock, with a database trigger as a second guard. Lease updates do not change ownership version or supply.

A custody trigger advances per-actor revisions transactionally for both sides of a move. The first snapshot page reads current holdings and the high-water mark together. Pages contain up to 32 rows. A multi-page load catches up from its initial cursor before exposing slots. Deltas project current holdings or a removal marker. The SDK checks generation, base cursor and contiguous progress before applying a page. Instance IDs, definition IDs, versions and serials are delimited by colons, records by commas. IDs exclude both separators.

## Scope and rollback

No live Roblox teleport, cloud secrets or production HTTP were exercised. Delta history has no pruning in this sandbox. No background task starts automatically.

Stop the disposable sandbox, restore the M06 source and start a fresh cluster. Never remove migration 0006 from a database already using it. No live migration was performed.

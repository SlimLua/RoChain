# Market integration

The trusted player server calls `client.market(actor, verb, operationId, fields):await()`. All fields and IDs are strings. Use the same immutable operation ID and payload after an uncertain response. Store pending IDs before submitting. Recover with `client.recover(actor, operationId)`. Never send a raw client table to this method. Resolve every offer from server state, confirm exact terms and refuse extra fields. See [the wire schema](openapi.json).

## Read models

Use `page` with view, cursor and filter. Start at cursor "0". Use "all" as the default filter. Decode result.data.rows as JSON after status ok. Read result.data.asOf for server time. A page is a new statement snapshot. Restart at zero on a cursor gap.

| View | Contents |
|---|---|
| browse, mine | Ten active orders. Filter by definition substring. |
| history | Ten completed sales for a public instance ID supplied as filter. |
| activity | Ten most recent personal notifications. Acknowledge with seen and sale. |
| rules | Filter by exact definition. Read effective mode, features, revision, fee and price and quantity limits before building a pooled order. |
| quote | Use a held instance ID as filter. Current policy and price bounds for exact listing. |
| deals | Three open offers and auctions visible to the caller. Filter by exact definition or all. |
| searches, alerts | Personal saved searches and ten price notifications. |

```luau
local result = client.market(actor, "page", "read", {
    view = "browse", cursor = "0", filter = "all",
}):await()
if result.status == "ok" then
    local rows = game:GetService("HttpService"):JSONDecode(result.data.rows)
    -- Render public fields. Request a separate confirmation before Buy.
end
```

## Exact and pooled orders

Use place with definition, trait, side, price, quantity, policy, ttl, item and version. Use exact for a selected serial, ask for one equivalent serialized unit or bid for up to 16. A bid uses item "none" and version "0". Policy is the combined economy and definition revision returned by the service. The item version changes with custody. Trait is "v" plus the immutable definition version. Choose a TTL in seconds from 1 through 86,400. Use cancel with order or buy with order, item, price and policy. Never pass a recipient on Buy.

## Offers

An offer can request up to four serialized units per side, within one definition and trait. Give and want contain comma-separated instance.version pairs. Quantity equals the number of unique IDs. Price is the COIN amount the accepting party pays. Use "0" for pure barter. Recipient "0" publishes the wanted terms. A specific actor requires named offers and protected, monitored or open mode at both levels.

```luau
local terms = {
    definition = "sky", trait = "v1", policy = policy,
    give = first..".1,"..second..".1,"..third..".1",
    want = left..".1,"..right..".1", recipient = "0",
    price = "500", ttl = "3600",
}
local r = client.market(actor, "offer", durableId, terms):await()
```

Use real versions from authority. The proposer locks the offered units. The recipient confirms the current deal and digest through accept. The service rechecks every requested ID, current capacity and cash under lock. A revise command from the proposer includes the prior deal and digest plus all replacement terms. It changes the digest and invalidates prior consent. A recipient counterproposal needs its own offer and consent. Withdraw takes deal and digest. Policy changes invalidate incompatible terms. Requote before submitting a new proposal.

## Auctions

Use auction with definition, trait, policy, one give pair, price, increment, ttl, window and extension. All timing values are seconds. The opening price and fee are fixed by the accepted terms. Show the seller fee, current leading price, increment, end time, window and hard maximum before confirming. Bid requires deal, digest and price. Only one leading bidder gets the reserved delivery slot. The first valid equal bid under the database lock wins. The current leader cannot raise their own bid. Replacements refund the former leader atomically.

Each accepted late bid keeps at least window seconds on the clock, capped at the original end plus extension. Window is 0–300. Extension is 0–900. Only a seller without a leading bid may withdraw. The worker seals at expiry. An ineligible winner causes refund and return, with no fallback to an old bidder. A stopped worker delays release. Restart the worker against the same writer.

## Discovery

Use watch with definition, trait, price and cooldown. Up to eight saved searches per actor. Cooldown is 1–86,400 seconds. A qualifying exact or pooled ask at or below the ceiling enters the threshold, excluding the subscriber's own offers. A new crossing requires leaving the threshold first. Crossings during cooldown or mute are suppressed. Mute takes watch and muted ("yes" or "no"). Remove takes watch and erases that subscription and its notices. No alert creates an order. Refresh and require explicit confirmation.

Use chart with definition, trait and interval ("60", "3600" or "86400"). Decode rows as one report with up to 16 candles. Sparse means the service withholds a reference price. See [signal rules](operations.md).

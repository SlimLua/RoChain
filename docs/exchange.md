# RoChain sandbox exchange

Open [the local Studio place](../outputs/RoChainExchange.rbxlx) and press Play. This is a disposable preview. It uses no credentials. Try buying Sky Shard #184, listing an item from Bag, cancelling it and checking Activity. Stop Play to reset.

## Studio gallery

[Browse](ExchangeBrowse.jpg) · [Passport](SkyPassport.jpg) · [Activity](ExchangeActivity.jpg) · [Compact phone layout](PhoneCompact.jpg) · [Filtered phone layout](PhoneFilter.jpg) · [Xbox tab selection](XboxShoulder.jpg)

The preview uses simulated counterparties. Live deployment remains unverified.

## Recovery and import

[Game.new](../sdk/RoChain/Game.luau) takes a player client, issuer client, durable journal and trusted actor. Its load and reconnect methods reconcile pending commands before replacing saved slots with authoritative references. Its save method returns references only. Persist ordinary progression separately. Host code calls maintain periodically, stops equipped effects before release, and disables economic actions while readOnly is true.

Use a stable, preauthorized source event and reward slot. Derive one operation ID for that source. The journal's put(actor, op, terms) must atomically insert or compare all terms, pending(actor) must enumerate unfinished entries, and finish(actor, op, instance) must be idempotent. Keep completed keys. A timeout cannot justify a fresh operation or independent refund. A production storage adapter is a host dependency.

[DryRun](../internal/importplan/plan.go) accepts LegacyID, Owner, Definition and Origin plus an explicit definition allowlist. It emits rows with SourceID or Problem. Source IDs hash the versioned economy and legacy ID.

1. Freeze all legacy writers and drain outstanding grants. Capture the original export and its checksum. Keep the old inventory read-only through reconciliation.
2. Run the manifest twice against the same export. Compare staged counts and IDs per owner and definition. Resolve discrepancies separately. Never infer that a duplicate is authentic.
3. Before authority writes, abort by discarding staging and unfreezing the old writer. After any authoritative grant, keep legacy writes disabled. Reconcile receipts and use audited corrections. Restoring an old save cannot reverse a transfer.

| Path | Authority |
|---|---|
| Quest, loot, promo, mail or staff grant | Scoped issuer, approved source and journal. No client mint. |
| Save, load, teleport, equipment, drops | References and leases only. No ownership in saves or world pickups. |
| Exact listing, pooled sale, cancel, timeout | Locked serialized instance, immutable terms and atomic settlement. |
| Direct gift, handoff, barter, bundle, crafting or auction | No public routes. Internal direct settlement trusts the host to verify both approvals. Legacy transfer is blocked for managed economies. |
| Burn, quarantine or admin recovery | Existing scoped operations. Escrow and active leases block custody changes. No reissue through activity. |
| Old saves, duplicate imports or unknown provenance | Dry-run exceptions or filtered references only. |

## Authority and pilot choices

[Migration 0007](../migrations/0007_market.sql) adds economy and asset rules, member checks, orders, escrow and activity. The trusted operator provisions an economy rule named `*`, individual definition rules and time-limited member eligibility. Default absence denies trading. A change advances the policy revision. Both levels must authorize the route. The stricter limits, larger cooldown and higher fee apply. The five modes are closed, exchange, protected, monitored and open. Exact offers require separate opt-in. Both the minted version and current definition must be tradable and earned. The catalog rejects other origins. A managed direct settlement is internal only. Approval IDs are supplied by trusted code, with no public consent workflow in this build.

The player key needs market.trade, session.open, inventory.use, coin.read and receipt.read. The [SDK](../sdk/RoChain/Core.luau) uses client.market(actor, verb, op, fields) with a stable operation ID. Only page, place, buy, cancel and seen are routed over HTTP. Reserve the mx_ prefix for internal payment and transfer commands. The server derives recipients and validates terms. Pages expose at most ten rows, with an as-of timestamp and cursor. Refresh restarts from the first page. Activity loads the ten latest events. Inventory catches gaps with a new authoritative load. Passports show ledger-backed custody in the connected gateway. No public blockchain proof is claimed.

The dedicated Studio preview uses [Preview](../ui/Preview.luau). A configured development host can supply a player client in [Exchange.server.luau](../ui/Exchange.server.luau) for [Gateway](../ui/Gateway.luau). The UI covers the exact lane. Pooled books use the server SDK and worker. Development secrets, a durable outgoing intent journal for full server crashes, and live hosting are outside the preview. In-memory tickets are single-use and expire after 30 seconds. After a full crash reconcile the saved operation ID through recover and refresh authoritative inventory, activity and balance.

## Orders and workers

Each market command locks the economy, claims the stable intent, then locks its order and asset. The outer ledger savepoint contains coin and custody commands, activity, receipts, outbox and events. Each leg has its own deterministic private ID. A rejection discards staged changes. The escrowed asset stays with its seller and counts against capacity. Equip, burn and other transfers are locked. Expiry uses PostgreSQL time. Incompatible orders cannot settle and the worker returns their holds.

Pilot bounds are 2–9,999 COIN, 1–16 units, 1–86,400 seconds and up to 2,500 seller fee basis points. Definition version is the trait class. The pilot has no randomized modifiers. Submit one ask per serial. Bids reserve one full limit hold per requested unit. A partial fill releases that unit and consumes only the resting price within the same commit. Fees round down on cumulative bid gross and each fill pays the difference. The sandbox converts that amount into an exact per-leg rate under the price ceiling. Cancelling returns all unfilled holds. Edits require cancellation and a fresh sequence.

Run `rochain work eco_01` with the same disposable database environment as the API. The worker rebuilds priority from SQL, excludes self-fills and handles one invalidation or fill per commit. A stopped worker delays refunds and matching while reservations remain locked. Economy-wide serialization and scanning the active book suit small sandbox tests. No production throughput claim.

## Rollback

Stop Play and the disposable worker and server. Restore M07 sources and create a fresh sandbox. No data was published or imported. Do not remove migration 0007 from an existing cluster. If adapting to persistent data, freeze writes and reconcile every open hold, escrow, receipt and journal before switching writers.

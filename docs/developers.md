# RoChain developer guide

## First trade in one command

Clone or extract the repository to a writable directory. Open PowerShell 7.2+ there on Windows x64 with curl.exe and tar.exe available. The first run downloads pinned Go and PostgreSQL archives and Go dependencies.

```powershell
.\rochain.ps1 demo
```

The [demo](../scripts/demo.ps1) starts a fresh local service, grants one Sky Shard and 200 COIN to the respective seller and buyer, then crosses a 90 ask with a 110 bid. Look for `worked=true`, `integrity=ok` and a PASS with 110 available to the buyer, zero held and 90 to the seller. The database disappears on exit.

For interactive work run `.\rochain.ps1 dev` and follow [the access example](access.md) in another shell. Temporary credentials expire after one hour. The dev launcher serves requests. Matching requires a worker with the same database configuration. Use `rochain work eco_01` for continuous processing or follow the demo's one-shot step. Keep loopback credentials local.

## Integration map

Start with the disposable sandbox. Only the Go service writes economic state. A trusted game server supplies the actor, chooses immutable operation IDs and keeps the credentials. A Roblox client can select a server-created offer. It cannot choose a recipient, grant ownership or confirm payment.

| Task | Guide |
|---|---|
| Try a simulated exchange in Studio | [Standalone preview](../ui/README.md) |
| Start the API and database | [Windows setup](../README.md) |
| Authenticate and rotate keys | [Access](access.md) |
| Add inventory and rewards | [Server SDK](../sdk/README.md), [sessions](inventory.md), [assets](assets.md) |
| Handle earned coins and receipts | [Currency](currency.md), [ledger](ledger.md) |
| Try trading | [Studio exchange and import](exchange.md) |
| Integrate the extended API | [Market commands](market-api.md) |
| Inspect individual items and issue grants | [Owner dashboard](owner-dashboard.md) |
| Review alerts and corrections | [Operations](operations.md) |
| Transform items in trusted Go code | [Crafting and lineage](crafting.md) |
| Check a signed record offline | [Checkpoint worker and verifier](checkpoints.md) |
| Assess deployment readiness | [Deployment checklist](pilot.md), [scaling guidance](scaling.md) |

The M23 kit keeps Luau SDK 0.20.0 and HTTP API v1. M21 and M22 are backend integrations. M23 adds a disposable benchmark. None requires new Roblox client permissions.

## Install the server package

Install Rokit first. From the kit root run the following commands. The plan previews paths. The installer refuses to replace modified SDK files.

```powershell
$env:PATH="$HOME\.rokit\bin;$env:PATH"
rokit install
.\sdk\install.ps1 -Project .\Sample -Plan
.\sdk\install.ps1 -Project .\Sample
rojo build .\Sample\rochain-0.20.0.project.json -o .\Sample\Sample.rbxlx
```

The generated place contains ServerScriptService.RoChain only. For an existing game map that module to `vendor/RoChain/0.20.0` relative to the project root. Keep gameplay scripts separate. Try the [mock adapter](../sdk/examples/Example.server.luau) and the [exchange preview](../outputs/RoChainExchange.rbxlx).

For a hosted integration provision an isolated economy, bind its environment and universe, publish a definition and issue separate player and issuer keys. Configure a reachable HTTPS host and server secrets as shown in [SDK setup](../sdk/README.md). Enable HTTP only in the intended test experience. The local demo does not exercise Roblox HTTPS or secret storage.

Apply [exchange.sql](../sdk/presets/exchange.sql) once to a fresh sandbox with the economy and definition variables set. Skip existing rules such as the dev fixture. The baseline permits pooled exchange only. Review [isolated.sql](../sdk/presets/isolated.sql) before enabling individual features. Named offers remain disabled. Check both economy and definition rules.

## Read a trading policy

After opening the actor session with the server SDK, check policy before rendering price controls. Treat an empty response or failed read as unavailable. Recheck terms at confirmation.

```luau
local result = client.market(actor, "page", "rules", {
    view = "rules", cursor = "0", filter = "sky_shard",
}):await()
if result.status ~= "ok" then return end
local policy = game:GetService("HttpService"):JSONDecode(result.data.rows)[1]
if not policy then return end
-- Use the returned bounds and fee to prepare the confirmation.
```

Keep integer wire values as decimal strings. Persist the operation ID with the exact confirmed intent before writing. On timeout reopen the actor session if needed, then recover the receipt. Retry only with the same payload and ID. A changed price or revision needs new consent and a new ID. [Market examples](market-api.md) cover each flow.

## Versions and rollback

| SDK | HTTP API | Database tested | Coverage |
|---|---|---|---|
| 0.13.0 | v1 | 0008, 0010 and 0011 | Legacy client build and inventory read |
| 0.20.0 | v1 | 0008, 0010 and 0011 | Current market actions and policy reads |

1. Back up the database and rehearse restore. Use [import dry run](../internal/importplan) and [migration notes](exchange.md) before importing existing items. Resolve conflicts before issuing anything.
2. Apply forward migrations in order. Install the new SDK alongside the old one. Switch the mapping in a test project and check inventory, receipts and disabled flags.
3. To roll back, pause new offers, drain outstanding actions and recover pending receipts. Run `.\sdk\install.ps1 -Project .\Sample -Version 0.13.0` and switch to its versioned mapping. Keep the applied schema in place. The M23 archive uses 0010. The explorer requires 0014. Leave a compatible worker available for open obligations. Never erase ledger entries to undo a release.

Two clean automated integrations took 7.63 and 7.62 seconds with tools already installed. Each built three versions in sequence and read inventory over local HTTP. Initial provisioning and human setup time are excluded. The pooled-only configuration needed a rules read independent of the exact listing quote. That read is now included.

## Rotation and support

From trusted backend code use `Registry.Rotate(ctx, economy, keyID, generation)`. Install the replacement in the scoped server secret store and reopen sessions. Old sessions for that key are invalidated. Use `Registry.Revoke` for retirement or compromise. Confirm old access fails and the new identity can read only its own economy. Keep issuer credentials separate.

For a support case capture UTC time, environment, economy, SDK version, operation ID, status and a sanitized receipt. Omit keys, bearer headers, job tokens and personal information. Check readiness, then receipt state and [operator diagnostics](operations.md). Stop trading on unexplained differences and follow [recovery steps](pilot.md).

## Reading market data

Use the chart view for completed sales of one definition. Choose 60, 3,600 or 86,400 seconds per candle. All times are UTC Unix seconds. The bid and ask spread is the lowest active pooled ask minus the highest bid in the same trait class. Missing sides yield no spread. A negative value can indicate pending matching.

Sentinel observes trades. It has no automatic enforcement. Treat a missing reference as insufficient data. Never fall back to a listing as a completed sale.

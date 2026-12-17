# M04 serialized collectibles

## Optional supply limits

Leave `Definition.Cap` unset (zero in Go) for unlimited supply. Set a positive cap for a limited edition. Keep that choice across versions. Every mint still requires authorization and receives a unique serial and instance ID. Use `Catalog.SetUnlimitedAllowance(ctx, economy, definition, issuer)` to enable an issuer on an uncapped definition without a quota. Use `SetAllowance` for a finite quota. Zero there means no grants, and you cannot lower a quota below usage.

## Local example

Run `.\rochain.ps1 dev` and copy the printed path to the temporary key file. In a second PowerShell window, run the following example. Both responses should show serial 1 with the same instance and transaction IDs. The report should show one circulating and 99 remaining.

```powershell
$keys = Get-Content -LiteralPath (Read-Host 'Path to keys.json') -Raw | ConvertFrom-Json
$base = 'http://127.0.0.1:8080/v1/economies/eco_01'
$h = @{
    Authorization = "Bearer $($keys.eco_01.issuer)"
    'X-RoChain-Environment' = 'development'
    'X-RoChain-Universe' = '1001'
    'X-RoChain-Server' = 'sandbox'
}
$s = Invoke-RestMethod -NoProxy "$base/sessions" -Method Post -Headers $h -ContentType application/json -Body '{"userId":"1234"}'
$h['X-RoChain-Session'] = $s.session
$body = '{"definitionId":"sky_shard","definitionVersion":"1","sourceEvent":"quest_001","rewardSlot":"1"}'
1..2 | ForEach-Object {
    Invoke-RestMethod -NoProxy "$base/assets/mint/op_grant" -Method Post -Headers $h -ContentType application/json -Body $body
}
$h.Remove('X-RoChain-Session')
$h.Authorization = "Bearer $($keys.eco_01.staff)"
Invoke-RestMethod -NoProxy "$base/supply/sky_shard" -Headers $h
Remove-Variable keys,h,s
```

Each economy starts with one fictional earned Sky Shard definition, version 1, a lifetime cap of 100 and an issuer allowance of 10. Only one source slot is authorized in dev. Another operation ID for the same slot returns `REWARD_CLAIMED`.

## Server contract

Use the [standard headers](access.md) under `/v1/economies/{economyId}`. Open a session with the same key used for the command. Include its token in `X-RoChain-Session` for each POST. Only the server may assert the actor at session opening. Never accept a client-supplied holder, issuer, serial or instance ID for minting.

| Command | Required JSON string fields | Authority |
|---|---|---|
| POST `/assets/mint/{operationId}` | `definitionId`, `definitionVersion`, `sourceEvent`, `rewardSlot` | Issuer key and recipient's session |
| POST `/assets/burn/{operationId}` | `definitionId`, `instanceId`, `expectedVersion` | Burn-capable key and current holder's session |
| POST `/assets/quarantine/{operationId}` | `definitionId`, `instanceId`, `expectedVersion` | Quarantine-capable key and staff session |
| GET `/supply/{definitionId}` | Empty body | Staff key with supply capability |

Definition, source and instance IDs follow the existing opaque ID rules. Slots start at 1. Slots and versions use canonical positive decimal strings. Use the [receipt recovery protocol](ledger.md) for missing replies. A retry of an old successful mint returns its original receipt even after transfer or burn. It grants no new custody.

## Catalog, custody and locks

[Catalog](../internal/assets/catalog.go) is a trusted Go provisioning interface. Publish successive immutable definition versions, configure a per-definition issuer allowance, then authorize a durable event and slot for an exact actor, issuer and version. The HTTP API cannot authorize rewards. Only the current version can mint. Advancing the catalog leaves old unclaimed authorizations stale. The trusted reward producer must coordinate revisions. Existing instances keep their original version.

After authentication, command claim and the `assets/{definitionId}` stream lock, mint locks the catalog, checks the immutable authorization, checks prior use and cap, consumes one budget unit and increments the serial allocator. The grant row retains the original recipient, source, slot, issuer, catalog version, serial, operation and database timestamp. It commits with the receipt, event and outbox row. Rollback consumes neither allowance nor serial.

Custody changes take the same stream lock, then a shared catalog lock and an exclusive instance lock. Each requires a held, unleased instance at the expected version. The actor must own the instance except when staff quarantine it. Each successful change advances the version once.

- The [internal transfer primitive](../internal/assets/custody.go) requires a different recipient and tradability in both the original and current definitions. Only trusted Go code can call it. No player transfer endpoint exists.
- Quarantine preserves the holder and prevents subsequent changes. Release is outside M04.
- Burn clears the holder and preserves the retired row, serial and source slot permanently. A database trigger rejects updates to retired rows, changes to provenance and deletion. Privileged schema changes remain outside this guarantee.

## Supply and verification

The [report](../internal/assets/supply.go) reads the configured lifetime cap from the catalog, locks the stream head for a consistent read and verifies the chain before replay. Private event terms include the actor and transfer recipient for custody verification. The report returns only aggregate counts. Rejections make no change to supply.

- `issued` counts all successful mints across versions, including later burns.
- `circulating` counts held items. Quarantined items retain custody outside circulation.
- `issued = circulating + quarantined + burned`.
- For capped items, `remaining = lifetimeCap - issued`. For uncapped items, both fields return the string `unlimited`. Current existence is `issued - burned`. Burning never restores allowance or capacity.

A definition's writes serialize on one stream. Supply reads replay its full history while holding a shared head lock. These are sandbox choices for correctness at small scale. A missing or altered interior event fails verification. The [uncheckpointed tail limitation](ledger.md) still applies.

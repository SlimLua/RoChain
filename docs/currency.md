# M05 earned currency

## Local example

Start `.\rochain.ps1 dev` and use the temporary key file path in a second PowerShell window. On a fresh run, the first read returns 200 available and 800 held. The second returns 1000 available and zero held. Repeating these operation IDs returns the original receipts. A balance read always reflects current state.

```powershell
$keys = Get-Content -LiteralPath (Read-Host 'Path to keys.json') -Raw | ConvertFrom-Json
$base = 'http://127.0.0.1:8080/v1/economies/eco_01'
function New-RoChainSessionHeaders($key) {
    $h = @{
        Authorization = "Bearer $key"
        'X-RoChain-Environment' = 'development'
        'X-RoChain-Universe' = '1001'
        'X-RoChain-Server' = 'sandbox'
    }
    $s = Invoke-RestMethod -NoProxy "$base/sessions" -Headers $h -Method Post -ContentType application/json -Body '{"userId":"1234"}'
    $h['X-RoChain-Session'] = $s.session
    return $h
}
$issuer = New-RoChainSessionHeaders $keys.eco_01.issuer
$player = New-RoChainSessionHeaders $keys.eco_01.player
Invoke-RestMethod -NoProxy "$base/coins/issue/reward_01" -Headers $issuer -Method Post -ContentType application/json -Body '{"amount":"1000"}'
Invoke-RestMethod -NoProxy "$base/coins/reserve/hold_01" -Headers $player -Method Post -ContentType application/json -Body '{"amount":"800"}'
Invoke-RestMethod -NoProxy "$base/coins" -Headers $player
Invoke-RestMethod -NoProxy "$base/coins/release/release_01" -Headers $player -Method Post -ContentType application/json -Body '{"holdId":"hold_01"}'
Invoke-RestMethod -NoProxy "$base/coins" -Headers $player
Remove-Variable keys,issuer,player
```

All [coin routes](access.md) require a server credential and its own `X-RoChain-Session`. The body contains exactly one string field. Use `amount` for issue, sink and reserve, or `holdId` for release. For a reward, persist the issuance operation ID with its durable source before sending. Two different issuance IDs represent two different commands. See [receipt recovery](ledger.md) after an uncertain outcome.

## Accounting

One COIN is one integer minor unit. Only the earned sandbox currency is enabled. Player IDs are positive. Owner zero identifies system accounts. Each posting carries the command's transaction ID. Every transaction must sum to zero within its economy and currency. Go checks the legs before applying them. A deferred PostgreSQL constraint checks the set again at commit.

| Action | Debit | Credit |
|---|---|---|
| Issue | Source | Actor available |
| Sink | Actor available | Sink |
| Reserve | Actor available | Actor held |
| Release | Actor held | Same actor available |
| Consume | Actor held | Recipient available plus fee account |

The source has a nonpositive balance equal to negative lifetime issuance. All other balances stay nonnegative. Sinking coins never restores an issuer's budget. The dev issuer has a 1,000,000-unit lifetime budget per economy. The source and sink capabilities are separate. Player keys have neither.

The reserve operation ID becomes the hold ID. Release and consume lock the owner's active hold and resolve its full amount. Each hold closes once. The same command ID returns its receipt. A new close command against a closed or foreign hold returns a terminal `NOT_AVAILABLE` receipt. An insufficient debit returns `INSUFFICIENT_FUNDS`. Inspect the receipt's status even on HTTP 200.

Consumption is internal only. It requires a different positive recipient ID and a fee from 0 to 9,999 basis points selected by trusted code. Zero disables fees. For a full hold, the fee is the floor of the gross amount times the rate divided by 10,000. The implementation splits the gross into quotient and remainder before multiplying. For 800 at 200 basis points, the recipient gets 784 and the fee account gets 16. There is no client-directed transfer, external payment or partial fill.

## Exact arithmetic

- The sandbox ceiling is **9,007,199,254,740,991** units (2^53 − 1) per amount, balance magnitude and lifetime issuance in one economy. Valid positive inputs range from 1 through that ceiling. Fractions, signs, leading zeroes, exponent notation and JSON numbers fail validation.
- Go uses signed 64-bit integers. PostgreSQL stores bigint and uses exact numeric aggregation for sums. Two bounded values and the at-most-three journal legs fit safely in int64. The source limit bounds all coins ever created. A command that would exceed it returns `BALANCE_LIMIT`.
- JSON carries decimal strings. Luau numbers represent all consecutive integers through the selected ceiling. Preserve strings through transport and display, validate before any conversion, and leave fee multiplication to the server. Opaque IDs and larger user IDs stay strings.

## Transactions and integrity

After the key, operation claim and sorted stream locks, the currency command locks its issuer budget or active hold where applicable. It then creates and locks accounts in ascending numeric owner and account-kind order. Each economy has one `currency/COIN` stream. This favors deterministic ordering in a small sandbox and serializes writes for that currency.

The [command implementation](../internal/coins/command.go) writes inside the ledger savepoint. A business rejection discards staged writes while recording a final rejection. A technical failure aborts the outer transaction. The rollback test stages an asset transfer and hold consumption with separate claims inside one PostgreSQL transaction, then forces an error before commit. Neither claim survives. An eventual marketplace settlement still needs its own single logical command and shared receipt in M11.

[The checker](../internal/integrity/check.go) uses one read-only, repeatable-read snapshot per economy. It stops on the first inconsistency and performs no repairs. It verifies journal sums, bounds, balances, open holds, issuer usage, transaction legs and receipt data in the event stream. It also replays each asset definition and compares serials, provenance, holder, version, custody and lifetime issuance. Full replay uses memory proportional to history. The [ledger trust limit](ledger.md) still applies.

Stop dev with Ctrl+C to discard the cluster and credentials.

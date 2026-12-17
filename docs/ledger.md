# M03 command engine and ledger

## Try a safe retry

Start `.\rochain.ps1 dev`. Run this in another PowerShell window using the path printed by the launcher. The example uses a synthetic actor and the default HTTP port. The two submissions and the lookup should return the same transaction ID and counter value.

```powershell
$keys = Get-Content -LiteralPath (Read-Host 'Path to keys.json') -Raw | ConvertFrom-Json
$h = @{
    Authorization = "Bearer $($keys.eco_01.player)"
    'X-RoChain-Environment' = 'development'
    'X-RoChain-Universe' = '1001'
    'X-RoChain-Server' = 'sandbox'
}
$base = 'http://127.0.0.1:8080/v1/economies/eco_01'
$session = Invoke-RestMethod -NoProxy "$base/sessions" -Headers $h -Method Post -ContentType application/json -Body '{"userId":"1234"}'
$h['X-RoChain-Session'] = $session.session
$op = 'op_example_01'
1..2 | ForEach-Object {
    Invoke-RestMethod -NoProxy "$base/counter/$op" -Headers $h -Method Post -ContentType application/json -Body '{"amount":"1"}'
}
Invoke-RestMethod -NoProxy "$base/receipts/$op" -Headers $h
Remove-Variable keys,h,session
```

The accepted amount is a positive canonical decimal string up to 9223372036854775807. The per-actor test counter stops at 1000000. An increment exceeding the remaining capacity produces a permanent `rejected` receipt with code `COUNTER_LIMIT`. A `committed` receipt contains the new decimal value. Both return HTTP 200 and include `operationId` and `transactionId`. Inspect the status before using the result. No counter value buys anything.

## Recovery and transaction boundaries

The caller must retain an operation ID before the first send. Retry that same ID with the same normalized terms. An ID is unique per economy. A different actor or intent under that ID receives HTTP 409 `INTENT_CONFLICT`. A different actor trying to look up the receipt receives 404. The same actor can recover it through a fresh authorized session.

Malformed input, access failures and throttling produce no claim. HTTP 503 `RETRY_LATER` indicates a transient failure. A lost reply or `UNKNOWN_OUTCOME` requires receipt lookup and retry with the original ID. A 404 can occur while a transaction is in flight. Never issue a compensating command based on absence alone.

[Transact](../backend/ledger/transaction.go) runs the whole request including authorization under PostgreSQL READ COMMITTED. It retries SQLSTATE 40001 and 40P01 up to three total attempts within the request deadline. A connection failure while committing returns an unknown outcome. The HTTP layer emits the result only after commit.

[Execute](../backend/ledger/command.go) uses the following lock order. New command implementations must declare all streams before writing.

1. The access layer locks the authenticated key and approved universe, counts quota, applies the scoped database role and resolves the actor from the server session.
2. Claim the economy and operation with a unique insert. A contender waits for the winner. After commit it verifies the actor and digest and reads the stored result. An aborted winner releases the claim. A deferred foreign key prevents an unfinished claim from committing.
3. Sort distinct stream IDs in ascending byte order. For each ID create the head if missing and lock it before proceeding to the next. Lock domain rows only after all heads. The example takes one counter row by economy and actor. Future commands must define a fixed table order and sorted composite keys within each table.
4. Apply domain writes inside a savepoint. A business rejection rolls them back and persists the rejection. Any other error aborts the outer transaction. Keep network calls and external effects outside this code.
5. Append one event and one pending outbox row per stream, advance heads and store the receipt. All legs share one transaction ID. Duplicate requests append nothing. The counter and the receipt are actor-scoped. The private event history is economy-scoped, with no public read route.

## Version 1 encoding

Every SHA-256 input in [encoding.go](../backend/ledger/encoding.go) concatenates framed UTF-8 strings. Frame each field, including the domain, with its 4-byte unsigned big-endian byte length. Digests are lowercase hex. Numbers use canonical decimal notation.

| Domain | Ordered fields following the domain |
|---|---|
| `rochain/intent/v1` | Economy, operation, actor, action, ordered action terms |
| `rochain/payload/v1` | Compact JSON bytes of the Go Body struct with fields action, terms, intentHash and result in that order. The result uses sorted string keys and string values |
| `rochain/event/v1` | Encoding version, economy, stream, sequence, event ID, transaction ID, previous digest, payload digest |

For `counter.increment` the only term is amount and the stream is `counter/{actor}`. Each stream starts at sequence 1 with a previous digest of 64 zeroes. The intent excludes transient credentials, session tokens and correlation IDs. Add a new version before changing the encoding.

## Outbox and replay

The [worker and verifier functions](../backend/ledger/replay.go) take an explicit economy. `Pending` reads bounded pages of immutable events through the outbox. A trusted worker should deliver outside the write transaction and call `Acknowledge` only after processing succeeds. Delivery may repeat. Acknowledging twice is harmless. No external dispatcher runs in this sandbox.

`Load` obtains the head and ordered events in a repeatable-read snapshot. `Verify` accepts identical redeliveries only once, rejects changed duplicates, gaps, wrong scopes, unknown versions, malformed payloads and broken digest links. Supply the complete ordered stream with any repeats. Refresh from authority on a gap. `ReplayCounter` also checks actor, intent, arithmetic, rejections and recorded values. It builds an in-memory result without changing authoritative state.

**Uncheckpointed tail limitation.** A retained head detects a missing last event. If the only copy of the head is shortened to match a truncated history, that prefix still verifies. A privileged writer can also recompute a replacement chain. Independent checkpoints remain optional M22 work. Hashes alone cannot establish legitimate issuance.

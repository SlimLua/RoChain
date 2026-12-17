# Server access contract

## Local example

Run `.\rochain.ps1 dev`. In a second PowerShell window, use the printed path to load the current run's temporary keys. The example prints only the registry result.

```powershell
$keys = Get-Content -LiteralPath (Read-Host 'Path to keys.json') -Raw | ConvertFrom-Json
$headers = @{
    'Authorization' = "Bearer $($keys.eco_01.staff)"
    'X-RoChain-Environment' = 'development'
    'X-RoChain-Universe' = '1001'
    'X-RoChain-Server' = 'sandbox'
}
Invoke-RestMethod -NoProxy -Headers $headers -Uri 'http://127.0.0.1:8080/v1/economies/eco_01/registry'
Remove-Variable keys,headers
```

The dev fixture reuses server, universe and key IDs in both economies. The secret for each binding is independently generated. Only the development environment is accepted by this binary. A header cannot select another environment. A real deployment needs separate databases and credentials for each environment.

## Routes

Every route below starts with `/v1/economies/{economyId}` and requires the four headers above. Choose the credential named in the table. Send JSON with `Content-Type: application/json` on POST and PUT. GET requests have empty bodies.

| Method and path | Dev key | Capability | Payload and result |
|---|---|---|---|
| GET `/registry` | staff | `staff.read` | Economy ID and display name |
| PUT `/registry` | staff | `staff.write` | Send `{"displayName":"New name"}` to rename only this economy |
| GET `/issuer` | issuer | `issuer.inspect` | Bound issuer and economy IDs |
| POST `/sessions` | player, issuer, staff | `session.open` | Trusted server sends `{"userId":"1234"}`. Returns 201 and a server-only `session` token |
| GET `/receipts/{operationId}` | player, issuer, staff | `receipt.read` | Send `X-RoChain-Session` with the session token. Returns only this actor's result |
| POST `/assets/mint/{operationId}` | issuer | `asset.mint` | [Claim a reward](assets.md) with the recipient's server session |
| POST `/assets/burn/{operationId}` | issuer | `asset.burn` | Permanently retire a held item with its holder's server session |
| POST `/assets/quarantine/{operationId}` | staff | `asset.quarantine` | Freeze a held item with a staff session |
| GET `/supply/{definitionId}` | staff | `asset.supply` | Read aggregate counts from verified events |
| GET `/coins` | player or issuer | `coin.read` | Session actor's available and held balances |
| POST `/coins/issue/{operationId}` | issuer | `coin.issue` | Issue an earned amount within the key's allowance |
| POST `/coins/sink/{operationId}` | issuer | `coin.sink` | Spend an available amount into the sink |
| POST `/coins/reserve/{operationId}` | player | `coin.reserve` | Hold the specified amount |
| POST `/coins/release/{operationId}` | player | `coin.release` | Return the full hold to its owner |
| POST `/counter/{operationId}` | player | `counter.increment` | Send `X-RoChain-Session` and `{"amount":"1"}`. Returns the [final command receipt](ledger.md) |

The player key is for a trusted game server. The server must derive the decimal user ID from its authenticated player. Session tokens expire after five minutes by database time. They are bound to the economy, credential and its generation. Commands, receipt reads and [coin balances](currency.md) derive the actor from the session. Dev starts without receipts. Finalized economic commands write a durable result as part of the same transaction.

## Operator controls

[Registry](../backend/access/registry.go) is a trusted Go interface. No public key-management route exists.

1. Use `SetUniverse` to enable a universe for a specific economy. Disabling it blocks existing keys on the next authorization. Re-enabling it allows unrevoked keys again.
2. Use `Issue` with a binding, requests per minute and explicit capabilities. Provisioning returns `keyId.secret` once. The database stores SHA-256 digests of independently random 32-byte secrets and session tokens. The dev launcher saves bearers in its ignored per-run directory until shutdown.
3. Use `Rotate` with the expected generation, starting at 1. The replacement has the original scope and remaining quota. The previous key and its sessions immediately fail subsequent checks. Use `Revoke` to permanently disable a key ID. Provision a fresh ID for replacement.

The authorization transaction holds a key lock and a shared allowlist lock through commit. Revocation waits for any already-authorized transaction to finish. Request code uses the `rochain_request` role with transaction-local settings. Composite foreign keys and row policies constrain scope. The [trust boundary](trust.md) explains remaining bootstrap privileges.

## Limits and errors

- Economy, key, server and operation IDs use 1–64 ASCII letters, digits, underscores or hyphens. Universe and player IDs are positive signed 64-bit decimal strings with no leading zeroes.
- Protected requests allow 1,024 body bytes, 256 request-target bytes, 48 distinct headers and no query string. Provide each required JSON string field exactly once, with no extra fields. The HTTP server sets an 8 KiB header budget, four-second read timeout and five-second write timeout. Database work has a two-second deadline.
- At most 32 protected requests run concurrently per process. PostgreSQL counts authenticated requests per key across processes in 60-second windows from first use. Missing permissions and failed session checks consume quota. Dev keys allow 120 requests per window. Malformed requests and invalid credentials do not consume a legitimate key's quota.
- The server generates a fresh `X-Correlation-Id`. Structured stderr events include time, level, event name, correlation ID, capability, HTTP status and a pseudonymous scope for verified bindings. Logs omit bodies, URLs, user IDs, raw key IDs, tokens and database errors. This local stream has no durable audit retention.
- HTTP 400 and 413 reject invalid input. HTTP 403 covers missing or mismatched credentials, disabled scopes, permissions and invalid sessions. HTTP 404 covers unknown routes and absent or other-player receipts. HTTP 429 requests backoff. HTTP 503 indicates an unavailable dependency. A missing receipt cannot establish that an operation failed.

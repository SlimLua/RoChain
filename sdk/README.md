# Server SDK

Start with the [versioned installer and upgrade guide](../docs/developers.md). See [market examples](../docs/market-api.md) and the [OpenAPI contract](../docs/openapi.json).

Map the [RoChain folder](RoChain) into [ServerScriptService](https://create.roblox.com/docs/reference/engine/classes/ServerScriptService) as shown in [the Rojo project](rochain.project.json). The module checks its location and server context on load. The package creates no remotes. Keep the client object, session tokens and issuer logic on the server.

## Try the mock

The [server example](examples/Example.server.luau) offers one fake hold for 800 COIN. It uses `RoChain.mock(send)` and needs no HTTP access or keys.

## Use the development transport

The following configuration illustrates a trusted server with HTTP enabled, a matching development universe, a nonempty job ID and a separately hosted HTTPS endpoint. The local launcher only listens on loopback HTTP. The placeholder hostname cannot connect to it.

```luau
local RoChain = require(game:GetService("ServerScriptService").RoChain)
local client = RoChain.new({
    origin = "https://example.invalid",
    economy = "eco_01",
    role = "player",
    secretName = "ROCHAIN_PLAYER",
})
local buttons = RoChain.Boundary.new(client, os.clock)

local function offer(player, ticket, operationId)
    local actor = tostring(player.UserId)
    if client.open(actor):await().status ~= "ok" then return false end
    return buttons.offer(actor, ticket, operationId, "800")
end
```

Create one shared client per role per server. Supply a hostname without a path or port. Restrict the [Roblox secret](https://create.roblox.com/docs/cloud-services/secrets) to that host. The [HTTP adapter](RoChain/Http.luau) adds the Bearer prefix to the secret and binds requests to the current universe and job. Use a separate scoped secret for issuer work. Never accept configuration, actors, prices, operation IDs or issuer commands from players.

Generate a fresh ticket on the server. Bind it to a durable operation ID before offering the button. The client may only echo `{action = "Confirm", ticket = ticket}` to the example remote. Call `buttons.confirm(tostring(player.UserId), payload)` using the invoking player. A valid first confirmation returns a handle. Invalid input, repeats and tickets aged 30 seconds or more return nil. Send only the intended status to the client. Call `buttons.forget(actor)` when the player leaves.

See [sessions and fast inventory](../docs/inventory.md) for join recovery, local use, renewal scheduling and safe release.

## Operations and recovery

Use decimal strings for player IDs, amounts, versions and reward slots. Operation IDs use 1–64 ASCII letters, digits, underscores or hyphens. The [typed API](RoChain/Core.luau) allows player commands Reserve, Release and Increment, and issuer commands Issue, Sink, Mint and Burn.

- `client.open(actor)` starts a session. `client.balance(actor)` reads available and held funds.
- `client.submit(actor, operationId, "Reserve", {amount = "800"})` submits the same hold used by the example. Choose one submission path for each intent.
- Read `handle.operationId`. Call `handle:poll()` for a result or nil, or yield with `handle:await()`. Results contain a status and optional code and data. Reads and session opens return `ok`. Writes require a matching `committed` receipt before applying effects. Handle `rejected` and `error` without granting value.
- For `pending`, keep the original ID and terms. After reconnecting, open a fresh session and use `client.recover(actor, operationId)`. A missing receipt leaves the outcome pending. Any retry must reuse the original ID and terms. The mock example keeps tickets in memory only.

## Request limits

Default options are `concurrency = 4`, `capacity = 64`, `timeout = 6` seconds including queue time, `attempts = 3`, `backoff = 0.2` seconds and `callsPerMinute = 100`. Supply overrides as the second argument to either constructor. Each client has its own budget. Allow for other clients and HTTP users on the same server.

Receipt lookups run first, then sessions and writes, then balances. Identical in-flight reads share work. Retries use exponential jitter and respect numeric Retry-After delays within the deadline. A timed-out physical request occupies its slot until it returns. `client.metrics()` reports attempts, retries, coalesced reads, duplicates, throttling, timeouts, malformed replies, drops and queue activity.

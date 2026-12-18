# RoChain

**Trace a rare Roblox item from its first drop to its last trade.**

[Run a trade](#run-a-trade) · [Developer guide](docs/developers.md) · [Luau SDK](sdk/README.md) · [API](docs/openapi.json) · [Contribute](CONTRIBUTING.md)

A player lists a rare sword and logs off. Someone buys it overnight. When the seller returns, the proceeds are waiting. A week later, someone reports the sword stolen. Can your team tell which sword changed hands, who held it and what the buyer paid?

RoChain is an open-source inventory ledger and exchange for Roblox games. Keep everyday stacks in your existing inventory. Give each rare drop a unique serial and a history that follows it across owners.

- **Trade while players are offline.** The service holds listed items in escrow. A seller can leave before the sale settles. A running [market worker](docs/exchange.md) can also match standing bids and asks.
- **Investigate suspected black-market trades.** Follow a serial through recorded transfers, compare sales with [price history](docs/market-api.md) and [quarantine an eligible item](docs/owner-dashboard.md) during review. An unusual price is a lead. RoChain cannot see off-platform payments or prove a rules violation on its own.
- **Recover a lost grant receipt.** If the server loses the reply after awarding a sword, retry the same request to recover the original receipt. A second operation claiming that reward slot is rejected.
- **Give collectibles a story.** Trace a crafted item's [ingredients](docs/crafting.md), inspect its ownership history and count how many copies still exist, even without a supply cap.

![RoChain Explorer showing a local sandbox economy, transaction history and ledger integrity](docs/Explorer.png)

## Run a trade

On Windows x64, open PowerShell 7.2+ with Git, curl.exe and tar.exe installed. No Roblox account or cloud setup needed.

```powershell
git clone https://github.com/SlimLua/RoChain.git
cd RoChain
.\rochain.ps1 demo
```

The seller lists Sky Shard #1 for 90 COIN. A buyer with 200 bids 110. The trade settles at 90. The script checks ownership, releases the unused funds and verifies the ledger.

```text
integrity=ok
PASS sky_shard #1 sold at 90. Buyer 110 available, 0 held. Seller 90.
```

First run downloads pinned Go and PostgreSQL archives, verifies their hashes and resolves Go dependencies. Every launcher run uses a fresh local database and discards it on exit.

## Watch live trades

Run **Live RoChain.cmd** or `.\rochain.ps1 live` with the sandbox stopped. Enter **91000** in Explorer to open a simulated player’s wallet. Select any serial to follow its ownership history. The [live guide](docs/owner-dashboard.md) explains the 30-minute simulation and its limits.

## Explore a rare drop

Double-click **Open RoChain.cmd** on Windows. It starts the local sandbox or reopens the running one in your default browser. Keep the terminal open. Issue two Sky Shards to account 91001. Look up the account, inspect each serial and reverse one eligible grant. Compare **In existence** with **Total minted** in Catalog. [Explorer walkthrough](docs/owner-dashboard.md)

## What happens when things go wrong?

| Scenario | How to investigate |
| --- | --- |
| A reward request times out | [Replay the same command](docs/ledger.md). |
| Two servers claim the last serial | Review the [supply rules](docs/assets.md). |
| A player disputes a sale | [Trace custody](docs/inventory.md) and [reconcile COIN postings](docs/currency.md). |
| A rare item goes into a recipe | [Follow the ingredients to the crafted item](docs/crafting.md). |
| A restored database looks wrong | [Review the ledger](docs/ledger.md) and [check signed batches offline](docs/checkpoints.md). |

## Architecture and limits

A server-only Luau SDK calls a Go service backed by PostgreSQL. The service owns writes and records hash-linked events. A single operator controls the database. Local checkpoints share that database. Independent verification requires retaining trusted evidence elsewhere.

**Local developer preview.** COIN is fictional in-game currency. No cryptocurrency, wallet or blockchain fees. Live Roblox deployment and hosted owner authentication remain unverified. Keep the service and owner console on a trusted machine. Never expose them to the internet.

- [Build a game integration](docs/developers.md) or [try the standalone Studio exchange](ui/README.md).
- Run `.\rochain.ps1 dev` for the HTTP sandbox and check [readiness](http://127.0.0.1:8080/readyz).
- [Contribute](CONTRIBUTING.md) or review [scaling guidance](docs/scaling.md).
- Read the [security policy](SECURITY.md) and [MIT license](LICENSE).

## Configuration

[.env.example](.env.example) lists process variables. The launcher generates a new random password and uses SCRAM for each cluster. Dev defaults to HTTP port 8080 and PostgreSQL port 55432 on IPv4 loopback. Change ports in the shell before starting dev if needed. The demo chooses temporary ports.

```powershell
$env:ROCHAIN_HTTP_PORT = '8181'
$env:ROCHAIN_DB_PORT = '55433'
.\rochain.ps1 dev
```

## Layout

- [Backend](backend) contains the Go CLI, database pool and HTTP handlers. `serve` starts without a database connection. `GET /livez` reports process health. `GET /readyz` returns 503 until the schema is available and its migration history matches the binary.
- [Migrations](migrations) are embedded at build time. `migrate` takes a transaction-scoped lock, checks the recorded sequence and checksums, then commits pending files and history together. Append numbered SQL files in lexical order. Keep existing files unchanged and use LF line endings. Use transactional SQL only.
- `seed` creates Sandbox A (`eco_01`) and Sandbox B (`eco_02`) once. Dev mode also runs `sandbox-keys` to provision separate player, issuer and staff credentials for each economy. It prints the temporary file path. Keep that file private.
- [SDK](sdk/README.md) includes the server modules and a separate mock example. The [exchange UI](ui/README.md) includes an isolated preview and an API gateway.

Review the [trust boundary](docs/trust.md) and [pilot limits](docs/pilot.md) before integrating.

## Rollback

Stop dev with Ctrl+C and return to the previous source revision. Restarting creates an empty cluster. There is no external rollout or persistent schema to undo. If a hard termination interrupts cleanup, identify the matching `.local/run-<id>/data` first. Use the pinned `pg_ctl.exe` with `-D` pointing to that exact directory and `-m fast stop` before discarding that run, including its temporary credentials. Never stop an unrelated PostgreSQL instance.

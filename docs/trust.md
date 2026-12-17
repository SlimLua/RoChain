# RoChain trust boundary

## What exists through M05

The sandbox listens on IPv4 loopback. Liveness and readiness are public and return fixed status strings. The [access API](access.md) requires a server credential bound to a development economy, approved universe and server ID.

The launcher creates a disposable cluster for each run. The Go service checks credentials and quotas as the cluster bootstrap user, then assumes a restricted transaction-local role for protected data. Scoped SQL and row policies guard ordinary requests. The bootstrap user can still read both economies. The policy settings are supplied by trusted service code. This sandbox does not protect against compromise of that process or local administrator access. Use separate storage, least-privilege database logins and protected transport before any deployment.

The server opening a session asserts the user ID. A stolen server secret can impersonate a server within its scope. The service cannot independently attest Roblox identity. Later player operations derive the actor from the session. Never give bearer or session tokens to a client. Session generation here tracks key rotation only. Player handoff, renewal and leases belong to M07.

The [command engine](ledger.md) records a disposable counter and [serialized asset lifecycle](assets.md) in PostgreSQL. Finalized changes and rejections have scoped receipts and chained events. Only trusted provisioning code can authorize a source reward. A compromised issuer can still misuse the sessions and approved rewards within its scope. The verifier trusts a supplied head. A database administrator could rewrite both the chain and its local head. There are no independent checkpoints or financial assets.

The [earned currency journal](currency.md) accepts issuance and sink requests from separately scoped server capabilities. The issuer's allowance limits lifetime issuance. A trusted server must derive one stable issuance operation ID per durable reward. Inventing multiple IDs for one reward can spend the remaining allowance. Only internal Go code can consume a hold and choose a recipient. The sandbox exposes no public payout, trading or currency purchase route.

## Rules for subsequent modules

1. Treat the Roblox client as untrusted. It can submit an intent and display pending state. It cannot choose an actor, assert ownership, specify a payout or approve settlement.
2. The Roblox server derives the player from the authenticated session and validates gameplay. Keep service credentials in server-only storage. A compromised issuer can still fabricate plausible rewards. Scope its capabilities, budget grants, record issuance and support revocation.
3. The service binds a credential to an environment, universe and economy. Deny unspecified access. Derive the actor from the trusted session and check authorization on reads, writes and receipt lookups. Keep environments on separate credentials and storage.
4. PostgreSQL is the sole economic writer. Include the economy ID on each economic key, lookup and constraint. Schema migration history is database metadata. Never move value between economies. Commit custody, balanced postings, ledger events, outbox and receipt atomically under one stable operation ID.
5. An HTTP timeout leaves the outcome unknown. Retry the same intent with its original operation ID. Only a committed receipt releases new value. Cached inventories and restored saves cannot recreate ownership.
6. Keep all settlement inside the approved Roblox economy. No external checkout, cash-out or Robux conversion. No paid, mixed-origin, bound or unclassified assets in the pilot.

Only the first section describes implemented behavior. See [pilot limits](pilot.md) for release gates.


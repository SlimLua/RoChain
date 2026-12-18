# RoChain Explorer

[Open the local dashboard](http://127.0.0.1:18742/rochain/admin) · [Preview with disposable data](Explorer.png)

## Open Explorer

1. Double-click **Open RoChain.cmd** on Windows with PowerShell 7.2+ installed. You can also run `.\rochain.ps1 explorer`.
2. Explorer opens in your default browser. Keep the terminal open. Use the same shortcut after sign-out or session timeout.
3. Select Issue item and grant one Sky Shard to a synthetic account such as 91001. Each serialized unit has its own row.
4. The overview requests the latest transactions every 250 ms and totals every five seconds while visible. Hover over the table or press Pause to read a row. Use Transactions for the complete paginated history. The **Refresh** control requests current data. The browser labels stale data when the service fails to respond.
5. Sign out, then press Ctrl+C in the launcher. Stopping the launcher discards this sandbox, including owner edits and audit records.

The economy selector lists development tenants on the connected database. This console does not connect to a live public Roblox experience.

## Live terminal

Run **Live RoChain.cmd** or `.\rochain.ps1 live` with the previous launcher stopped. This starts a new disposable database, opens Explorer and prints committed simulated item grants in the terminal. The simulator targets 60 unique drops and up to ten item-for-item swaps per second for 30 minutes. Six drops commit per batch. Each swap moves two items together or rolls both transfers back. A swap produces two ledger events and does not involve COIN. The terminal prints cumulative throughput. The animated overview samples the latest five events. It uses synthetic accounts and never connects to Roblox. The database remains available until you stop the launcher. Stopping it discards this run.

## Explore your chains

The selector switches among all development economies on this server. Enter a numeric user ID such as **91000** to see the selected economy’s wallet. Each item has a serial and an instance ID. Quarantined items remain visible with their status. Filter the wallet or select an item to inspect custody history. Wallets refresh every 2.5 seconds. Other searches show top matches across connected economies. Press / to focus, then enter a transaction UUID, hash, stream, item ID, #serial, definition, source or user ID. Results include the economy. Selecting a hit switches to that economy before any change. Each stream numbers events independently. Open a tile to follow its previous and next hashes. A local checkpoint count shows how far the mock publisher has progressed.

**New definition** creates a non-tradable item with an ID, name and an existing issuer. Leave the optional lifetime cap blank for unlimited supply and no initial issuer quota. Enter a positive number only for a limited edition. Existing caps stay unchanged. Catalog shows **In existence** for all unburned instances including quarantined items, and **Total minted** for lifetime issuance across all issuers and versions. These counts repeat per issuer, so do not add them together. This makes it available for issuance in the explorer. Map the ID in your game's adapter before using it in Studio. **Add custom data** on a held item saves a nonempty JSON object up to 500 UTF-8 bytes in the private audit and commits its SHA-256 digest and item ID to the owner/records stream. These records are permanent within the database lifetime. They do not change gameplay stats. Avoid secrets and personal data.

**Reverse issuance** is available on the original mint transaction for a dashboard grant still held by its original account at version 1 outside escrow and active leases. Type REVERSE, enter a reason, review and confirm. RoChain burns the serial in a new transaction linked to the original. Neither the serial nor allowance is recycled. Repeat requests are idempotent. Trades, ordinary game grants, crafting, quarantines and currency entries cannot be reversed here.

## What you can change

| Task | Where | Result |
|---|---|---|
| Find an individual unit | Item registry | Search by instance ID, user ID, definition, note or #serial. The drawer lists custody, source event, issuer, version, prior transfers and crafting relationships. |
| View an account | Holders | Select a Roblox user ID to see its held items. |
| Grant one rare item | Issue item | Verify the account ID and definition. Confirming consumes issuer allowance and creates one independently serialized mint. A wrong account ID can receive a real sandbox grant. |
| Edit item data | Item record → Edit note | The note is owner-only and versioned independently. Previous values remain in the audit. No gameplay stats change. |
| Pause or adjust minting | Catalog → Edit limit | Set allowance equal to used count to pause that issuer for that definition. Raise the limit to resume. For uncapped definitions you can also clear the issuer limit. Applies to Studio grants using the same issuer. |
| Restrict an item | Item record → Quarantine | Type the full instance ID. This is permanent in the current lifecycle. Escrowed or actively leased units are refused. |
| Review and reconcile | Ledger activity, Owner audit, Verify ledger | Inspect the events and changes in this sandbox. Verification checks current supply, lineage and accounting against the journal. |

Each write needs a reason, review and explicit confirmation. Matching retries reuse the request ID. If a response is lost, retry in the same form. If the form is gone, inspect the owner audit and current holder before issuing anything again. Do not put personal details in notes. Previous receipts, hashes, ownership events and serials cannot be overwritten here. Balance corrections remain subject to [the existing approvals](operations.md).

## Access boundary

The owner listener binds only to IPv4 loopback port 18742. The API defaults to port 8080. The launcher creates a new signing key for each run. Windows protects the local key file under your user account. The launcher opens a signed link valid for 60 seconds. Explorer removes the fragment and redeems it once. A successful sign-in invalidates earlier links and the previous session. The session token lives in sessionStorage for this tab. Refresh restores the selected economy and view without extending the 30-minute deadline. Sign out before leaving the machine.

Use a trusted PC. Never expose either local port over a tunnel or port forward. Any process running as your Windows user can request access. An unused link can grant access during its short lifetime. Never share it or run this on a shared account. Stop the launcher if you suspect exposure. Hosted deployments require separate identity and persistence controls.

# Operator console and review

For the private local web interface, use the [owner dashboard](owner-dashboard.md). Financial corrections retain the separate approval flow below.

Launch the local CLI with the same database environment as the sandbox. Pass the operator secret through ROCHAIN_OPERATOR_KEY. Pipe one JSON object into `rochain ops`. Keep the database credentials and CLI on a trusted host. The CLI uses the sandbox bootstrap role. Never distribute that account to staff or game servers. Provision a separate random key of at least 32 bytes per operator. Store only its SHA-256 digest in operators, keyed by economy and staff. Delete access by rotating the digest to an inaccessible random value. The operator log retains the staff alias.

```json
{"Economy":"eco_01","Staff":"reviewer","Action":"dashboard","Definition":"sky","Trait":"v1"}
```

All roles may inspect the dashboard. It includes supply, 24-hour mint and burn counts, cumulative source, sink and fee accounts, market health, a reconciliation alert and the latest 40 review entries. Read has no mutations. Every mutation requires a Ticket and a short Reason code. Use opaque aliases throughout.

| Role | Actions | Required fields |
|---|---|---|
| moderate | hold, release, appeal, confirm, dismiss | Actor. A hold requires Seconds from 1 to 86,400. A terminal decision is unique per ticket. |
| correct | stop, resume | Definition. Stop disables trading for that rule while cancellation and receipt lookup remain available. |
| correct | propose | Actor, Item, Version, Amount and Issuer. This creates a request for a bounded compensating credit. |
| correct | approve | The original ticket. A different operator must approve. Changes to ownership, version, escrow or active use block payment. |

Use a dedicated budgeted adjustment issuer. Review downstream history and the original receipt before proposing. A correction can add 1–1,000 COIN through the journal. It cannot seize an item, debit a player or alter history. Settle only documented discrepancies. Release a moderation hold explicitly after a successful appeal or let its database deadline expire.

## Sentinel

The report samples up to 500 completed sales over 30 days per definition and trait. Candles use trusted trades. A reference requires eight clean trades, four different buyers and sellers each, and no participant above 40% of all endpoints. The spread uses live pooled quotes. No automatic bans, custody changes or corrections occur.

- LINKED and REVIEW mark a shared non-null link group, self-trade or flagged participant.
- ONE_WAY marks a third or later transfer in one direction without a reverse flow.
- CYCLE marks a closing two- or three-party loop. Earlier legs can escape detection.
- CONCENTRATED marks participation above the 40% threshold with at least eight sales.
- EXTREME marks a price outside one third to three times the prior clean median after eight observations. Legitimate demand spikes can trigger it.

Track confirmed and dismissed tickets, duplicate flags, unresolved age, successful appeals, missed seeded cases and false positives. Review the raw sequence and account linkage before acting. A flag is never proof of abuse.

## Data handling

Only the authorized review team sees the private queue. Keep raw links and temporary exports for at most 30 days in a pilot. Clear link groups, flags and expired holds after review. Remove searches and notices on erasure. Revoke credentials, remove external identity mappings and verify restoration procedures reapply erasures. The local sandbox discards the database on exit. Economic journals use numeric IDs and are append-only. Before persistent rollout establish a reviewed retention schedule, identity mapping and erasure process covering backups. Do not promise irreversible anonymity or delete balancing entries.

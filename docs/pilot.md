# Deployment checklist

RoChain currently runs as a local preview. These are proposed conditions for a hosted pilot.

## Proposed monitoring and response

Before enabling a pilot, configure alerts and measure the following targets. The local suite does not install monitoring.

1. Page immediately for any reconciliation mismatch, unauthorized tenant access, ambiguous commit or competing writer. Stop affected markets via [operator controls](operations.md). On isolation failure deny affected access and rotate credentials. Preserve receipts, logs and WAL. Keep receipt lookup and cancellation open where safe.
2. Alert on readiness failure, stalled worker heartbeat, oldest queue age above two seconds, lock p95 above 100 ms or unexpected errors above 1%. Investigate service p95 above 500 ms or p99 above 1,500 ms over five minutes. Reduce incoming orders, inspect blocking transactions and restart only the failed worker. Check outstanding reservations and recover original receipts.
3. On writer loss stop writes and fence the former primary. Verify the recovery position against acknowledged receipts before promoting a healthy replica. For corruption restore backup and WAL into an isolated cluster to the last trusted point. Compare missing commits with retained receipts. Never silently discard acknowledged operations. Escalate at 15 minutes or immediately if the safe position is uncertain.
4. Run integrity checks for every economy. Reconcile supply, ownership, holds, balances and pending settlements. Record recovery time and any missing operations. Require an independent review before reopening. Use only approved compensating entries.

## Conditions for expansion

Require sustained 1× and 3× trials with actual queue age, locks, priced costs, HTTPS, secret rotation and end-to-end game latency. Repeat failover on separate hosts with independent backups and verify zero lost acknowledged writes. Require stable access isolation, no unexplained drift, recovery within 15 minutes and on-call approval. Enable each higher-risk feature separately after a fresh review. Keep Sentinel observational.

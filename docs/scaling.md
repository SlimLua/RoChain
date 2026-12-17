# Scaling guidance

Keep authoritative writes on one primary. Measure actual load before changing storage or routing.

## Cost and routing

Use wall time and database work as local cost indicators. Standby reads require another database instance and replicated storage. Partitions require maintenance and isolated slots can sit idle. Hosted cost per 1,000 trades requires measured CPU, storage, replication, network and recovery charges over a sustained trial. There is no provider quote.

- Route each economy to one home region and one fenced primary. Keep all legs of each settlement together. Reject writes if that authority is uncertain. Never promote a replica until the former primary is fenced and acknowledged positions agree.
- Proposed display limit is two seconds from the source snapshot. Bypass stale or unmeasurable projections. Include economy, viewer scope, filter, order and revision in cache keys. Use the writer for confirmations, receipts, holdings, balances, eligibility, policy and settlement.
- If contention recurs, test a three-of-four hot-tenant limit with one reserved slot. Page on a missing quiet completion, queue age above two seconds, lock p95 above 100 ms or an integrity difference. Budget p95 below 500 ms and p99 below 1,500 ms over five minutes. Short local bursts cannot certify those windows.

## Change and rollback

Capture a sustained baseline and prices first. If display queries dominate, shadow a bounded cache before adding a replica. If one tenant monopolizes workers, trial reserved slots. Backfill any partitioned projection from a consistent snapshot, replay subsequent events, compare counts and digests and switch reads for one tenant at a time. Keep the original writer and projection available. On drift, lag, starvation or worse tail latency, route reads back to the primary, flush the cache, restore shared slots and reconcile receipts and pending outbox entries. Do not replay settled purchases as new commands.

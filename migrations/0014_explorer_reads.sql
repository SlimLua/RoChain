-- Recent activity, receipt tracing and inventory pages for Explorer.
CREATE INDEX explorer_recent ON ledger_outbox(economy_id,created_at DESC,event_id DESC);
CREATE INDEX explorer_items ON asset_instances(economy_id,minted_at DESC,instance_id);
CREATE INDEX explorer_trace ON operation_receipts(economy_id,(result->>'instanceId'));
CREATE INDEX explorer_hash ON ledger_events(economy_id,event_hash);

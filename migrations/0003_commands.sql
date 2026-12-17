ALTER TABLE access_keys DROP CONSTRAINT access_keys_capabilities_check;
ALTER TABLE access_keys ADD CONSTRAINT access_keys_capabilities_check CHECK (
    cardinality(capabilities) BETWEEN 1 AND 6 AND
    capabilities <@ ARRAY['session.open','receipt.read','issuer.inspect','staff.read','staff.write','counter.increment']::text[]
);

-- Existing M02 fixtures have no command. Every new claim must have a final
-- receipt by commit, including a persisted business rejection.
ALTER TABLE operation_receipts ADD UNIQUE (economy_id, operation_id, actor_id);
CREATE TABLE command_claims (
    economy_id text NOT NULL REFERENCES economies(economy_id),
    operation_id text NOT NULL CHECK (operation_id ~ '^[A-Za-z0-9_-]{1,64}$'),
    actor_id bigint NOT NULL CHECK (actor_id > 0),
    encoding_version smallint NOT NULL CHECK (encoding_version = 1),
    intent_hash text NOT NULL CHECK (intent_hash ~ '^[0-9a-f]{64}$'),
    transaction_id uuid NOT NULL DEFAULT gen_random_uuid(),
    PRIMARY KEY (economy_id, operation_id),
    UNIQUE (economy_id, transaction_id),
    UNIQUE (economy_id, operation_id, actor_id, transaction_id),
    FOREIGN KEY (economy_id, operation_id, actor_id)
        REFERENCES operation_receipts(economy_id, operation_id, actor_id) DEFERRABLE INITIALLY DEFERRED
);
ALTER TABLE operation_receipts ADD COLUMN transaction_id uuid,
    ADD FOREIGN KEY (economy_id,operation_id,actor_id,transaction_id)
        REFERENCES command_claims(economy_id,operation_id,actor_id,transaction_id),
    ADD CHECK (transaction_id IS NULL OR (
        result ?& ARRAY['transactionId','operationId','status']
        AND result->>'transactionId' = transaction_id::text
        AND result->>'operationId' = operation_id
        AND result->>'status' IN ('committed','rejected')
    ));

CREATE TABLE test_counters (
    economy_id text NOT NULL REFERENCES economies(economy_id),
    actor_id bigint NOT NULL CHECK (actor_id > 0),
    value bigint NOT NULL CHECK (value BETWEEN 0 AND 1000000),
    PRIMARY KEY (economy_id, actor_id)
);
CREATE TABLE ledger_streams (
    economy_id text NOT NULL REFERENCES economies(economy_id),
    stream_id text NOT NULL CHECK (length(stream_id) BETWEEN 1 AND 128),
    sequence bigint NOT NULL DEFAULT 0 CHECK (sequence >= 0),
    head_hash text NOT NULL DEFAULT repeat('0',64) CHECK (head_hash ~ '^[0-9a-f]{64}$'),
    PRIMARY KEY (economy_id,stream_id)
);
CREATE TABLE ledger_events (
    economy_id text NOT NULL,
    stream_id text NOT NULL,
    sequence bigint NOT NULL CHECK (sequence > 0),
    event_id text NOT NULL,
    transaction_id uuid NOT NULL,
    encoding_version smallint NOT NULL CHECK (encoding_version = 1),
    previous_hash text NOT NULL CHECK (previous_hash ~ '^[0-9a-f]{64}$'),
    payload bytea NOT NULL,
    payload_hash text NOT NULL CHECK (payload_hash ~ '^[0-9a-f]{64}$'),
    event_hash text NOT NULL CHECK (event_hash ~ '^[0-9a-f]{64}$'),
    PRIMARY KEY (economy_id,stream_id,sequence),
    UNIQUE (economy_id,event_id),
    UNIQUE (economy_id,transaction_id,stream_id),
    FOREIGN KEY (economy_id,stream_id) REFERENCES ledger_streams(economy_id,stream_id),
    FOREIGN KEY (economy_id,transaction_id) REFERENCES command_claims(economy_id,transaction_id)
);
CREATE TABLE ledger_outbox (
    economy_id text NOT NULL,
    event_id text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    delivered_at timestamptz,
    PRIMARY KEY (economy_id,event_id),
    FOREIGN KEY (economy_id,event_id) REFERENCES ledger_events(economy_id,event_id)
);
CREATE INDEX ledger_pending ON ledger_outbox(economy_id,created_at,event_id) WHERE delivered_at IS NULL;

GRANT SELECT,INSERT ON command_claims TO rochain_request;
GRANT INSERT ON operation_receipts TO rochain_request;
GRANT SELECT,INSERT,UPDATE(value) ON test_counters TO rochain_request;
GRANT SELECT,INSERT,UPDATE(sequence,head_hash) ON ledger_streams TO rochain_request;
GRANT INSERT ON ledger_events,ledger_outbox TO rochain_request;

ALTER TABLE command_claims ENABLE ROW LEVEL SECURITY;
ALTER TABLE test_counters ENABLE ROW LEVEL SECURITY;
ALTER TABLE ledger_streams ENABLE ROW LEVEL SECURITY;
ALTER TABLE ledger_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE ledger_outbox ENABLE ROW LEVEL SECURITY;

CREATE POLICY own_claim ON command_claims TO rochain_request USING (
    economy_id=current_setting('rochain.economy',true)
    AND actor_id=NULLIF(current_setting('rochain.actor',true),'')::bigint
);
CREATE POLICY write_receipt ON operation_receipts FOR INSERT TO rochain_request WITH CHECK (
    economy_id=current_setting('rochain.economy',true)
    AND actor_id=NULLIF(current_setting('rochain.actor',true),'')::bigint
    AND transaction_id IS NOT NULL
);
CREATE POLICY own_counter ON test_counters TO rochain_request USING (
    economy_id=current_setting('rochain.economy',true)
    AND actor_id=NULLIF(current_setting('rochain.actor',true),'')::bigint
);
CREATE POLICY scoped_stream ON ledger_streams TO rochain_request USING (
    economy_id=current_setting('rochain.economy',true)
);
CREATE POLICY append_event ON ledger_events FOR INSERT TO rochain_request WITH CHECK (
    economy_id=current_setting('rochain.economy',true)
);
CREATE POLICY enqueue_event ON ledger_outbox FOR INSERT TO rochain_request WITH CHECK (
    economy_id=current_setting('rochain.economy',true)
);

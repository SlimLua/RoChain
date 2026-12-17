-- An existing M01 database belongs to the local development sandbox.
ALTER TABLE economies
    ADD COLUMN environment text NOT NULL DEFAULT 'development'
        CHECK (environment IN ('development', 'staging', 'production')),
    ADD UNIQUE (economy_id, environment);

CREATE TABLE approved_universes (
    economy_id text NOT NULL,
    environment text NOT NULL,
    universe_id bigint NOT NULL CHECK (universe_id > 0),
    enabled boolean NOT NULL DEFAULT false,
    PRIMARY KEY (economy_id, environment, universe_id),
    FOREIGN KEY (economy_id, environment) REFERENCES economies (economy_id, environment)
);

CREATE TABLE access_keys (
    economy_id text NOT NULL,
    key_id text NOT NULL CHECK (key_id ~ '^[A-Za-z0-9_-]{1,64}$'),
    environment text NOT NULL,
    universe_id bigint NOT NULL,
    server_id text NOT NULL CHECK (server_id ~ '^[A-Za-z0-9_-]{1,64}$'),
    secret_hash bytea NOT NULL CHECK (octet_length(secret_hash) = 32),
    generation bigint NOT NULL DEFAULT 1 CHECK (generation > 0),
    revoked_at timestamptz,
    capabilities text[] NOT NULL CHECK (
        cardinality(capabilities) BETWEEN 1 AND 5 AND
        capabilities <@ ARRAY['session.open','receipt.read','issuer.inspect','staff.read','staff.write']::text[]
    ),
    requests_per_minute integer NOT NULL CHECK (requests_per_minute BETWEEN 1 AND 10000),
    window_start timestamptz,
    requests integer NOT NULL DEFAULT 0 CHECK (requests >= 0),
    PRIMARY KEY (economy_id, key_id),
    UNIQUE (economy_id, secret_hash),
    FOREIGN KEY (economy_id, environment, universe_id)
        REFERENCES approved_universes (economy_id, environment, universe_id)
);

-- The session is valid only under the current generation of its issuing key.
CREATE TABLE actor_sessions (
    economy_id text NOT NULL,
    key_id text NOT NULL,
    generation bigint NOT NULL CHECK (generation > 0),
    token_hash bytea NOT NULL CHECK (octet_length(token_hash) = 32),
    actor_id bigint NOT NULL CHECK (actor_id > 0),
    expires_at timestamptz NOT NULL,
    PRIMARY KEY (economy_id, token_hash),
    FOREIGN KEY (economy_id, key_id) REFERENCES access_keys (economy_id, key_id)
);

-- M02 only reads this relation. M03 owns transactional receipt creation.
CREATE TABLE operation_receipts (
    economy_id text NOT NULL REFERENCES economies (economy_id),
    operation_id text NOT NULL CHECK (operation_id ~ '^[A-Za-z0-9_-]{1,64}$'),
    actor_id bigint NOT NULL CHECK (actor_id > 0),
    result jsonb NOT NULL CHECK (jsonb_typeof(result) = 'object'),
    PRIMARY KEY (economy_id, operation_id)
);

-- The sandbox owns one cluster. After authentication the transaction drops to
-- this role. Policies protect against an omitted WHERE clause in request code.
CREATE ROLE rochain_request NOLOGIN NOSUPERUSER NOBYPASSRLS;
GRANT USAGE ON SCHEMA public TO rochain_request;
GRANT SELECT, UPDATE (display_name) ON economies TO rochain_request;
GRANT SELECT, INSERT ON actor_sessions TO rochain_request;
GRANT SELECT ON operation_receipts TO rochain_request;

ALTER TABLE economies ENABLE ROW LEVEL SECURITY;
ALTER TABLE actor_sessions ENABLE ROW LEVEL SECURITY;
ALTER TABLE operation_receipts ENABLE ROW LEVEL SECURITY;

CREATE POLICY scoped_economy ON economies TO rochain_request USING (
    economy_id = current_setting('rochain.economy', true)
    AND environment = current_setting('rochain.environment', true)
);
CREATE POLICY scoped_session ON actor_sessions TO rochain_request USING (
    economy_id = current_setting('rochain.economy', true)
    AND key_id = current_setting('rochain.key_id', true)
    AND generation = NULLIF(current_setting('rochain.generation', true),'')::bigint
);
CREATE POLICY scoped_receipt ON operation_receipts FOR SELECT TO rochain_request USING (
    economy_id = current_setting('rochain.economy', true)
    AND actor_id = NULLIF(current_setting('rochain.actor', true),'')::bigint
);

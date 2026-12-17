ALTER TABLE access_keys DROP CONSTRAINT access_keys_capabilities_check;
ALTER TABLE access_keys ADD CONSTRAINT access_keys_capabilities_check CHECK (
    cardinality(capabilities) BETWEEN 1 AND 10 AND
    capabilities <@ ARRAY['session.open','receipt.read','issuer.inspect','staff.read','staff.write',
        'counter.increment','asset.mint','asset.burn','asset.quarantine','asset.supply']::text[]
);

-- The lifetime serial allocator survives every catalog revision and burn.
CREATE TABLE asset_catalog (
    economy_id text NOT NULL REFERENCES economies(economy_id),
    definition_id text NOT NULL CHECK (definition_id ~ '^[A-Za-z0-9_-]{1,64}$'),
    current_version bigint NOT NULL CHECK (current_version > 0),
    lifetime_cap bigint NOT NULL CHECK (lifetime_cap > 0),
    issued bigint NOT NULL DEFAULT 0 CHECK (issued BETWEEN 0 AND lifetime_cap),
    PRIMARY KEY (economy_id,definition_id)
);
CREATE TABLE asset_versions (
    economy_id text NOT NULL,
    definition_id text NOT NULL,
    definition_version bigint NOT NULL CHECK (definition_version > 0),
    display_name text NOT NULL CHECK (length(display_name) BETWEEN 1 AND 100),
    origin text NOT NULL DEFAULT 'earned' CHECK (origin='earned'),
    tradable boolean NOT NULL DEFAULT false,
    PRIMARY KEY (economy_id,definition_id,definition_version),
    FOREIGN KEY (economy_id,definition_id) REFERENCES asset_catalog
);
ALTER TABLE asset_catalog ADD FOREIGN KEY (economy_id,definition_id,current_version)
    REFERENCES asset_versions DEFERRABLE INITIALLY DEFERRED;

CREATE TABLE asset_budgets (
    economy_id text NOT NULL,
    definition_id text NOT NULL,
    issuer_id text NOT NULL,
    allowance bigint NOT NULL CHECK (allowance >= 0),
    used bigint NOT NULL DEFAULT 0 CHECK (used BETWEEN 0 AND allowance),
    PRIMARY KEY (economy_id,definition_id,issuer_id),
    FOREIGN KEY (economy_id,definition_id) REFERENCES asset_catalog,
    FOREIGN KEY (economy_id,issuer_id) REFERENCES access_keys
);
-- Only the trusted source of rewards can insert these authorizations.
CREATE TABLE asset_rewards (
    economy_id text NOT NULL,
    source_event text NOT NULL CHECK (source_event ~ '^[A-Za-z0-9_-]{1,64}$'),
    reward_slot bigint NOT NULL CHECK (reward_slot > 0),
    definition_id text NOT NULL,
    definition_version bigint NOT NULL,
    issuer_id text NOT NULL,
    actor_id bigint NOT NULL CHECK (actor_id > 0),
    PRIMARY KEY (economy_id,source_event,reward_slot),
    UNIQUE (economy_id,source_event,reward_slot,definition_id,definition_version,issuer_id,actor_id),
    FOREIGN KEY (economy_id,definition_id,definition_version) REFERENCES asset_versions,
    FOREIGN KEY (economy_id,definition_id,issuer_id) REFERENCES asset_budgets
);
CREATE TABLE asset_instances (
    economy_id text NOT NULL,
    instance_id text NOT NULL CHECK (instance_id ~ '^[A-Za-z0-9_-]{1,64}$'),
    definition_id text NOT NULL,
    definition_version bigint NOT NULL,
    serial bigint NOT NULL CHECK (serial > 0),
    source_event text NOT NULL,
    reward_slot bigint NOT NULL,
    issuer_id text NOT NULL,
    minted_to bigint NOT NULL,
    mint_operation text NOT NULL,
    minted_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    version bigint NOT NULL DEFAULT 1 CHECK (version > 0),
    holder_id bigint CHECK (holder_id > 0),
    custody text NOT NULL DEFAULT 'held' CHECK (custody IN ('held','quarantined','burned')),
    lease_generation bigint CHECK (lease_generation > 0),
    CHECK ((custody='burned') = (holder_id IS NULL)),
    CHECK (lease_generation IS NULL OR custody='held'),
    PRIMARY KEY (economy_id,instance_id),
    UNIQUE (economy_id,definition_id,serial),
    UNIQUE (economy_id,source_event,reward_slot),
    UNIQUE (economy_id,mint_operation),
    FOREIGN KEY (economy_id,mint_operation) REFERENCES command_claims(economy_id,operation_id),
    FOREIGN KEY (economy_id,source_event,reward_slot,definition_id,definition_version,issuer_id,minted_to)
        REFERENCES asset_rewards(economy_id,source_event,reward_slot,definition_id,definition_version,issuer_id,actor_id)
);
CREATE INDEX asset_holder ON asset_instances(economy_id,holder_id) WHERE holder_id IS NOT NULL;

CREATE FUNCTION immutable_asset_record() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'immutable asset record' USING ERRCODE='23514';
END $$;
CREATE TRIGGER fixed_definition BEFORE UPDATE OR DELETE ON asset_versions
    FOR EACH ROW EXECUTE FUNCTION immutable_asset_record();
CREATE TRIGGER fixed_reward BEFORE UPDATE OR DELETE ON asset_rewards
    FOR EACH ROW EXECUTE FUNCTION immutable_asset_record();
CREATE TRIGGER fixed_provenance BEFORE DELETE OR UPDATE OF economy_id,instance_id,definition_id,
    definition_version,serial,source_event,reward_slot,issuer_id,minted_to,mint_operation,minted_at
    ON asset_instances FOR EACH ROW EXECUTE FUNCTION immutable_asset_record();

CREATE FUNCTION guard_asset_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP='INSERT' THEN
        IF NEW.version<>1 OR NEW.custody<>'held' OR NEW.holder_id IS DISTINCT FROM NEW.minted_to THEN
            RAISE EXCEPTION 'invalid initial custody' USING ERRCODE='23514';
        END IF;
    ELSIF OLD.custody<>'held' OR NEW.version<>OLD.version+1
        OR (NEW.custody='quarantined' AND NEW.holder_id IS DISTINCT FROM OLD.holder_id)
        OR (OLD.lease_generation IS NOT NULL AND
            (NEW.holder_id IS DISTINCT FROM OLD.holder_id OR NEW.custody<>OLD.custody)) THEN
        RAISE EXCEPTION 'invalid custody transition' USING ERRCODE='23514';
    END IF;
    RETURN NEW;
END $$;
CREATE TRIGGER valid_custody BEFORE INSERT OR UPDATE ON asset_instances
    FOR EACH ROW EXECUTE FUNCTION guard_asset_change();

GRANT SELECT,UPDATE(issued) ON asset_catalog TO rochain_request;
GRANT SELECT ON asset_versions,asset_rewards TO rochain_request;
GRANT SELECT,UPDATE(used) ON asset_budgets TO rochain_request;
GRANT SELECT,INSERT,UPDATE(holder_id,version,custody) ON asset_instances TO rochain_request;

ALTER TABLE asset_catalog ENABLE ROW LEVEL SECURITY;
ALTER TABLE asset_versions ENABLE ROW LEVEL SECURITY;
ALTER TABLE asset_budgets ENABLE ROW LEVEL SECURITY;
ALTER TABLE asset_rewards ENABLE ROW LEVEL SECURITY;
ALTER TABLE asset_instances ENABLE ROW LEVEL SECURITY;

CREATE POLICY scoped_catalog ON asset_catalog TO rochain_request
    USING (economy_id=current_setting('rochain.economy',true));
CREATE POLICY scoped_definitions ON asset_versions TO rochain_request
    USING (economy_id=current_setting('rochain.economy',true));
CREATE POLICY scoped_budget ON asset_budgets TO rochain_request USING (
    economy_id=current_setting('rochain.economy',true) AND issuer_id=current_setting('rochain.key_id',true)
);
CREATE POLICY scoped_reward ON asset_rewards TO rochain_request USING (
    economy_id=current_setting('rochain.economy',true) AND issuer_id=current_setting('rochain.key_id',true)
    AND actor_id=NULLIF(current_setting('rochain.actor',true),'')::bigint
);
CREATE POLICY scoped_instances ON asset_instances FOR SELECT TO rochain_request USING (
    economy_id=current_setting('rochain.economy',true) AND (
        holder_id=NULLIF(current_setting('rochain.actor',true),'')::bigint
        OR (custody='burned' AND current_setting('rochain.capability',true)='asset.burn')
        OR current_setting('rochain.capability',true)='asset.quarantine'
        OR (current_setting('rochain.capability',true)='asset.mint'
            AND issuer_id=current_setting('rochain.key_id',true)
            AND minted_to=NULLIF(current_setting('rochain.actor',true),'')::bigint))
);
CREATE POLICY issue_instance ON asset_instances FOR INSERT TO rochain_request WITH CHECK (
    economy_id=current_setting('rochain.economy',true) AND current_setting('rochain.capability',true)='asset.mint'
    AND issuer_id=current_setting('rochain.key_id',true)
    AND minted_to=NULLIF(current_setting('rochain.actor',true),'')::bigint
);
CREATE POLICY update_instance ON asset_instances FOR UPDATE TO rochain_request USING (
    economy_id=current_setting('rochain.economy',true) AND (
        current_setting('rochain.capability',true)='asset.quarantine'
        OR (current_setting('rochain.capability',true)='asset.burn'
            AND holder_id=NULLIF(current_setting('rochain.actor',true),'')::bigint))
) WITH CHECK (
    economy_id=current_setting('rochain.economy',true) AND (
        (current_setting('rochain.capability',true)='asset.quarantine' AND custody='quarantined')
        OR (current_setting('rochain.capability',true)='asset.burn' AND custody='burned'))
);

-- The staff supply projection reads verified events, never mutable instance counts.
GRANT SELECT ON ledger_events TO rochain_request;
CREATE POLICY supply_events ON ledger_events FOR SELECT TO rochain_request USING (
    economy_id=current_setting('rochain.economy',true)
    AND current_setting('rochain.capability',true)='asset.supply' AND stream_id LIKE 'assets/%'
);

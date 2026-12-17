ALTER TABLE access_keys DROP CONSTRAINT access_keys_capabilities_check;
ALTER TABLE access_keys ADD CONSTRAINT access_keys_capabilities_check CHECK (
    cardinality(capabilities) BETWEEN 1 AND 15 AND
    capabilities <@ ARRAY['session.open','receipt.read','issuer.inspect','staff.read','staff.write',
        'counter.increment','asset.mint','asset.burn','asset.quarantine','asset.supply',
        'coin.issue','coin.sink','coin.reserve','coin.release','coin.read']::text[]
);

-- COIN has one minor unit per coin. Bound the source too, so lifetime
-- issuance, every balance and every leg fit an exact Luau integer.
CREATE TABLE coin_budgets (
    economy_id text NOT NULL,
    issuer_id text NOT NULL,
    allowance bigint NOT NULL CHECK (allowance BETWEEN 0 AND 9007199254740991),
    used bigint NOT NULL DEFAULT 0 CHECK (used BETWEEN 0 AND allowance),
    PRIMARY KEY (economy_id,issuer_id),
    FOREIGN KEY (economy_id,issuer_id) REFERENCES access_keys
);

CREATE TABLE coin_accounts (
    economy_id text NOT NULL REFERENCES economies(economy_id),
    currency text NOT NULL DEFAULT 'COIN' CHECK (currency='COIN'),
    owner_id bigint NOT NULL,
    kind text NOT NULL,
    balance bigint NOT NULL DEFAULT 0,
    PRIMARY KEY (economy_id,currency,owner_id,kind),
    CHECK ((owner_id>0 AND kind IN ('available','held')) OR
           (owner_id=0 AND kind IN ('source','sink','fee'))),
    CHECK (CASE WHEN kind='source' THEN balance BETWEEN -9007199254740991 AND 0
                ELSE balance BETWEEN 0 AND 9007199254740991 END)
);

CREATE TABLE coin_postings (
    economy_id text NOT NULL,
    currency text NOT NULL DEFAULT 'COIN',
    transaction_id uuid NOT NULL,
    owner_id bigint NOT NULL,
    kind text NOT NULL,
    amount bigint NOT NULL CHECK (amount<>0 AND amount BETWEEN -9007199254740991 AND 9007199254740991),
    PRIMARY KEY (economy_id,currency,transaction_id,owner_id,kind),
    FOREIGN KEY (economy_id,transaction_id) REFERENCES command_claims(economy_id,transaction_id),
    FOREIGN KEY (economy_id,currency,owner_id,kind) REFERENCES coin_accounts,
    CHECK ((kind<>'source' OR amount<0) AND (kind NOT IN ('fee','sink') OR amount>0))
);

CREATE TABLE coin_holds (
    economy_id text NOT NULL,
    currency text NOT NULL DEFAULT 'COIN' CHECK (currency='COIN'),
    hold_id text NOT NULL,
    actor_id bigint NOT NULL CHECK (actor_id>0),
    amount bigint NOT NULL CHECK (amount BETWEEN 1 AND 9007199254740991),
    state text NOT NULL DEFAULT 'held' CHECK (state IN ('held','released','consumed')),
    opened_by uuid NOT NULL,
    closed_by uuid,
    PRIMARY KEY (economy_id,currency,hold_id),
    UNIQUE (economy_id,currency,closed_by),
    FOREIGN KEY (economy_id,hold_id,actor_id,opened_by)
        REFERENCES command_claims(economy_id,operation_id,actor_id,transaction_id),
    FOREIGN KEY (economy_id,closed_by) REFERENCES command_claims(economy_id,transaction_id),
    CHECK ((state='held')=(closed_by IS NULL))
);
CREATE INDEX open_coin_holds ON coin_holds(economy_id,currency,actor_id) WHERE state='held';

CREATE FUNCTION check_coin_postings() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF (SELECT count(*)<2 OR sum(amount)<>0 FROM coin_postings
        WHERE economy_id=NEW.economy_id AND currency=NEW.currency AND transaction_id=NEW.transaction_id) THEN
        RAISE EXCEPTION 'unbalanced coin transaction' USING ERRCODE='23514';
    END IF;
    RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER balanced_coins AFTER INSERT ON coin_postings
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION check_coin_postings();

CREATE FUNCTION immutable_coin_history() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'immutable coin history' USING ERRCODE='23514';
END $$;
CREATE TRIGGER fixed_postings BEFORE UPDATE OR DELETE ON coin_postings
    FOR EACH ROW EXECUTE FUNCTION immutable_coin_history();
CREATE TRIGGER closed_hold BEFORE UPDATE ON coin_holds FOR EACH ROW
    WHEN (OLD.state<>'held' OR NEW.state='held') EXECUTE FUNCTION immutable_coin_history();

GRANT SELECT,UPDATE(used) ON coin_budgets TO rochain_request;
GRANT SELECT,INSERT,UPDATE(balance) ON coin_accounts TO rochain_request;
GRANT SELECT,INSERT ON coin_postings TO rochain_request;
GRANT SELECT,INSERT,UPDATE(state,closed_by) ON coin_holds TO rochain_request;
ALTER TABLE coin_budgets ENABLE ROW LEVEL SECURITY;
ALTER TABLE coin_accounts ENABLE ROW LEVEL SECURITY;
ALTER TABLE coin_postings ENABLE ROW LEVEL SECURITY;
ALTER TABLE coin_holds ENABLE ROW LEVEL SECURITY;

CREATE POLICY own_budget ON coin_budgets TO rochain_request USING (
    economy_id=current_setting('rochain.economy',true) AND issuer_id=current_setting('rochain.key_id',true)
    AND current_setting('rochain.capability',true)='coin.issue'
);
CREATE POLICY own_hold ON coin_holds TO rochain_request USING (
    economy_id=current_setting('rochain.economy',true)
    AND actor_id=NULLIF(current_setting('rochain.actor',true),'')::bigint
    AND current_setting('rochain.capability',true) IN ('coin.reserve','coin.release')
);

-- Player accounts are actor-scoped. Only the corresponding server capability
-- sees a system leg. Fee and recipient credits require trusted internal code.
CREATE FUNCTION coin_scope(eco text,owner bigint,account text) RETURNS boolean
LANGUAGE sql STABLE AS $$
    SELECT eco=current_setting('rochain.economy',true) AND (
        (owner=NULLIF(current_setting('rochain.actor',true),'')::bigint AND account IN ('available','held')
          AND current_setting('rochain.capability',true) IN ('coin.issue','coin.sink','coin.reserve','coin.release','coin.read'))
        OR (owner=0 AND account='source' AND current_setting('rochain.capability',true)='coin.issue')
        OR (owner=0 AND account='sink' AND current_setting('rochain.capability',true)='coin.sink')
    )
$$;
CREATE POLICY scoped_coins ON coin_accounts TO rochain_request
    USING (coin_scope(economy_id,owner_id,kind))
    WITH CHECK (coin_scope(economy_id,owner_id,kind) AND current_setting('rochain.capability',true)<>'coin.read');
CREATE POLICY scoped_postings ON coin_postings TO rochain_request
    USING (coin_scope(economy_id,owner_id,kind))
    WITH CHECK (coin_scope(economy_id,owner_id,kind) AND current_setting('rochain.capability',true)<>'coin.read');

ALTER TABLE access_keys DROP CONSTRAINT access_keys_capabilities_check;
ALTER TABLE access_keys ADD CONSTRAINT access_keys_capabilities_check CHECK (
    cardinality(capabilities) BETWEEN 1 AND 17 AND
    capabilities <@ ARRAY['session.open','receipt.read','issuer.inspect','staff.read','staff.write',
        'counter.increment','asset.mint','asset.burn','asset.quarantine','asset.supply',
        'coin.issue','coin.sink','coin.reserve','coin.release','coin.read','inventory.use','market.trade']::text[]
);
CREATE TABLE market_rules (
 economy_id text REFERENCES economies, definition_id text, revision bigint NOT NULL CHECK(revision>0),
 mode text NOT NULL CHECK(mode IN ('closed','exchange','protected','monitored','open')),
 pilot boolean NOT NULL DEFAULT false, exact boolean NOT NULL DEFAULT false,
 lo bigint NOT NULL CHECK(lo>=2), hi bigint NOT NULL CHECK(hi BETWEEN lo AND 9999),
 max_units int NOT NULL CHECK(max_units BETWEEN 1 AND 16),
 bps bigint NOT NULL CHECK(bps BETWEEN 0 AND 2500), cooldown int NOT NULL CHECK(cooldown>=0),
 PRIMARY KEY(economy_id,definition_id)
);
-- '*' is the economy gate. Both levels must explicitly enable a route.
CREATE TABLE market_members (
 economy_id text REFERENCES economies, actor_id bigint CHECK(actor_id>0),
 valid_until timestamptz NOT NULL,blocked boolean NOT NULL DEFAULT false,
 capacity int NOT NULL CHECK(capacity>=0),PRIMARY KEY(economy_id,actor_id)
);
CREATE TABLE market_orders (
 economy_id text REFERENCES economies,id text,seq bigint GENERATED ALWAYS AS IDENTITY,
 actor_id bigint NOT NULL,definition_id text NOT NULL,trait text NOT NULL,
 side text NOT NULL CHECK(side IN ('exact','ask','bid')),price bigint NOT NULL CHECK(price BETWEEN 2 AND 9999),
 qty int NOT NULL CHECK(qty BETWEEN 1 AND 16), filled int DEFAULT 0 CHECK(filled BETWEEN 0 AND qty),
 gross bigint NOT NULL DEFAULT 0,policy text NOT NULL,bps bigint NOT NULL,
 state text NOT NULL DEFAULT 'active' CHECK(state IN ('active','cancelled','filled','expired')),
 expires timestamptz NOT NULL,PRIMARY KEY(economy_id,id), UNIQUE(economy_id,seq)
);
CREATE INDEX active_book ON market_orders(economy_id,definition_id,trait,side,price,seq) WHERE state='active';
CREATE TABLE market_activity (
 economy_id text REFERENCES economies,seq bigint GENERATED ALWAYS AS IDENTITY,
 actor_id bigint, sale text, direction text, instance_id text, amount bigint, fee bigint,
 seen boolean NOT NULL DEFAULT false,at_time timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(economy_id,actor_id,sale),UNIQUE(economy_id,seq)
);
ALTER TABLE asset_instances ADD COLUMN escrow text, ADD COLUMN traded_at timestamptz,
 ADD FOREIGN KEY(economy_id,escrow) REFERENCES market_orders(economy_id,id),
 ADD CHECK(escrow IS NULL OR (custody='held' AND lease_id IS NULL));
CREATE UNIQUE INDEX one_serial_per_ask ON asset_instances(economy_id,escrow) WHERE escrow IS NOT NULL;
CREATE TRIGGER escrow_delta AFTER UPDATE OF escrow ON asset_instances FOR EACH ROW
 WHEN(OLD.escrow IS DISTINCT FROM NEW.escrow) EXECUTE FUNCTION record_bag_change();
GRANT UPDATE(escrow) ON asset_instances TO rochain_request;
GRANT SELECT ON market_rules,market_members TO rochain_request;
GRANT SELECT,INSERT,UPDATE ON market_orders,market_activity TO rochain_request;
ALTER TABLE market_rules ENABLE ROW LEVEL SECURITY;
ALTER TABLE market_members ENABLE ROW LEVEL SECURITY;
ALTER TABLE market_orders ENABLE ROW LEVEL SECURITY;
ALTER TABLE market_activity ENABLE ROW LEVEL SECURITY;
CREATE FUNCTION market_scope(e text) RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT e=current_setting('rochain.economy',true) AND current_setting('rochain.capability',true)='market.trade'
$$;
CREATE POLICY settlement ON market_rules TO rochain_request USING(market_scope(economy_id));
CREATE POLICY settlement ON market_members TO rochain_request USING(market_scope(economy_id));
CREATE POLICY settlement ON market_orders TO rochain_request USING(market_scope(economy_id));
CREATE POLICY settlement ON market_activity TO rochain_request USING(market_scope(economy_id));
CREATE POLICY settlement ON asset_instances TO rochain_request USING(market_scope(economy_id));
CREATE POLICY settlement ON coin_accounts TO rochain_request USING(market_scope(economy_id));
CREATE POLICY settlement ON coin_postings TO rochain_request USING(market_scope(economy_id));
CREATE POLICY settlement ON coin_holds TO rochain_request USING(market_scope(economy_id));
CREATE POLICY settlement ON command_claims TO rochain_request USING(market_scope(economy_id));
CREATE POLICY settlement ON operation_receipts TO rochain_request USING(market_scope(economy_id));
CREATE OR REPLACE FUNCTION guard_asset_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='UPDATE' THEN
   IF NEW.escrow IS DISTINCT FROM OLD.escrow THEN
     IF (current_user='rochain_request' AND NOT market_scope(NEW.economy_id))
       OR OLD.lease_until>clock_timestamp() OR NEW.version<>OLD.version
       OR NEW.holder_id IS DISTINCT FROM OLD.holder_id OR NEW.custody<>'held' THEN
       RAISE EXCEPTION 'invalid escrow';
     END IF;
     RETURN NEW;
   ELSIF OLD.escrow IS NOT NULL THEN RAISE EXCEPTION 'escrow locked';
   END IF;
   IF OLD.holder_id IS DISTINCT FROM NEW.holder_id THEN NEW.traded_at=clock_timestamp(); END IF;
 END IF;
 IF TG_OP='INSERT' THEN
   IF NEW.version<>1 OR NEW.custody<>'held' OR NEW.holder_id IS DISTINCT FROM NEW.minted_to OR NEW.lease_id IS NOT NULL THEN
     RAISE EXCEPTION 'invalid initial custody' USING ERRCODE='23514';
   END IF;
 ELSIF NEW.version=OLD.version AND NEW.custody='held' AND OLD.custody='held' AND NEW.holder_id=OLD.holder_id THEN
   IF current_setting('rochain.capability',true) IS DISTINCT FROM 'inventory.use'
      OR NEW.lease_until>clock_timestamp()+interval '30 seconds' THEN
     RAISE EXCEPTION 'invalid equip' USING ERRCODE='23514';
   END IF;
 ELSIF OLD.custody<>'held' OR NEW.version<>OLD.version+1
    OR (NEW.custody='quarantined' AND NEW.holder_id IS DISTINCT FROM OLD.holder_id)
    OR OLD.lease_until>clock_timestamp() OR NEW.lease_id IS NOT NULL
    OR current_setting('rochain.capability',true)='inventory.use' THEN
   RAISE EXCEPTION 'invalid custody transition' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;

-- Policy and moderation edits serialize with matching and invalidate old quotes.
CREATE FUNCTION market_edit() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 PERFORM pg_advisory_xact_lock(hashtextextended(NEW.economy_id,708));
 IF TG_TABLE_NAME='market_rules' AND TG_OP='UPDATE' THEN
   NEW.revision=OLD.revision+1;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER rule_edit BEFORE INSERT OR UPDATE ON market_rules FOR EACH ROW EXECUTE FUNCTION market_edit();
CREATE TRIGGER member_edit BEFORE INSERT OR UPDATE ON market_members FOR EACH ROW EXECUTE FUNCTION market_edit();

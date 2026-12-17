ALTER TABLE access_keys DROP CONSTRAINT access_keys_capabilities_check;
ALTER TABLE access_keys ADD CONSTRAINT access_keys_capabilities_check CHECK (
    cardinality(capabilities) BETWEEN 1 AND 16 AND
    capabilities <@ ARRAY['session.open','receipt.read','issuer.inspect','staff.read','staff.write',
        'counter.increment','asset.mint','asset.burn','asset.quarantine','asset.supply',
        'coin.issue','coin.sink','coin.reserve','coin.release','coin.read','inventory.use']::text[]
);
ALTER TABLE actor_sessions ADD COLUMN epoch bigint GENERATED ALWAYS AS IDENTITY;
CREATE TABLE play_heads (
 economy_id text NOT NULL REFERENCES economies, actor_id bigint NOT NULL,
 epoch bigint NOT NULL, PRIMARY KEY(economy_id,actor_id)
);
GRANT SELECT,INSERT,UPDATE(epoch) ON play_heads TO rochain_request;
ALTER TABLE play_heads ENABLE ROW LEVEL SECURITY;
CREATE POLICY play_scope ON play_heads TO rochain_request USING (
 economy_id=current_setting('rochain.economy',true) AND actor_id=nullif(current_setting('rochain.actor',true),'')::bigint
 AND current_setting('rochain.capability',true)='inventory.use');

-- Serialize cursor allocation within each player's inventory, including removals.
CREATE INDEX bag_snapshot ON asset_instances(economy_id,holder_id,instance_id) WHERE custody='held';
CREATE TABLE bag_heads (
 economy_id text NOT NULL REFERENCES economies, actor_id bigint NOT NULL,
 revision bigint NOT NULL, PRIMARY KEY(economy_id,actor_id)
);
CREATE TABLE bag_changes (
 economy_id text NOT NULL,actor_id bigint NOT NULL,revision bigint NOT NULL,
 instance_id text NOT NULL,PRIMARY KEY(economy_id,actor_id,revision),
 FOREIGN KEY(economy_id,actor_id) REFERENCES bag_heads
);
GRANT SELECT ON bag_changes TO rochain_request;
ALTER TABLE bag_changes ENABLE ROW LEVEL SECURITY;
CREATE POLICY bag_scope ON bag_changes TO rochain_request USING (
 economy_id=current_setting('rochain.economy',true) AND actor_id=nullif(current_setting('rochain.actor',true),'')::bigint
 AND current_setting('rochain.capability',true)='inventory.use');
CREATE FUNCTION record_bag_change() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER
 SET search_path=pg_catalog,public AS $$
DECLARE a bigint; rev bigint;
BEGIN
 FOR a IN SELECT DISTINCT actor FROM (VALUES
   (CASE WHEN TG_OP='UPDATE' AND OLD.custody='held' THEN OLD.holder_id END),
   (CASE WHEN NEW.custody='held' THEN NEW.holder_id END)
 ) actors(actor) WHERE actor IS NOT NULL ORDER BY actor LOOP
   INSERT INTO bag_heads VALUES(NEW.economy_id,a,1)
   ON CONFLICT(economy_id,actor_id) DO UPDATE SET revision=bag_heads.revision+1 RETURNING revision INTO rev;
   INSERT INTO bag_changes VALUES(NEW.economy_id,a,rev,NEW.instance_id);
 END LOOP;
 RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION record_bag_change() FROM PUBLIC;
INSERT INTO bag_heads SELECT economy_id,holder_id,count(*) FROM asset_instances WHERE custody='held' GROUP BY 1,2;
INSERT INTO bag_changes SELECT economy_id,holder_id,row_number() OVER(PARTITION BY economy_id,holder_id ORDER BY instance_id),instance_id
 FROM asset_instances WHERE custody='held';
CREATE TRIGGER bag_update AFTER INSERT OR UPDATE OF holder_id,custody,version ON asset_instances
 FOR EACH ROW EXECUTE FUNCTION record_bag_change();

ALTER TABLE asset_instances ADD COLUMN lease_until timestamptz, ADD COLUMN lease_id text,
 ADD CHECK (num_nonnulls(lease_id,lease_until,lease_generation) IN (0,3));
GRANT UPDATE(lease_generation,lease_until,lease_id) ON asset_instances TO rochain_request;
CREATE POLICY equip_scope ON asset_instances FOR UPDATE TO rochain_request USING (
 economy_id=current_setting('rochain.economy',true) AND holder_id=nullif(current_setting('rochain.actor',true),'')::bigint
 AND custody='held' AND current_setting('rochain.capability',true)='inventory.use');
CREATE OR REPLACE FUNCTION guard_asset_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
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

ALTER TABLE market_members ADD COLUMN link_group text, ADD COLUMN flagged boolean NOT NULL DEFAULT false,
 ADD COLUMN hold_until timestamptz;
ALTER TABLE market_rules ADD COLUMN bundles boolean NOT NULL DEFAULT false,
 ADD COLUMN named boolean NOT NULL DEFAULT false, ADD COLUMN auctions boolean NOT NULL DEFAULT false,
 ADD COLUMN discovery boolean NOT NULL DEFAULT false;
CREATE TABLE operators(
 economy_id text REFERENCES economies, staff text, role text NOT NULL CHECK(role IN ('read','moderate','correct')),
 digest bytea NOT NULL CHECK(octet_length(digest)=32), PRIMARY KEY(economy_id,staff), UNIQUE(economy_id,digest));
CREATE TABLE operator_log(
 economy_id text, seq bigint GENERATED ALWAYS AS IDENTITY, staff text, action text NOT NULL,
 ticket text NOT NULL,subject bigint NOT NULL,reason text NOT NULL,created timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(economy_id,seq),FOREIGN KEY(economy_id,staff) REFERENCES operators);
CREATE TRIGGER fixed_ops BEFORE UPDATE OR DELETE ON operator_log FOR EACH ROW EXECUTE FUNCTION immutable_asset_record();
CREATE TABLE corrections(
 economy_id text, ticket text, proposer text NOT NULL, actor bigint NOT NULL, item text NOT NULL,
 version bigint NOT NULL, amount bigint NOT NULL CHECK(amount BETWEEN 1 AND 1000),issuer text NOT NULL, settled boolean NOT NULL DEFAULT false,
 PRIMARY KEY(economy_id,ticket), FOREIGN KEY(economy_id,proposer) REFERENCES operators,
 FOREIGN KEY(economy_id,item) REFERENCES asset_instances);
ALTER TABLE market_orders DROP CONSTRAINT market_orders_side_check;
ALTER TABLE market_orders ADD CHECK(side IN ('bid','ask','exact','locked'));
CREATE TABLE deals(
 seq bigint GENERATED ALWAYS AS IDENTITY,
 economy_id text REFERENCES economies,id text,kind text NOT NULL CHECK(kind IN ('offer','auction')),
 owner_id bigint NOT NULL,recipient bigint NOT NULL DEFAULT 0,
 terms jsonb NOT NULL, digest text NOT NULL, revision int NOT NULL DEFAULT 1,
 end_at timestamptz NOT NULL, hard_end timestamptz NOT NULL, amount bigint NOT NULL DEFAULT 0,
 leader bigint NOT NULL DEFAULT 0,hold text NOT NULL DEFAULT '',state text NOT NULL DEFAULT 'active',
 PRIMARY KEY(economy_id,id),CHECK(end_at<=hard_end),CHECK(state IN ('active','filled','cancelled','expired')));
CREATE INDEX due_deals ON deals(economy_id,end_at) WHERE state='active';
CREATE TABLE searches(
 economy_id text REFERENCES economies,actor_id bigint,id text,definition_id text NOT NULL,trait text NOT NULL,
 ceiling bigint NOT NULL CHECK(ceiling BETWEEN 2 AND 9999),cooldown integer NOT NULL CHECK(cooldown BETWEEN 1 AND 86400),
 muted boolean NOT NULL DEFAULT false, inside boolean NOT NULL DEFAULT false,last_sent timestamptz,
 PRIMARY KEY(economy_id,actor_id,id));
CREATE TABLE notices(
 economy_id text,actor_id bigint,id text,seq bigint GENERATED ALWAYS AS IDENTITY,
 price bigint NOT NULL,created timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(economy_id,actor_id,seq), FOREIGN KEY(economy_id,actor_id,id) REFERENCES searches ON DELETE CASCADE);
ALTER TABLE deals ENABLE ROW LEVEL SECURITY;
ALTER TABLE searches ENABLE ROW LEVEL SECURITY;
ALTER TABLE notices ENABLE ROW LEVEL SECURITY;
CREATE POLICY settlement ON deals TO rochain_request USING(market_scope(economy_id));
CREATE POLICY settlement ON searches TO rochain_request USING(market_scope(economy_id));
CREATE POLICY settlement ON notices TO rochain_request USING(market_scope(economy_id));
GRANT SELECT,INSERT,UPDATE ON deals,notices TO rochain_request;
GRANT SELECT,INSERT,UPDATE,DELETE ON searches TO rochain_request;
CREATE UNIQUE INDEX decision_once ON operator_log(economy_id,ticket) WHERE action IN ('dismiss','confirm');

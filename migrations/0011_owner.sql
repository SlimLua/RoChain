-- Private owner history. Neither the player API nor issuer credentials get grants here.
CREATE TABLE owner_changes (
 economy_id text REFERENCES economies, request_id text, seq bigint GENERATED ALWAYS AS IDENTITY,
 action text NOT NULL CHECK(action IN ('mint','quarantine','annotate','budget')),
 target text NOT NULL, actor_id text NOT NULL, reason text NOT NULL, before_value text NOT NULL,
 after_value text NOT NULL, intent bytea NOT NULL, created timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(economy_id,request_id), UNIQUE(economy_id,seq)
);
CREATE INDEX owner_target ON owner_changes(economy_id,target,action,seq DESC);
CREATE TRIGGER retain_owner_changes BEFORE DELETE OR UPDATE ON owner_changes
 FOR EACH ROW EXECUTE FUNCTION immutable_asset_record();

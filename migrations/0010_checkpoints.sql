-- Private local mock. Never publish the mapping from streams to channels.
CREATE TABLE local_checkpoints(
 economy_id text,stream_id text,first_seq bigint CHECK(first_seq>0),
 last_seq bigint NOT NULL CHECK(last_seq>=first_seq),batch jsonb NOT NULL,
 PRIMARY KEY(economy_id,stream_id,first_seq),
 FOREIGN KEY(economy_id,stream_id) REFERENCES ledger_streams);
CREATE TRIGGER fixed_checkpoint BEFORE UPDATE OR DELETE ON local_checkpoints FOR EACH ROW EXECUTE FUNCTION immutable_asset_record();

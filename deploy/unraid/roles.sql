-- Fresh dedicated staging database, after running hosted migrate.
REVOKE ALL ON DATABASE rochain FROM public;
CREATE ROLE rc_reader LOGIN;
CREATE ROLE rc_api LOGIN NOINHERIT;
CREATE ROLE rc_worker LOGIN;
CREATE ROLE rc_backup LOGIN BYPASSRLS;
GRANT CONNECT ON DATABASE rochain TO rc_reader,rc_api,rc_worker,rc_backup;
GRANT SELECT ON ALL TABLES IN SCHEMA public TO rc_reader,rc_worker,rc_backup;
GRANT SELECT ON ALL SEQUENCES IN SCHEMA public TO rc_backup;
ALTER ROLE rc_reader SET default_transaction_read_only=on;
ALTER ROLE rc_backup SET default_transaction_read_only=on;
REVOKE SELECT ON operators,access_keys,actor_sessions FROM rc_reader,rc_worker;
GRANT SELECT(economy_id,key_id,universe_id,environment,generation,revoked_at,capabilities) ON access_keys TO rc_reader,rc_worker;
GRANT SELECT(economy_id,key_id,expires_at) ON actor_sessions TO rc_reader,rc_worker;
GRANT SELECT ON schema_migrations,economies,approved_universes,access_keys TO rc_api;
GRANT UPDATE(requests,window_start) ON access_keys TO rc_api;
GRANT UPDATE(enabled) ON approved_universes TO rc_api;
GRANT SELECT(economy_id,key_id,expires_at) ON actor_sessions TO rc_api;
GRANT SELECT(economy_id,operation_id,transaction_id) ON operation_receipts TO rc_api;
GRANT SELECT(intent_hash) ON command_claims TO rc_api;
GRANT SELECT(value) ON test_counters TO rc_api;
GRANT SELECT(head_hash) ON ledger_streams TO rc_api;
GRANT SELECT(event_hash) ON ledger_events TO rc_api;
GRANT SELECT(delivered_at) ON ledger_outbox TO rc_api;
GRANT SELECT(current_version) ON asset_catalog TO rc_api;
GRANT SELECT(tradable) ON asset_versions TO rc_api;
GRANT SELECT(allowance) ON asset_budgets TO rc_api;
GRANT SELECT(reward_slot) ON asset_rewards TO rc_api;
GRANT SELECT(custody) ON asset_instances TO rc_api;
GRANT SELECT(used) ON coin_budgets TO rc_api;
GRANT SELECT(balance) ON coin_accounts TO rc_api;
GRANT SELECT(amount) ON coin_postings TO rc_api;
GRANT SELECT(state) ON coin_holds TO rc_api;
GRANT rochain_request TO rc_api;
CREATE POLICY api_staging ON economies FOR SELECT TO rc_api USING (environment='staging');
GRANT INSERT,UPDATE ON market_orders,market_activity,notices,deals,searches,asset_instances,coin_accounts,coin_holds,coin_postings,operation_receipts,command_claims,ledger_streams,ledger_events,ledger_outbox,bag_heads,bag_changes TO rc_worker;
GRANT DELETE ON searches TO rc_worker;
GRANT USAGE ON SEQUENCE market_orders_seq_seq,market_activity_seq_seq,notices_seq_seq,deals_seq_seq TO rc_worker;
DO $$
DECLARE rel text;
BEGIN
 FOR rel IN SELECT tablename FROM pg_tables WHERE schemaname='public' AND rowsecurity LOOP
   EXECUTE format('CREATE POLICY dashboard_staging ON %I FOR SELECT TO rc_reader USING (economy_id=''rochain_stage'')',rel);
   EXECUTE format('CREATE POLICY worker_staging ON %I TO rc_worker USING (economy_id=''rochain_stage'')',rel);
 END LOOP;
END $$;

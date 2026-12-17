-- Operator-side sandbox example. Apply once after publishing the sky definition.
-- psql -v economy=your_economy -v definition=sky -f sdk/presets/exchange.sql
BEGIN;
INSERT INTO market_rules(economy_id,definition_id,revision,mode,pilot,exact,lo,hi,max_units,bps,cooldown,bundles,named,auctions,discovery)
VALUES (:'economy','*',1,'exchange',true,false,2,9999,4,0,60,false,false,false,false),
       (:'economy',:'definition',1,'exchange',true,false,2,9999,4,0,60,false,false,false,false);
COMMIT;

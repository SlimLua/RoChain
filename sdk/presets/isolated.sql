-- Explicit opt-in for the disposable demonstration. No named trades.
BEGIN;
UPDATE market_rules SET exact=true,bundles=true,auctions=true,discovery=true
 WHERE economy_id=:'economy' AND definition_id IN ('*',:'definition') AND mode='exchange';
COMMIT;

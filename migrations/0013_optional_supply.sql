-- NULL means unlimited. Existing positive ceilings and zero issuer pauses survive.
ALTER TABLE asset_catalog ALTER COLUMN lifetime_cap DROP NOT NULL;
ALTER TABLE asset_budgets ALTER COLUMN allowance DROP NOT NULL;
ALTER TABLE asset_catalog ADD CHECK (issued >= 0);
ALTER TABLE asset_budgets ADD CHECK (used >= 0);

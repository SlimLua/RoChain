-- Trusted provisioning and execution only. No request role grants.
CREATE TABLE craft_recipes (
 economy_id text, recipe text, revision bigint CHECK(revision>0),
 issuer text NOT NULL, material text NOT NULL, material_version bigint NOT NULL,
 consume int NOT NULL CHECK(consume BETWEEN 1 AND 16),
 product text NOT NULL, product_version bigint NOT NULL,
 produce int NOT NULL CHECK(produce BETWEEN 1 AND 16),
 PRIMARY KEY(economy_id,recipe,revision),
 FOREIGN KEY(economy_id,material,material_version) REFERENCES asset_versions,
 FOREIGN KEY(economy_id,product,product_version) REFERENCES asset_versions,
 FOREIGN KEY(economy_id,product,issuer) REFERENCES asset_budgets);
CREATE TRIGGER fixed_recipe BEFORE UPDATE OR DELETE ON craft_recipes FOR EACH ROW EXECUTE FUNCTION immutable_asset_record();
CREATE TABLE craft_units (
 economy_id text, operation_id text, output boolean, slot int CHECK(slot BETWEEN 1 AND 16),
 instance_id text NOT NULL, quantity int NOT NULL DEFAULT 1 CHECK(quantity=1),
 PRIMARY KEY(economy_id,operation_id,output,slot), UNIQUE(economy_id,output,instance_id),
 FOREIGN KEY(economy_id,operation_id) REFERENCES command_claims,
 FOREIGN KEY(economy_id,instance_id) REFERENCES asset_instances);
CREATE TRIGGER fixed_units BEFORE UPDATE OR DELETE ON craft_units FOR EACH ROW EXECUTE FUNCTION immutable_asset_record();
CREATE VIEW craft_lineage AS SELECT economy_id,operation_id,a.instance_id AS parent,b.instance_id AS child
 FROM craft_units a JOIN craft_units b USING(economy_id,operation_id) WHERE NOT a.output AND b.output;

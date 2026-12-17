ALTER TABLE owner_changes DROP CONSTRAINT owner_changes_action_check;
ALTER TABLE owner_changes ADD CHECK(action IN ('mint','annotate','quarantine','budget','reverse','record','define'));
ALTER TABLE owner_changes ADD COLUMN operation text, ADD FOREIGN KEY(economy_id,operation) REFERENCES command_claims(economy_id,operation_id);
CREATE UNIQUE INDEX reversal_once ON owner_changes(economy_id,target) WHERE action='reverse';
CREATE UNIQUE INDEX owner_operation ON owner_changes(economy_id,operation);
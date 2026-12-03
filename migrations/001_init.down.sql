-- Record Service schema rollback
-- Version: 0.1.0

DROP POLICY IF EXISTS records_org_isolation ON records;
ALTER TABLE records DISABLE ROW LEVEL SECURITY;

DROP INDEX IF EXISTS records_data_gin;
DROP INDEX IF EXISTS records_org_owner_idx;
DROP INDEX IF EXISTS records_org_entity_idx;
DROP INDEX IF EXISTS records_organization_id_idx;

DROP TABLE IF EXISTS records;

-- Supporting index for the records browser's default and sorted queries:
-- the (organization_id, entity_definition_id) scope plus created_at DESC
-- ordering, so LIMIT/OFFSET pages resolve via an index range scan instead
-- of a top-N sort over the entity's entire row set.
--
-- NOTE: built without CONCURRENTLY because the migration runner applies
-- each file inside a transaction, and CREATE INDEX CONCURRENTLY cannot run
-- in one. The build therefore takes a brief write lock on records. At
-- production scale, build this manually first (CREATE INDEX CONCURRENTLY);
-- IF NOT EXISTS makes this migration a no-op in that case.
CREATE INDEX IF NOT EXISTS records_org_entity_created_idx
  ON records (organization_id, entity_definition_id, created_at DESC, id DESC);
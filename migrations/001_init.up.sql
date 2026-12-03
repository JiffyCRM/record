-- Record Service schema (DML)
-- Version: 0.1.0

CREATE EXTENSION IF NOT EXISTS "pgcrypto";

-- ---------------------------------------------------------------------------
-- records (single generic table for all entity instances)
-- ---------------------------------------------------------------------------
CREATE TABLE records (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id      UUID NOT NULL,                    -- tenant isolation
    entity_definition_id UUID NOT NULL,                    -- from entity-service
    data                 JSONB NOT NULL DEFAULT '{}',      -- all field values keyed by field name/slug
    owner_id             UUID,                             -- internal_id, defaults to creator
    creator_id           UUID NOT NULL,                    -- internal_id (immutable)
    created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Core isolation & lookup indexes
CREATE INDEX records_organization_id_idx ON records (organization_id);
CREATE INDEX records_org_entity_idx ON records (organization_id, entity_definition_id);
CREATE INDEX records_org_owner_idx ON records (organization_id, owner_id);

-- JSONB support for filtering / sorting on data fields
CREATE INDEX records_data_gin ON records USING GIN (data jsonb_path_ops);

-- ---------------------------------------------------------------------------
-- Row Level Security (safety net, in addition to application-layer scoping)
-- ---------------------------------------------------------------------------
ALTER TABLE records ENABLE ROW LEVEL SECURITY;

CREATE POLICY records_org_isolation ON records
    USING (organization_id = current_setting('app.current_organization_id')::uuid);

COMMENT ON TABLE records IS 'Generic CRM record store. One row per record instance across all entity definitions.';
COMMENT ON COLUMN records.data IS 'JSONB payload keyed by field definition name/slug. Values follow field types from entity-service.';

# Data Model — Record Service (DML)

This service owns actual CRM record data. Entity and field definitions live in
the `entity` service; this service only stores record instances.

## The only table: `records`

| Column | Type | Notes |
|--------|------|-------|
| id | UUID PK | Default `gen_random_uuid()` |
| organization_id | UUID NOT NULL | Tenant isolation; indexed |
| entity_definition_id | UUID NOT NULL | From entity-service; indexed with organization_id |
| data | JSONB NOT NULL DEFAULT '{}' | All field values keyed by field name/slug; GIN indexed |
| owner_id | UUID | Internal ID; defaults to creator; indexed with organization_id |
| creator_id | UUID NOT NULL | Internal ID (immutable), set from `x-user-id` |
| created_at | TIMESTAMPTZ NOT NULL DEFAULT now() | |
| updated_at | TIMESTAMPTZ NOT NULL DEFAULT now() | Auto-updated on write |

### Indexes

- `records_organization_id_idx` — `(organization_id)`
- `records_org_entity_idx` — `(organization_id, entity_definition_id)`
- `records_org_owner_idx` — `(organization_id, owner_id)`
- `records_data_gin` — `USING GIN (data jsonb_path_ops)` for JSONB filtering/sorting

Additional expression indexes can be added later for common filter paths.

## Row Level Security

RLS is enabled as a safety net:

```sql
ALTER TABLE records ENABLE ROW LEVEL SECURITY;

CREATE POLICY records_org_isolation ON records
    USING (organization_id = current_setting('app.current_organization_id')::uuid);
```

The service sets `app.current_organization_id` (via `set_config(..., true)`) at
the start of every transaction, scoped to that transaction.

## Data Shape Inside `data`

```json
{
  "name": "Acme Corp",
  "website": "https://acme.example",
  "phone": "+1-555-0100",
  "email": "hello@acme.example",
  "status": "qualified",
  "value": 10000
}
```

- Keys are the field `name` (slug) from `field_definition` in entity-service.
- Values follow the field type (string, number, boolean, null).
- Validation happens in the service layer against current field definitions
  before every write.

## Soft Relationships

Relationships (e.g. Contact → Account) are stored as ordinary UUID/text values
inside `data`. When a proper `reference` field type is added later, the same
JSONB column will hold the target record ID.

## Delete Behavior (v1)

Hard delete only. `DeleteRecord` permanently removes the row. No `archived_at`,
no restore, no "list deleted" in v1. Soft-delete can be added later as an
additive schema change.

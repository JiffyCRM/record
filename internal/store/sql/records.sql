-- name: record_create
INSERT INTO records (
    id, organization_id, entity_definition_id, data, owner_id, creator_id
)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING id, organization_id, entity_definition_id, data, owner_id, creator_id, created_at, updated_at;

-- name: record_get
SELECT id, organization_id, entity_definition_id, data, owner_id, creator_id, created_at, updated_at
FROM records
WHERE id = $1 AND organization_id = $2;

-- name: record_update
UPDATE records
SET data = $3,
    owner_id = COALESCE($4, owner_id),
    updated_at = now()
WHERE id = $1 AND organization_id = $2
RETURNING id, organization_id, entity_definition_id, data, owner_id, creator_id, created_at, updated_at;

-- name: record_delete
DELETE FROM records
WHERE id = $1 AND organization_id = $2;

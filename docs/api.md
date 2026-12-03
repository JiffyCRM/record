# API Reference — Record Service

All RPCs (except health) require the gRPC metadata key:

```
x-user-id: <internal_id from identity-link>
```

## Permission Codes

| Code | Description |
|------|-------------|
| `record.create` | Create a record |
| `record.read` | Read / list records |
| `record.update` | Update a record |
| `record.delete` | Delete a record |

## Records

### CreateRecord

Creates a new record instance for an entity.

**Request:** `organization_id`, `entity_definition_id` (or `entity_name`), `data`,
optional `owner_id`, optional `strip_sensitive`.

**Response:** The created `Record`.

**Permission:** `record.create`

**Behavior:**
- Resolves `entity_name` (slug) → `entity_definition_id` via entity-service.
- Validates `data` against current field definitions (required fields, types).
- `owner_id` defaults to the creator (`x-user-id`).
- Emits `record.created` audit event.

### GetRecord

Fetches a single record by ID.

**Request:** `organization_id`, `record_id`, optional `strip_sensitive`.

**Response:** The `Record`.

**Permission:** `record.read`

**Behavior:**
- Scoped by `organization_id` — records from other orgs are invisible.
- Strips sensitive fields if `strip_sensitive = true`.

### UpdateRecord

Updates a record's `data` and/or `owner_id` (partial update).

**Request:** `organization_id`, `record_id`, `data`, optional `owner_id`,
optional `strip_sensitive`.

**Response:** The updated `Record`.

**Permission:** `record.update`

**Behavior:**
- Only keys present in `data` are validated (partial update).
- Emits `record.updated` audit event.

### DeleteRecord

Hard deletes a record (permanent).

**Request:** `organization_id`, `record_id`.

**Response:** `google.protobuf.Empty`.

**Permission:** `record.delete`

**Behavior:**
- Permanently removes the row. No soft-delete/archive in v1.
- Emits `record.deleted` audit event.

### ListRecords

Lists records with ordered filters, sort, and pagination — all in one request.

**Request:** `organization_id`, `entity_definition_id` (or `entity_name`),
`filters[]`, `sort[]`, `limit`, `offset`, optional `strip_sensitive`.

**Response:** `records[]` + `total_count`.

**Permission:** `record.read`

**Behavior:**
- Filters are ANDed in the order sent; supported operators depend on field type.
- Sort supports multiple fields, system columns and JSONB data paths.
- Pagination is mandatory (limit/offset).

## Frontend Metadata

### ListFilterableFields

Returns fields the frontend may use in filters, derived from current field
definitions.

**Request:** `organization_id`, `entity_definition_id` (or `entity_name`).

**Response:** `fields[]` with `name`, `display_name`, `field_type`, `operators[]`,
`enum_options[]`, `is_sensitive`.

### ListSortableFields

Returns fields the frontend may use in sort.

**Request:** Same as `ListFilterableFields`.

**Response:** `fields[]` with `name`, `display_name`, `field_type`.

## MCP Tool Discovery

### MCPDescribe

Returns the list of record-service tools available to AI agents, each with a
JSON Schema input, required permission code, and description.

**Request:** `organization_id`, `user_id`.

**Response:** `tools[]` with `name`, `description`, `schema`, `requires_permission`,
`permission_code`; plus `server_version` and `generated_at`.

**Tools exposed:**

| Tool | Permission | Description |
|------|-----------|-------------|
| `CreateRecord` | `record.create` | Create a new CRM record for an entity |
| `GetRecord` | `record.read` | Fetch a single CRM record by ID |
| `UpdateRecord` | `record.update` | Update a CRM record's field values and/or owner |
| `DeleteRecord` | `record.delete` | Permanently delete a CRM record |
| `ListRecords` | `record.read` | List records with filters, sort, and pagination |

**Behavior:**
- Agents set `strip_sensitive = true` on any tool invocation to have `is_sensitive`
  fields stripped from responses (phone, email, address, etc.).
- Field descriptions come from entity-service (`field_definition.description`);
  record-service only advertises agent-callable record operations.

## Error Codes

| Situation | gRPC Code |
|-----------|-----------|
| Missing `x-user-id` | Unauthenticated |
| Invalid UUID format | InvalidArgument |
| Missing permission | PermissionDenied |
| Entity not found | InvalidArgument |
| Record not found | NotFound |
| Validation failure (data/type/required) | InvalidArgument |
| Filter/sort field not allowed | InvalidArgument |
| Internal error | Internal |

## gRPC Examples

```bash
grpcurl -plaintext localhost:50055 list

# Create a record
grpcurl -plaintext -H "x-user-id: ${USER_ID}" -d '{
  "organization_id": "<org-id>",
  "entity_definition_id": "<entity-id>",
  "data": {"name": "Acme Corp", "status": "qualified"}
}' localhost:50055 record.v1.RecordService/CreateRecord

# List with filters and sort
grpcurl -plaintext -H "x-user-id: ${USER_ID}" -d '{
  "organization_id": "<org-id>",
  "entity_definition_id": "<entity-id>",
  "filters": [
    {"field": "status", "op": "eq", "value": {"stringValue": "qualified"}},
    {"field": "value", "op": "gte", "value": {"numberValue": 10000}}
  ],
  "sort": [
    {"field": "value", "direction": "desc"},
    {"field": "created_at", "direction": "desc"}
  ],
  "limit": 50,
  "offset": 0
}' localhost:50055 record.v1.RecordService/ListRecords

# Discover MCP tools for agents
grpcurl -plaintext -H "x-user-id: ${USER_ID}" -d '{
  "organization_id": "<org-id>",
  "user_id": "${USER_ID}"
}' localhost:50055 record.v1.RecordService/MCPDescribe
```

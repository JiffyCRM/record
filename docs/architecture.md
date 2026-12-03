# Architecture — Record Service (DML)

The record-service owns all CRM record data (DML) for every entity (default and
custom) in JiffyCRM. It is stateless, tenant-scoped, and built on the same
patterns as the `entity` and `membership` services.

## Components

```
┌─────────────────┐      x-user-id + gRPC      ┌─────────────────────────┐
│   UI / Agents   │ ─────────────────────────> │   record-service (gRPC) │
└─────────────────┘                            │                         │
                                               │  • auth interceptor     │
                                               │  • permission check     │
                                               │  • validation           │
                                               │  • filter/sort builder  │
                                               │  • sensitivity stripping│
                                               │  • audit event publish  │
                                               └───────────┬─────────────┘
                                                           │
                                                           │ organization_id scoped
                                                           ▼
                                               ┌─────────────────────────┐
                                               │   record Postgres (dedicated)   │
                                               │  • single `records` table     │
                                               │  • JSONB `data` column        │
                                               │  • GIN / expression indexes   │
                                               │  • RLS policies (safety net)  │
                                               └───────────────────────────────┘
```

## Data Flow

Every RPC follows the same pipeline:

1. **Auth**: `x-user-id` metadata is extracted and validated (UUID required).
2. **Authorize**: `membership.CheckPermission` is called with the appropriate
   `record.*` permission code before any read or write.
3. **Resolve**: `entity_definition_id` (canonical UUID) or `entity_name` (slug)
   is resolved to an entity definition ID via the entity-service.
4. **Load fields**: Field definitions are fetched from entity-service for
   validation, sensitivity flags, and filter/sort metadata.
5. **Validate**: Write payloads are validated against current field definitions
   (required fields, types, allowed keys).
6. **Execute**: Parameterized SQL is executed against the `records` table,
   always scoped by `organization_id`. `SET LOCAL app.current_organization_id`
   enables RLS as a safety net.
7. **Sensitivity**: If `strip_sensitive = true`, fields marked `is_sensitive`
   are removed from the returned `data`.
8. **Audit**: A domain event (`record.created` / `record.updated` / `record.deleted`)
   is published via the `EventPublisher` interface (no-op/log in v1).

## Key Design Decisions

| Decision | Rationale |
|----------|-----------|
| Single `records` table with JSONB `data` | Default and custom entities share the same storage path; no typed tables |
| Hard delete only (v1) | Simplicity; soft-delete can be added later as an additive schema change |
| Ordered multi-condition filters | Filters are ANDed in the order the client sends them; supports index usage and readability |
| `ListFilterableFields` / `ListSortableFields` | Frontend builds dynamic UIs without hard-coding column names |
| RLS as safety net | Application-layer `organization_id` scoping is primary; RLS catches mistakes |
| `set_config` for RLS context | `SET LOCAL` equivalent via `set_config(..., true)` scoped to the transaction |
| `EventPublisher` interface | Audit events emitted but no consumer required in v1; audit-service plugs in later |

## Integration Points

| Service | Usage |
|---------|-------|
| `entity` | Field definitions (validation, sensitivity, filter/sort metadata), entity name→ID resolution |
| `membership` | `CheckPermission` for `record.create/read/update/delete` |
| `identity-link` | Indirect only (via `x-user-id` opaque internal ID) |
| Future `audit-service` | Consumes domain events emitted on create/update/delete |

## Communication Rules

- Requires `x-user-id` metadata on every RPC (health service exempt).
- Never trusts client-supplied organization membership; always scopes by
  `organization_id` from the request, verified by the caller's membership context.
- Services never share databases. record-service owns the `record` database.
- No cross-tenant joins. Ever.

## MCP (Agent Tool Discovery)

record-service implements `MCPDescribe` (from `mcp.v1.MCPService`) so AI agents
can discover and invoke record CRUD tools. Each tool declares:

- **Name** — the tool identifier (`CreateRecord`, `GetRecord`, `UpdateRecord`,
  `DeleteRecord`, `ListRecords`)
- **Description** — human-readable description for the agent
- **Schema** — JSON Schema (Draft 2020-12) describing the input parameters
- **RequiresPermission** — always `true` for record tools
- **PermissionCode** — the corresponding `record.*` code checked via membership

Field descriptions come from entity-service (`field_definition.description`);
record-service only advertises agent-callable record operations. Agents set
`strip_sensitive = true` on any tool invocation to have `is_sensitive` fields
stripped from responses.


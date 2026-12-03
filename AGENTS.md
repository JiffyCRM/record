# Agent rules — record-service (JiffyCRM)

This service owns CRM record data (DML). It follows the same conventions as the
`entity` and `membership` services so any JiffyCRM backend engineer can navigate it.

## Key invariants

- **Every query and mutation is scoped by `organization_id`.** Never write a query
  that filters records without `organization_id = $1`. RLS is the safety net, not
  the primary enforcement.
- **`x-user-id` metadata is required** on every RPC (enforced by the auth
  interceptor, exempt only for gRPC health).
- **Permission check via membership** before every read/write: `record.create`,
  `record.read`, `record.update`, `record.delete`.
- **Data lives in one generic `records` table** with a JSONB `data` column. No
  typed tables per entity.
- **Hard delete only** in v1 (no soft-delete/archive).
- **Sensitivity stripping** is explicit: `strip_sensitive = true` on the request
  (set by the agent gateway). Human UI callers leave it false/unset.
- **Never concatenate raw user input into SQL.** Filters/sort are built from a
  whitelist of operators and field names, always parameterized.
- **Audit events** are emitted via an `EventPublisher` interface (no-op/log impl
  for now; audit-service consumes later).
- **MCP tool discovery** via `MCPDescribe` — agents can discover and invoke
  record CRUD tools (`CreateRecord`, `GetRecord`, `UpdateRecord`, `DeleteRecord`,
  `ListRecords`). Each tool declares its JSON Schema, required permission code,
  and description. Field descriptions come from entity-service.
- **Store interface first**: the `Store` interface is the boundary; pgx is one
  implementation. Mock it for unit tests.
- **Follow entity-service layout**: `api/proto/record/v1`, `cmd/server`, `cmd/migrate`,
  `internal/{auth,config,permission,entityclient,server,service,store}`, `migrations/`,
  `docs/`.

## Testing

- `make test` runs all tests.
- Store integration tests use testcontainers-go (`postgres:16-alpine`) and skip
  automatically when Docker is unavailable.
- Isolation tests are non-negotiable: data in org A must be invisible/immutable
  from org B.

## Proto regeneration

- `make generate` runs `./scripts/generate.sh` which installs pinned
  `protoc-gen-go` / `protoc-gen-go-grpc` and regenerates `api/record/v1/`.

## Local dev

```bash
# Start dedicated Postgres (host port 5436)
docker compose up -d record-postgres

# Apply migrations
export DATABASE_URL='postgres://record:record@localhost:5436/record?sslmode=disable'
go run ./cmd/migrate up

# Start server
go run ./cmd/server
```

gRPC listens on port `50055` by default.

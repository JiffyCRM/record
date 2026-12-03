# Record Service

Go + gRPC + PostgreSQL service that owns **CRM record data (DML)** for every entity
(default and custom) in JiffyCRM.

## What it does

- Stores all records in a single generic `records` table (JSONB `data` column).
- Treats default entities (Account, Contact, Lead, Deal, Activity, Task) and fully
  custom entities exactly the same at the storage layer.
- Hard delete only (v1).
- Rich filtering and sorting on any field inside the JSONB `data`, with ordered
  multi-condition filters, in a single `ListRecords` request.
- Frontend-friendly metadata RPCs (`ListFilterableFields`, `ListSortableFields`) so
  the UI can build dynamic filter/sort UIs without hard-coding column names.
- Strips sensitive fields when the caller is an agent (`strip_sensitive = true`).
- Tenant-scoped by `organization_id` everywhere (application layer + RLS safety net).
- Emits domain events on create/update/delete for a future audit-service.

## Depends on

| Service | Usage |
|---------|-------|
| `entity` | Fetch entity + field definitions for validation, sensitivity flags, and allowed filter/sort fields |
| `membership` | `CheckPermission` / `CheckPermissions` for `record.*` permissions |

## Layout

```
api/proto/record/v1/record.proto   gRPC contract
api/record/v1/                     Generated Go stubs
cmd/server/                        gRPC server entrypoint
cmd/migrate/                       Migration runner (up/down)
internal/auth/                     x-user-id interceptor and context helpers
internal/config/                   Environment configuration
internal/permission/               Permission code constants + membership gRPC client
internal/entityclient/             Client to entity-service (field definitions, entity resolution)
internal/server/                   gRPC wiring, health, interceptors
internal/service/                  Handlers, authorization, validation, filter builder, audit events
internal/store/                    Store interface, models, pgx implementation
internal/store/sql/                Embedded named SQL queries
migrations/                        Schema, embedded files
docs/                              Complete service documentation
AGENTS.md                          Agent rules and invariants
VERSION                            Single source of the service version
```

## Requirements

- Go 1.26.5+
- PostgreSQL 16+ (or Docker)
- `protoc` only when regenerating the API
- Docker for local database and testcontainers integration tests
- A reachable `membership` gRPC service (for permission checks)
- A reachable `entity` gRPC service (for field definitions and entity resolution)

## Configuration

| Variable | Required | Default | Notes |
|----------|----------|---------|-------|
| `DATABASE_URL` | yes | - | Dedicated `record` database |
| `MEMBERSHIP_ADDR` | no | `localhost:50052` | membership gRPC address |
| `ENTITY_ADDR` | no | `localhost:50054` | entity gRPC address |
| `GRPC_PORT` | no | `50055` | gRPC listen port |
| `LOG_LEVEL` | no | `info` | `debug`, `info`, `warn`, `error` |

This service has its own database. It never reads or writes another service's tables.

## Run locally

Start the dedicated Postgres container (host port `5436`):

```bash
docker compose up -d record-postgres
```

Dev secrets are managed in Infisical. The repository is linked to the `jiffycrm`
project through `.infisical.yaml`.

```bash
infisical login
infisical init     # first time only; select jiffycrm
```

The Infisical `dev` environment must contain `DATABASE_URL`. Then apply migrations
and start the server:

```bash
infisical secrets-manager run --env=dev -- make migrate
infisical secrets-manager run --env=dev -- make run
```

Without Infisical:

```bash
export DATABASE_URL='postgres://record:record@localhost:5436/record?sslmode=disable'
export MEMBERSHIP_ADDR='localhost:50052'
export ENTITY_ADDR='localhost:50054'
make migrate
make run
```

## API summary

All RPCs (except health) require the gRPC metadata key `x-user-id`
(the opaque `internal_id` from identity-link, supplied by the UI server).

| Group | RPCs |
|-------|------|
| Records | `CreateRecord`, `GetRecord`, `UpdateRecord`, `DeleteRecord`, `ListRecords` |
| Metadata | `ListFilterableFields`, `ListSortableFields` |
| MCP | `MCPDescribe` — agent tool discovery |

Permission codes: `record.create`, `record.read`, `record.update`, `record.delete`.

Full request/response details are in [docs/api.md](docs/api.md).

## MCP (Agent Tool Discovery)

record-service implements `MCPDescribe` so AI agents can discover record CRUD
tools. Each tool declares its JSON Schema input, required permission, and
description. Field descriptions come from entity-service
(`field_definition.description`); record-service only advertises agent-callable
record operations.

Tools exposed:
- `CreateRecord` — `record.create`
- `GetRecord` — `record.read`
- `UpdateRecord` — `record.update`
- `DeleteRecord` — `record.delete`
- `ListRecords` — `record.read`

Agents set `strip_sensitive = true` on any tool invocation to have
`is_sensitive` fields stripped from responses (phone, email, address, etc.).

## gRPC examples

Reflection and the standard health service are enabled.

```bash
grpcurl -plaintext localhost:50055 list
grpcurl -plaintext localhost:50055 grpc.health.v1.Health/Check

grpcurl -plaintext -H "x-user-id: ${USER_ID}" -d '{
  "organization_id": "<org-id>",
  "entity_definition_id": "<entity-id>",
  "data": {"name": "Acme Corp", "status": "qualified"}
}' localhost:50055 record.v1.RecordService/CreateRecord
```

## Tests

```bash
make test
```

Unit tests cover configuration, auth interceptor, validation, filter builder,
sensitivity stripping, error mapping, and audit publishing. Store integration
tests use `testcontainers-go` with `postgres:16-alpine` and skip automatically
when Docker is unavailable.

To run integration tests against an existing disposable database:

```bash
TEST_DATABASE_URL='postgres://user:pass@host:5432/disposable?sslmode=disable' \
  go test ./internal/store -v
```

Warning: the tests truncate record tables. Never point them at real data.

## Regenerate the API

```bash
make generate
```

The script installs pinned `protoc-gen-go` / `protoc-gen-go-grpc` versions and
generates the record stubs.

## Docker

```bash
make docker-build
```

The image contains the server and migration binaries. Run migrations before
starting the server:

```bash
docker run --rm --entrypoint /usr/local/bin/record-migrate \
  -e DATABASE_URL='postgres://record:record@host.docker.internal:5436/record?sslmode=disable' \
  record:<version> up
```

## Security

- `DATABASE_URL` is required and never logged.
- The service does not implement TLS or mTLS in v1. Deploy it on a trusted
  network (inside the Compose network or behind a service mesh).
- See [docs/security.md](docs/security.md) before exposing it outside the
  Compose network.

## Out of scope for v1

- Soft delete / archive / restore
- Cursor pagination (offset/limit only)
- Batch create/update
- `reference` field type
- Full audit log ownership (events emitted; audit-service consumes later)
- Human-facing "hide sensitive fields from some users" permission

## Version

See `VERSION`.

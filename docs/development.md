# Development — Record Service

## Local Setup

Start the dedicated Postgres container (host port `5436`):

```bash
docker compose up -d record-postgres
```

Apply migrations:

```bash
export DATABASE_URL='postgres://record:record@localhost:5436/record?sslmode=disable'
go run ./cmd/migrate up
```

Start the server:

```bash
go run ./cmd/server
```

gRPC listens on port `50055` by default.

### With Infisical (recommended)

```bash
infisical login
infisical init     # first time only; select jiffycrm
infisical secrets-manager run --env=dev -- make migrate
infisical secrets-manager run --env=dev -- make run
```

## Running Tests

```bash
make test
```

Unit tests run without Docker. Store integration tests use
`testcontainers-go` with `postgres:16-alpine` and skip automatically when
Docker is unavailable.

To run integration tests against an existing disposable database:

```bash
TEST_DATABASE_URL='postgres://user:pass@host:5432/disposable?sslmode=disable' \
  go test ./internal/store -v
```

Warning: the tests truncate record tables. Never point them at real data.

## Regenerating the API

```bash
make generate
```

This installs pinned `protoc-gen-go` / `protoc-gen-go-grpc` and regenerates
`api/record/v1/` from `api/proto/record/v1/record.proto`.

## Project Layout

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
internal/migrate/                  Migration runner
migrations/                        Schema files
docs/                              Complete service documentation
scripts/generate.sh                Proto generation script
```

## Configuration

| Variable | Required | Default | Notes |
|----------|----------|---------|-------|
| `DATABASE_URL` | yes | - | Dedicated `record` database |
| `MEMBERSHIP_ADDR` | no | `localhost:50052` | membership gRPC address |
| `ENTITY_ADDR` | no | `localhost:50054` | entity gRPC address |
| `GRPC_PORT` | no | `50055` | gRPC listen port |
| `LOG_LEVEL` | no | `info` | `debug`, `info`, `warn`, `error` |
| `MIGRATIONS_DIR` | no | `migrations` | Path to migration SQL files |

## Adding a Filter Operator

1. Add the operator to `allowedOpsFor()` in `internal/service/filter.go` for the
   relevant field types.
2. Add the SQL mapping in `sqlOperator()`.
3. Add a test case in `internal/service/filter_test.go`.
4. Run `go test ./internal/service/...`.

## Conventions

- Follow the `entity` and `membership` service structure exactly.
- Store interface first; pgx is one implementation.
- `PermissionChecker` and `EntityClient` interfaces are injected for testability.
- All SQL is parameterized. Never concatenate user input into SQL.
- `organization_id` is on every query. RLS is the safety net, not the primary
  enforcement.
- Errors are mapped from store errors to gRPC codes via `mapStoreError`.

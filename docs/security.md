# Security — Record Service

## Tenant Isolation (Highest Priority)

1. **Application layer (primary)**  
   Every query and mutation includes `organization_id = $1`. It is impossible to
   construct a store query without an organization ID.

2. **Permission check**  
   Before any read/write, `membership.CheckPermission` is called with the
   caller's `x-user-id` and the appropriate `record.*` code:
   `record.create`, `record.read`, `record.update`, `record.delete`.

3. **Row Level Security (RLS) — safety net**  
   `SET LOCAL app.current_organization_id` (via `set_config(..., true)`) is set
   at the start of every transaction. RLS policy:
   ```sql
   CREATE POLICY records_org_isolation ON records
       USING (organization_id = current_setting('app.current_organization_id')::uuid);
   ```
   This catches application-layer mistakes (missing `organization_id` filter).

4. **No cross-tenant joins.** Ever.

## Sensitivity (Agents Only)

Sensitivity is **not** a human permission.

- Field definitions from entity-service carry `is_sensitive`.
- When `strip_sensitive = true` is set on the request (agent gateway sets this):
  - Every field marked `is_sensitive` is stripped from the returned `data`.
- When the caller is a normal human user (`strip_sensitive` false/unset):
  - Full `data` is returned (subject to normal record permissions).

There is no `record.sensitive.view` permission in v1. Detection is explicit via
the `strip_sensitive` boolean on each request.

## Identity & Ownership

- Only opaque `internal_id` values (from identity-link via `x-user-id`).
- `creator_id` is set automatically from `x-user-id` and is immutable.
- `owner_id` defaults to the creator and can be changed by authorized users.

## Encryption

| Layer | Mechanism |
|-------|-----------|
| In transit | gRPC over TLS (required outside local dev). Later mTLS between services. |
| At rest | PostgreSQL transparent data encryption / encrypted volumes in production. |
| Secrets | All credentials loaded only from Infisical. Never committed. |
| Application-level field encryption | Not required for v1. |

## Secrets

- `DATABASE_URL` is required and never logged.
- The service does not implement TLS/mTLS in v1. Deploy on a trusted network.

## Threats Considered

| Threat | Mitigation |
|--------|------------|
| Cross-tenant read/write | `organization_id` filter + RLS + `set_config` per transaction |
| Unauthorized record access | Permission check via membership before every read/write |
| Agent receives sensitive fields | `strip_sensitive` stripping on read |
| SQL injection via filters/sort | Whitelist of fields/operators; always parameterized |
| Sensitive data in logs | Structured logging never emits full `data` payloads |

---
sidebar_position: 1
---

# HTTP API Surface & Idempotency

Linear ERP exposes its entire workspace surface under `/api/v1/*` and operator console endpoints under `/api/platform/*`.

## Core Request Patterns

| Endpoint Pattern | Purpose | Notes |
| --- | --- | --- |
| `GET /api/v1/bootstrap/context` | Initial shell state | Returns authenticated user, effective roles, permissions, hidden/read-only fields, companies, and enabled apps. |
| `GET / POST /api/v1/entities/{entity}` | List / Create records | Enforces allowlisted fields, custom fields, record hooks, and rule hooks. |
| `POST /api/v1/entities/{entity}/filter` | Filtered & sorted query | Enforces `filter_fields` and `sort_fields` allowlists from `openapi-metadata.json`. |
| `GET / PATCH / DELETE /api/v1/entities/{entity}/{id}` | Read / Update / Delete record | Updates honor `__if_updated_at` optimistic concurrency (`412 Precondition Failed`). |
| `POST /api/v1/functions/{name}` | Execute business command | Runs one of 639 registered typed commands (`246` read-only, `393` mutating). |
| `POST /api/v1/files` | Upload files | Stores uploads up to `FILE_UPLOAD_MAX_MB` (`50` MB default). |
| `GET /api/v1/ws` & `POST /api/v1/ws/ticket` | WebSocket live updates | Exchanges short-lived ticket (`ws_tickets` or Redis) for realtime updates across instances. |

## Headers & Authentication

- **Browser Sessions (Embedded)**: Uses the LinearBits session cookie (`credentials: 'include'`) plus `X-Tenant-ID` and `X-Company-ID`.
- **Programmatic API Keys**: Send `Authorization: Bearer <key>` or `X-API-Key: <key>` alongside `X-API-Version: v1`.
- **Idempotency (`Idempotency-Key`)**: Send a unique `Idempotency-Key` header on mutations. Responses are retained for 24 hours in Redis (or `http_idempotency_keys` in PostgreSQL) so retries never double-post payments, sales, or journals.
- **Error Envelope**: Uses RFC 7807 `Problem` JSON (`shared/httputil`). Rule refusals include `error.details.rule` and `error.details.rule_title`.

## Reference Artifacts in `backend/docs/`

- `backend/docs/swagger/swagger.json`: Full OpenAPI specification (served at `/docs` and `/openapi.json` when `ERP_API_DOCS_ENABLED=true` or `API_DOCS_ENABLED=true`).
- `backend/docs/routes.json`: Complete HTTP router dump (`381` registered endpoints).
- `backend/docs/openapi-metadata.json`: Entities, filter/sort allowlists, read-only sets, function schemas, and plugin route prefixes.
- `backend/docs/entity-schemas.json`: Field names, types, formats, and reference targets for all 200 entities.

---
sidebar_position: 3
---

# Tenancy, Row-Level Security & Database Roles

Every ERP customer workspace is a **tenant** containing one or more **companies**, each keeping independent books inside the unified `erp` PostgreSQL schema (`search_path = erp, public`).

## Three Layers of Tenant Isolation

1. **Membership & Company Access**: Requests carry `X-Tenant-ID` and `X-Company-ID` headers validated against `workspace_members` and company-scoped role assignments.
2. **RBAC & Data Scope**: `authcore` evaluates up to 10 roles, field permissions, branch scope (`locations`), and `own` ownership rules before executing queries or functions.
3. **PostgreSQL Row-Level Security (`tenant_isolation`)**: Forced RLS checks `tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid` via `RLSPool` so queries missing a `WHERE` filter or tenant header fail closed with zero rows.

## Database Roles

| Env Var | PostgreSQL Attributes | Purpose |
| --- | --- | --- |
| `DATABASE_URL` | `NOSUPERUSER NOBYPASSRLS` | All tenant-scoped HTTP requests. |
| `OWNER_DATABASE_URL` | Table owner (`SUPERUSER` or `BYPASSRLS`) | Schema migrations (`cmd/migrate`), seeds, and backups. |
| `RLS_BYPASS_DATABASE_URL` | `LOGIN NOSUPERUSER BYPASSRLS` | Cross-tenant background jobs, platform console, and `tenant.BypassContext` (audited by `rls_bypass_test.go`). |

## Multi-Instance Cluster Sync

Multiple API replicas auto-coordinate via PostgreSQL `LISTEN`/`NOTIFY` (or Redis when `REDIS_URL` is set), invalidating permissions, tax caches, suspended tenants, and open sessions across nodes immediately. Note that `DATABASE_URL` must connect directly or through a **session pooler** (transaction poolers drop `LISTEN` notifications).

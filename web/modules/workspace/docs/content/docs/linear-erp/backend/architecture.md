---
sidebar_position: 2
---

# Backend Architecture

The Linear ERP backend is a modular monolith written in Go (`github.com/LinearBits/linear-erp`). One process holds all **56** domain modules and shared platform packages, and automated architecture gates (`make backend-arch`) enforce strict package boundaries, SQL table ownership, and privacy coverage.

## Technology Stack

- **Language**: Go (module `github.com/LinearBits/linear-erp`) with vendored Rust [Zen](https://github.com/gorules/zen) engine (`backend/bin/zen-go`) for decision tables and trees.
- **Database**: PostgreSQL 18 inside the unified `erp` schema (`search_path = erp, public`), with forced row-level security (`tenant_isolation` policy) on tenant-scoped tables.
- **HTTP & Realtime**: JSON over HTTP (`shared/httputil` RFC 7807 `Problem` errors, `Idempotency-Key` support), plus WebSockets (`/api/v1/ws`) and Redis or PostgreSQL `LISTEN`/`NOTIFY` for multi-instance sync.
- **Host Integration**: Blank-imported into `linear-bits` with `-tags erp_embedded` via `shared/erpcontract` (`erp.Open` + `ReconcileSuiteSchemas`); imports only `github.com/LinearBits/linear-bits/shared/*`.

## Package Layer Graph

Packages under `backend/internal/` form a strict directed acyclic graph enforced by `internal/quality/architecture_test.go`. A layer may import only layers to its left:

```text
leaf (internal/pkg, internal/suites)
  -> platform core (logging, config, db, plugincaps, pluginkit)
    -> domain (internal/domain/events)
      -> platform services (authcore, entitlements, rulehooks, personaldata, ...)
        -> adapters (http handlers, repositories, outbox, seeder)
          -> modules (internal/modules/*)
            -> app (internal/platform/app composition root)
              -> suites (internal/suites/*)
                -> entry (erp/, cmd/, tools/)
```

## The Modules Directory

All business domains live in `backend/internal/modules/` across **56 plugin modules** (plus the generated [All Imports](./modules/allimports.md) package) grouped into **eight suites**: `kernel`, `commerce`, `supply`, `finance`, `people`, `crmops`, `analytics`, and `automation`.

Each module publishes a `pluginkit.Manifest` (either directly via `pluginkit.New("<id>")` or via `entityplugin.BuildPromotedManifest(types.PluginSpec())`) declaring:

- **Identity & Mount**: Module ID, title, description, catalog status, `Core()` vs `MountAtRoot()` vs `/api/v1/plugins/<id>`.
- **Capabilities (`plugincaps`)**: `Provides` (interfaces exported to other modules), `Requires` (mandatory intra-suite or kernel dependencies), and `Uses` (optional cross-suite ports that degrade cleanly when the provider app is turned off for a tenant).
- **Entities & Lifecycles**: Table names, isolation flags (`FlagStandardIsolation`, `FlagTenantScoped`, `FlagArchivable`, `FlagSoftDeletable`, `FlagVoidable`, `FlagGlobal`), filter/sort allowlists, restricted fields, required fields, read-only markers, allowed status values, and allowed state transitions.
- **Functions & Routes**: Business command names (`POST /api/v1/functions/<name>`) and custom HTTP handler prefixes.
- **Permissions, Events & Privacy**: `PermSet` / `Perm` resource-action pairs, `Publishes` / `Subscribes` domain events, `Extends` record hooks, `PersonalData` erasure/export plans, and `CustomerRecords` merge declarations.

Modules **never import one another**. Cross-module reads and writes go through capability interfaces resolved per request from `plugincaps`, record hooks (`extensions`), or the transactional event outbox (`events`).

## Record Extensions & Business Rules

1. **Record Extensions (`internal/platform/extensions`)**: A module can declare `.Extends("<entity>", extensions.Before, extensions.After)` in its manifest to validate (`before`, inside the transaction with a 5s timeout) or react (`after`, post-commit) when another module writes a record.
2. **Company Business Rules (`internal/platform/rulehooks` & `workflow`)**: Before generic CRUD writes (`record.<type>.<moment>`) and before registered function actions (`action.<function>`), the platform evaluates any active decision table or tree published for that hook. Refusals return HTTP `422` naming the rule and roll back the transaction.
3. **Domain Events & Outbox (`internal/domain/events`)**: State changes enqueue `events.Event` rows into `event_outbox` inside the same database transaction. An outbox poller drains them onto the bus, retries failed subscribers with backoff, and moves exhausted deliveries to `event_outbox_dead` (inspectable via `cmd/outbox-dlq` or `/admin/erp`).

## Background Work, Tenancy & Privacy

- **Background Work (Goroutines & Scheduled Jobs)**: Go goroutines handle asynchronous work that must not block HTTP requests—including event outbox draining, scheduled cron jobs, and outbound webhook deliveries. Daily and periodic jobs (depreciation, exchange rates, subscription renewals, recurring invoices, stock valuation, domain monitors, backup checks, audit retention, erasure) record execution state in `job_runs` with catch-up on startup and exponential backoff (`5m`, `15m`, `60m`). `JOBS_ON_HOLD` pauses named jobs until triggered manually.
- **Row-Level Security**: `RLSPool` binds `app.tenant_id` per statement/transaction on `DATABASE_URL` (`NOSUPERUSER NOBYPASSRLS`), while cross-tenant platform tasks explicitly use `tenant.BypassContext` over `RLS_BYPASS_DATABASE_URL`.
- **Privacy & Customer Merge**: `TestPersonalData_InEveryTable` verifies every table referencing a customer, employee, or user declares a `PersonalData` rule, and `redact_erased_person` scrubs audit logs and entity revisions once an erasure request completes.

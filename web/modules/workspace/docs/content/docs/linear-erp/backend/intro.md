---
sidebar_position: 1
---

# Backend Documentation

The Linear ERP backend is a Go modular monolith (`github.com/LinearBits/linear-erp`) that compiles directly into the LinearBits API server when built with `-tags erp_embedded` (and also runs standalone via `backend/cmd/server` and `backend/cmd/migrate`). When embedded, it shares the host's HTTP origin, session cookie, and PostgreSQL database, so there is no separate ERP backend service required in production.

## Overview

The backend is organized into **56 domain plugin modules** (plus the generated `allimports` registration package) partitioned across **eight composable suites** inside the unified `erp` PostgreSQL schema:

| Suite | ID | Modules | Responsibility |
| --- | --- | --- | --- |
| Platform Kernel | `kernel` | 8 | Auth, API keys, attachments, billing, invitations, observability, platform admin, system |
| Commerce & POS | `commerce` | 10 | B2B wholesale, catalog, gift cards, loyalty, POS, POS sessions, promotions, returns, RMA, sales |
| Supply Chain & Inventory | `supply` | 5 | Demand forecasting, inventory, purchasing, receiving, vendors |
| Finance & Accounting | `finance` | 4 | Fixed assets, budgeting, finance (GL/AR/AP/bank/e-invoice), tax engine |
| People & HR | `people` | 10 | Benefits, commissions, HR, payroll, performance, recruitment, scheduling, timesheets, tips, training |
| CRM & Service Operations | `crmops` | 11 | Bookings, collaboration, customers, events, knowledge, memberships, reservations, subscriptions, support, ticketing, tickets |
| Analytics & Reporting | `analytics` | 3 | Dashboard, data import/export, reports |
| Automation & AI | `automation` | 5 | AI assistant, edge functions, document templates, webhooks, workflow automation |

## How the HTTP API is mounted

Once opened through `shared/erpcontract`, the runtime mounts:

- **Generic Entity CRUD & Filtering (`/api/v1/entities/<Entity>`)**: Serves 200 declared entities with tenant/company isolation, allowlisted filtering and sorting, field-level RBAC stripping, optimistic concurrency (`__if_updated_at`), record hooks, and business rule hooks.
- **Business Functions (`/api/v1/functions/<name>`)**: Executes 639 typed domain commands (246 read-only, 393 mutating) such as `postJournal`, `processSaleTransaction`, `receivePurchaseOrder`, or `approvePayrollRun`.
- **Module & Public Routes**: Kernel routes and `MountAtRoot` modules mount at `/api/v1/<prefix>`; other module routes mount under `/api/v1/plugins/<module>/...`; unauthenticated customer, POS device, and webhook routes mount under `/api/v1/public/...`.
- **Bootstrap & Live Updates**: `GET /api/v1/bootstrap/context` returns the member's resolved role, permissions, accessible companies, and enabled apps; `GET /api/v1/ws` provides live WebSocket sync.

## Where to read next

- Read [Backend Architecture](./architecture.md) for package layers, capability ports, record hooks, business rules, RLS tenancy, and background jobs.
- Browse every module under **Modules** in the sidebar, starting from [Auth](./modules/auth.md), [System](./modules/system.md), [Sales](./modules/sales.md), [Finance](./modules/finance.md), [Inventory](./modules/inventory.md), and [Workflow](./modules/workflow.md).
- Read [HTTP API Surface & Idempotency](../../api-reference/http-api-surface.md) and [Entities & Schema Reference](../../api-reference/entities-by-suite.md) for wire contracts.

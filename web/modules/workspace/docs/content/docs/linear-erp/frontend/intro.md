---
sidebar_position: 1
---

# Frontend Documentation

The Linear ERP frontend is a React 19 and TypeScript application hosted inside the LinearBits web app (`../linear-bits/web`). There is no separate frontend build or deploy artifact: Vite mounts `@erp`, `@erp-platform`, `@linearbits/erp-shared`, the add-on packages, and all **45 ERP web modules** under `/erp/*`, sharing the host's origin, session cookie, design tokens (`@linearbits/design`), and React Flow runtime.

## What lives in the frontend

- **Shell & UI Kit (`web/apps/erp`, alias `@erp`)**: Workspace gate, navigation sidebar, app launcher, global search integration, `ErpPage`, `PageKit`, `EntityTablePage`, `EntityForm`, `DataTable`, `SplitView`, and `ViewOptions`.
- **Operator Console & API Client (`web/erpPlatform`, alias `@erp-platform`)**: The single ERP HTTP client (entity CRUD, filter queries, function calls, idempotency keys, bootstrap context), session/company scope store, `useErpResource` cache, and the platform operator console mounted at `/admin/erp`.
- **Business Modules (`web/modules/<domain>/<id>`)**: **45** self-contained modules grouped across the eight suites (`kernel`, `commerce`, `supply`, `finance`, `people`, `crm-ops`, `analytics`, `automation`) and auto-discovered by `shell/moduleRegistry.ts`.
- **Shared Contracts (`packages/erp-shared`, alias `@linearbits/erp-shared`)**: Permission action aliases, resource aliases, and seeded route tables kept in lockstep with `backend/internal/platform/authcore/rbac_catalog.generated.go`.

## Where to read next

- Read [Frontend Architecture](./architecture.md) for the strict layer DAG, module isolation rules, and `VITE_ERP_SUITES` suite chunking.
- Read [Shell, PageKit & Design System](./shell-and-kit.md) for layout primitives, density/width preferences, and neutral/blue/green/yellow palette semantics.
- Read [Sessions, Workspaces & RBAC](./sessions-and-rbac.md) for how LinearBits auth maps into workspace/company headers, role permissions, and field hiding.
- Browse [Frontend Modules & Imported Apps](./modules-catalog.md) for all 45 modules and their routes.

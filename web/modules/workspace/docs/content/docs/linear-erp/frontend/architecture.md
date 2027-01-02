---
sidebar_position: 2
---

# Frontend Architecture

The ERP frontend uses strict downward layering and module isolation verified by `make web-arch` (`scripts/check-arch.mjs` and `@linearbits/arch-tools`), ensuring zero circular imports, zero cross-module coupling, and clean bundle splitting per suite.

## Technology Stack

- **Framework & Language**: React 19 + TypeScript (strict), bundled by Vite inside `../linear-bits/web`.
- **UI & Design**: `@linearbits/design` tokens and primitives + `@linearbits/sdk/ui` + Tailwind CSS + Lucide icons.
- **State & Caching**: TanStack Query-backed `useErpResource` cache (`erpPlatform/api/useErpResource.ts`) + URL-driven query/hash state (`useQueryParam`, `useQueryText`) + cloud-synced preferences (`useErpPrefs`, `useScreenPref`).
- **Diagrams & Canvases**: `@xyflow/react` shared with Learn for the Workflow Designer, Logic Studio, and interactive `LogicFlowDialog`.

## Project Structure & Import Layers

Inside `web/apps/erp/`, dependencies strictly flow in one direction from left to right:

```text
erpPaths.ts -> platform/ -> kit/ -> hooks/ -> components/ -> shell/ -> ErpApp.tsx
```

| Directory | Alias | Responsibility | Isolation rule |
| --- | --- | --- | --- |
| `web/apps/erp/` | `@erp` | Shell, routing, PageKit, entity tables/forms, hooks | May not directly import any module under `web/modules/` (only `ErpWorkspaceShell.tsx` and `ErpRoutes.tsx` import `moduleRegistry.ts`). |
| `web/erpPlatform/` | `@erp-platform` | API client, session store, operator console (`/admin/erp`) | May not import `@erp/shell/` or `web/modules/`. |
| `web/modules/<domain>/<id>/` | none | Self-contained domain manifest (`module.ts`) + lazy `pages/` | Never imports another module, `@erp/shell/`, or leaves its folder via relative imports. |
| `packages/erp-shared/` | `@linearbits/erp-shared` | RBAC aliases and route map mirrored from Go | Checked against Go catalog by `permissions.test.ts`. |

Host imports from `linear-bits` are restricted to `@/lib`, `@/platform`, `@/design`, and `@/shell/<slice>`, plus `@linearbits/design`, `@linearbits/shared`, and `@linearbits/sdk`.

## Module Manifests & Suite Chunking

Every frontend module exports `defineModule(...)` from `web/modules/<domain>/<id>/module.ts`:

- **Menu Generation (`make menu`)**: Writes lightweight metadata into `web/apps/erp/shell/menu/<suite>.generated.ts` so the sidebar, 9-dots launcher, and `⌘K` palette never pull full entity schemas or page chunks into non-ERP routes.
- **Suite Selection (`VITE_ERP_SUITES`)**: The Vite plugin `viteErpSuites.mts` strips unrequested suites at bundle time (always retaining `kernel`) and splits output into `erp-core` plus `erp-suite-<suite>` chunks.
- **OSS Stubs**: When `../linear-erp` is absent from a host checkout, `siblingSuites.mjs` falls back to `web/src/lib/erpPlatform/unavailableErp/`. Setting `LINEARBITS_REQUIRE_ERP_SOURCE=1` makes a missing checkout fail the build.

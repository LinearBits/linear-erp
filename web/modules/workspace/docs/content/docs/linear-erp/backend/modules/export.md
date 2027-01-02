---
sidebar_position: 1
---

# Data Import and Export Module

Documentation for the `export` backend module in **linear-erp** (Analytics & Reporting suite).

## Overview

The `export` module handles on-demand bulk exports (CSV/JSON) and resilient, server-side multi-step data imports with dry-run validation and 30-day undo.

### Import Pipeline & 30-Day Undo

1. **Staging (`createImport`, `addImportRows`)**: Persists uploaded spreadsheet rows into `import_rows` so browser refreshes or disconnects never interrupt an import.
2. **Dry-Run Precheck (`checkImport`)**: Simulates batches of 100 rows inside rolled-back database savepoints against live records, reporting exact creates, updates, and validation rejections.
3. **Background Execution (`startImport` & `file-imports` job)**: Imports 50 rows per transaction using the initiating user's live RBAC permissions, entity hooks, and business rule hooks (tagged with `rulehooks.WithVia`).
4. **Undo (`undoImport`)**: Reverts imported additions and restores previous field values for up to 30 days (`import_history`), archiving records that cannot be hard-deleted while reporting any rows modified since import.

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `export` |
| **Suite** | Analytics & Reporting (`analytics`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `core` |
| **Workspace Policy** | Optional (enabled by default on new workspaces; toggleable in Settings → Apps) |
| **HTTP Mount** | Root (`/api/v1`) · custom prefix `/export` |
| **Frontend Module(s)** | None (backend/service or surfaced via parent module) |
| **Source Directory** | `backend/internal/modules/export` |

## Entities & Lifecycles

| Entity | Table | Mode | Fields | Statuses (Default) | Filter Fields | Sort Fields |
| --- | --- | --- | --- | --- | --- | --- |
| `importhistory` | `import_histories` | Read / Write | 46 | `draft`, `pending`, `in_progress`, `completed`, `partial`, `failed`, `cancelled`, `rolling_back`, `rolled_back` (default: `pending`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at`, `import_date`, `completed_at` |

## Business Functions

Invoked via `POST /api/v1/functions/<name>`:

| Function | Access | Accepted Input Fields |
| --- | --- | --- |
| `addImportRows` | Mutating | `id`, `rows` |
| `cancelImport` | Mutating | `id` |
| `checkImport` | Mutating | `id` |
| `createImport` | Mutating | `entity`, `entity_label`, `file_name`, `match_field`, `on_match`, `request_key`, `total_rows` |
| `getImport` | Read-only | `id` |
| `startImport` | Mutating | `id` |
| `undoImport` | Mutating | `id` |

## HTTP Endpoints

| Method | Path | Access |
| --- | --- | --- |
| `POST` | `/api/v1/export/` | Authenticated (`workspace / platform`) |

## Permissions & Business Rules

- **Declared Permissions**: Enforces entity/function permissions from its owning resource definitions or platform admin/authenticated checks.
- **Workflow Business Rules**: Supports standard `record.<entity>.<moment>` and `action.<function>` rule hooks.

## Capabilities, Events & Tables

- **Provides**: None
- **Requires**: `CapAuthorization`
- **Uses (Optional)**: None
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: None
- **Subscribes Events**: None
- **Owned Tables (`erp.*`)**: `import_file_metrics`, `import_histories`, `import_rejections`, `import_rows`
- **Personal Data (`PersonalData`) Tables**: `import_rows`

---
sidebar_position: 1
---

# Edge Functions Module

Documentation for the `edge_functions` backend module in **linear-erp** (Automation & AI suite).

## Overview

The `edge_functions` module lets workspaces write, publish, and invoke sandboxed JavaScript functions inside the ERP automation layer.

### Sandboxed Execution & Workflow Integration

- **Functions (`ServerlessFunction`)**: Stores script source, active/published status, and execution configuration. Only published (`active = true`) functions execute in production (`InvokeFunction`), wrapping optional `handle(json)` entry points and recording the SHA-256 `scriptSha256` hash on every run for auditability.
- **Live Sync & Workflow Nodes**: Scripts are invoked directly (`invokeEdgeFunction`) or via the `edge-function` node in `workflow` (which may preview drafts during workflow test runs while pinning published workflows to active scripts). Writes broadcast live invalidations over `changenotify`.

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `edge_functions` |
| **Suite** | Automation & AI (`automation`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `core` |
| **Workspace Policy** | Optional (enabled by default on new workspaces; toggleable in Settings → Apps) |
| **HTTP Mount** | Root (`/api/v1`) |
| **Frontend Module(s)** | Edge functions (`/erp/edge-functions`) |
| **Source Directory** | `backend/internal/modules/edge_functions` |

## Entities & Lifecycles

| Entity | Table | Mode | Fields | Statuses (Default) | Filter Fields | Sort Fields |
| --- | --- | --- | --- | --- | --- | --- |
| `ServerlessFunction` | `serverless_functions` | Read / Write | 10 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `active` | `id`, `name`, `created_at`, `updated_at` |

## Business Functions

Invoked via `POST /api/v1/functions/<name>`:

| Function | Access | Accepted Input Fields |
| --- | --- | --- |
| `edgeFunctionsInvoke` | Mutating | — |

## HTTP Endpoints

Uses the platform generic `/api/v1/entities/*` and `/api/v1/functions/*` routes (plus `/api/v1/plugins/edge_functions/status` when mounted as a plugin).

## Permissions & Business Rules

- **Declared Permissions**: `serverlessfunction` (create, read, update, delete, list, execute, manage, approve)
- **Workflow Business Rules**: Supports standard `record.<entity>.<moment>` and `action.<function>` rule hooks.

## Capabilities, Events & Tables

- **Provides**: None
- **Requires**: None
- **Uses (Optional)**: None
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: None
- **Subscribes Events**: None
- **Owned Tables (`erp.*`)**: `serverless_functions`
- **Personal Data (`PersonalData`) Tables**: None declared

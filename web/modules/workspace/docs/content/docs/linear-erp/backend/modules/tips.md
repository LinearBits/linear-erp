---
sidebar_position: 1
---

# Tip Management Module

Documentation for the `tips` backend module in **linear-erp** (People & HR suite).

## Overview

The `tips` module records tips collected on sales and manages manager approvals and employee tip payouts.

### Tip Guardrails & Payouts

- **Tip Entries (`TipEntry`)**: Captures gratuities linked to sales and assigned to staff members.
- **Policy & Settlement (`tips.guard_policy`, `payoutTips`)**: Evaluates `tips.guard_policy` whenever tips are recorded or paid out to decide which amounts proceed automatically and which require manager approval.

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `tips` |
| **Suite** | People & HR (`people`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `promoted-entity` |
| **Workspace Policy** | Optional (enabled by default on new workspaces; toggleable in Settings → Apps) |
| **HTTP Mount** | Plugin prefix (`/api/v1/plugins/tips`) |
| **Frontend Module(s)** | Tips (`/erp/tips`) |
| **Source Directory** | `backend/internal/modules/tips` |

## Entities & Lifecycles

| Entity | Table | Mode | Fields | Statuses (Default) | Filter Fields | Sort Fields |
| --- | --- | --- | --- | --- | --- | --- |
| `TipEntry` | `tip_entries` | Read-only | 29 | `unpaid`, `paid`, `voided` (default: `unpaid`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `employee_id`, `tip_date`, `voided` | `id`, `name`, `created_at`, `updated_at` |

## Business Functions

Invoked via `POST /api/v1/functions/<name>`:

| Function | Access | Accepted Input Fields |
| --- | --- | --- |
| `payoutTips` | Mutating | `employee_id`, `idempotency_key`, `method`, `notes`, `register_id`, `session_id`, `up_to` |

## HTTP Endpoints

| Method | Path | Access |
| --- | --- | --- |
| `GET` | `/api/v1/plugins/tips/status` | Authenticated (`workspace / platform`) |

## Permissions & Business Rules

- **Declared Permissions**: `tipentry` (view, create, edit, delete)
- **Workflow Business Rules (`logic/catalog`)**:
  - `tips.guard_policy` (**Tips guard & payout policy**) — Which tips are taken at checkout and paid out to employees, and which need a manager. The built-in version is an example: only your own holds a tip back or asks for a manager.

## Capabilities, Events & Tables

- **Provides**: None
- **Requires**: `CapAuthorization`
- **Uses (Optional)**: `CapFinancePost`, `CapPOSSessionOps`
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: None
- **Subscribes Events**: None
- **Owned Tables (`erp.*`)**: `tip_entries`
- **Personal Data (`PersonalData`) Tables**: `tip_entries`

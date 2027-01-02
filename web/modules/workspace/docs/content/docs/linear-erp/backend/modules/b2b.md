---
sidebar_position: 1
---

# B2B Module

Documentation for the `b2b` backend module in **linear-erp** (Commerce & POS suite).

## Overview

The `b2b` module manages wholesale trade tiers and negotiated customer supply contracts for business-to-business sales.

### Trade Tiers & Contracts

- **Wholesale Tiers (`B2BTier`)**: Defines trade discount percentages, minimum order thresholds, and tier eligibility across wholesale customer segments.
- **Customer Contracts (`B2BContract`)**: Captures negotiated effective date windows, contract terms, and pricing tiers per customer.
- **Overlap Guards & Lifecycle**: Generic writes strip lifecycle fields; `activateContract` verifies no other active contract for the same customer overlaps the date window before transitioning `draft -> active`, while `terminateContract` moves `active -> terminated` with a recorded reason. Contracts are archived rather than deleted (`FlagArchivable`).

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `b2b` |
| **Suite** | Commerce & POS (`commerce`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `promoted-entity` |
| **Workspace Policy** | Optional (enabled by default on new workspaces; toggleable in Settings → Apps) |
| **HTTP Mount** | Plugin prefix (`/api/v1/plugins/b2b`) |
| **Frontend Module(s)** | B2B (`/erp/b2b`) |
| **Source Directory** | `backend/internal/modules/b2b` |

## Entities & Lifecycles

| Entity | Table | Mode | Fields | Statuses (Default) | Filter Fields | Sort Fields |
| --- | --- | --- | --- | --- | --- | --- |
| `B2bContract` | `b2b_contracts` | Read / Write | 27 | `draft`, `active`, `terminated` (default: `draft`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `customer_id`, `tier_id`, `end_date` | `id`, `name`, `created_at`, `updated_at`, `end_date` |
| `B2bTier` | `b2b_tiers` | Read / Write | 21 | `active`, `inactive` (default: `active`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |

## Business Functions

Invoked via `POST /api/v1/functions/<name>`:

| Function | Access | Accepted Input Fields |
| --- | --- | --- |
| `activateContract` | Mutating | `id` |
| `terminateContract` | Mutating | `id`, `reason` |

## HTTP Endpoints

| Method | Path | Access |
| --- | --- | --- |
| `GET` | `/api/v1/plugins/b2b/status` | Authenticated (`workspace / platform`) |

## Permissions & Business Rules

- **Declared Permissions**: `b2bcontract` (view, create, edit, delete)
- **Workflow Business Rules**: Supports standard `record.<entity>.<moment>` and `action.<function>` rule hooks.

## Capabilities, Events & Tables

- **Provides**: None
- **Requires**: None
- **Uses (Optional)**: None
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: None
- **Subscribes Events**: None
- **Owned Tables (`erp.*`)**: `b2b_contracts`, `b2b_tiers`
- **Personal Data (`PersonalData`) Tables**: `b2b_contracts`

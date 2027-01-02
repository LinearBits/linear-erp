---
sidebar_position: 1
---

# Fixed Assets Module

Documentation for the `assets` backend module in **linear-erp** (Finance & Accounting suite).

## Overview

The `assets` module manages the fixed asset register (`FixedAsset` owned by `finance`), asset categories, depreciation schedules, monthly depreciation postings, acquisitions, and disposals.

### Lifecycle & Accounting

- **Categories & Schedules (`AssetCategory`, `DepreciationSchedule`)**: Defines useful life in months and depreciation parameters per category or individual asset. Schedules move `draft -> active -> posted`.
- **Acquisition & Disposal (`acquireAsset`, `disposeAsset`)**: Transitions an asset from `draft`/`pending` to `active` (also triggered when buying an asset on credit via a supplier bill) or `active` to `disposed`, posting the corresponding ledger entries through `CapFinancePost`.
- **Automated Monthly Depreciation (`depreciation-run` job & `runDepreciation`)**: Computes monthly depreciation charges (`ComputeMonthlyCharge`) and creates immutable `DepreciationEntry` records paired with balanced accounting journals (`postDepreciationEntry`).

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `assets` |
| **Suite** | Finance & Accounting (`finance`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `promoted-entity` |
| **Workspace Policy** | Optional (enabled by default on new workspaces; toggleable in Settings → Apps) |
| **HTTP Mount** | Plugin prefix (`/api/v1/plugins/assets`) |
| **Frontend Module(s)** | Fixed assets (`/erp/assets`) |
| **Source Directory** | `backend/internal/modules/assets` |

## Entities & Lifecycles

| Entity | Table | Mode | Fields | Statuses (Default) | Filter Fields | Sort Fields |
| --- | --- | --- | --- | --- | --- | --- |
| `AssetCategory` | `asset_categories` | Read / Write | 20 | `active`, `inactive`, `archived` (default: `active`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `DepreciationSchedule` | `depreciation_schedules` | Read / Write | 23 | `draft`, `active`, `posted` (default: `draft`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `asset_id` | `id`, `name`, `created_at`, `updated_at` |
| `DepreciationEntry` | `depreciation_entries` | Read-only | 23 | `posted` (default: `posted`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `asset_id`, `schedule_id`, `entry_date` | `id`, `name`, `created_at`, `updated_at`, `entry_date` |

## Business Functions

Invoked via `POST /api/v1/functions/<name>`:

| Function | Access | Accepted Input Fields |
| --- | --- | --- |
| `acquireAsset` | Mutating | `id`, `payment_method` |
| `disposeAsset` | Mutating | `disposal_date`, `id`, `proceeds`, `reason` |
| `activateDepreciationSchedule` | Mutating | `id` |
| `postDepreciationEntry` | Mutating | `id` |
| `runDepreciation` | Mutating | `period` |

## HTTP Endpoints

| Method | Path | Access |
| --- | --- | --- |
| `GET` | `/api/v1/plugins/assets/status` | Authenticated (`workspace / platform`) |

## Permissions & Business Rules

- **Declared Permissions**: `fixedasset` (view, create, edit, delete); `depreciationschedule` (view, create, edit, delete)
- **Workflow Business Rules**: Supports standard `record.<entity>.<moment>` and `action.<function>` rule hooks.

## Capabilities, Events & Tables

- **Provides**: None
- **Requires**: `CapFinancePost`
- **Uses (Optional)**: None
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: None
- **Subscribes Events**: None
- **Owned Tables (`erp.*`)**: `asset_categories`, `depreciation_entries`, `depreciation_schedules`
- **Personal Data (`PersonalData`) Tables**: None declared

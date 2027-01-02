---
sidebar_position: 1
---

# Budget Planning Module

Documentation for the `budgeting` backend module in **linear-erp** (Finance & Accounting suite).

## Overview

The `budgeting` module manages fiscal-year budget lines per GL account (`Budget` headers live in `finance`) and enforces budget checks against expenses and purchase orders.

### Budget Enforcement & Lifecycle

- **Budget Lines (`BudgetLine`)**: Allocates planned spend across accounts and periods under a parent `Budget`. Lines move `draft -> approved -> locked` (`approveBudget`, `approveBudgetLine`, `lockBudgetLine`, `closeBudget`) and refuse edits on archived parent budgets.
- **Real-Time Overage Checks (`CapBudgeting`)**: `CheckBudget` compares posted ledger spend plus open purchase order commitments (`purchasing` + `catalog`) against approved budget lines. When an expense or PO exceeds budget, `budgeting.overage_policy` decides whether to allow, warn, require budget-approver sign-off, or block.

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `budgeting` |
| **Suite** | Finance & Accounting (`finance`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `promoted-entity` |
| **Workspace Policy** | Optional (enabled by default on new workspaces; toggleable in Settings → Apps) |
| **HTTP Mount** | Plugin prefix (`/api/v1/plugins/budgeting`) |
| **Frontend Module(s)** | Budgeting (`/erp/budgeting`) |
| **Source Directory** | `backend/internal/modules/budgeting` |

## Entities & Lifecycles

| Entity | Table | Mode | Fields | Statuses (Default) | Filter Fields | Sort Fields |
| --- | --- | --- | --- | --- | --- | --- |
| `BudgetLine` | `budget_lines` | Read / Write | 23 | `draft`, `approved`, `locked` (default: `draft`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `budget_id`, `account_id` | `id`, `name`, `created_at`, `updated_at` |

## Business Functions

Invoked via `POST /api/v1/functions/<name>`:

| Function | Access | Accepted Input Fields |
| --- | --- | --- |
| `approveBudget` | Mutating | `id` |
| `closeBudget` | Mutating | `id` |
| `approveBudgetLine` | Mutating | `id` |
| `lockBudgetLine` | Mutating | `id` |

## HTTP Endpoints

Uses the platform generic `/api/v1/entities/*` and `/api/v1/functions/*` routes (plus `/api/v1/plugins/budgeting/status` when mounted as a plugin).

## Permissions & Business Rules

- **Declared Permissions**: `budgetline` (view, create, edit, delete); `budget` (view, create, edit, delete)
- **Workflow Business Rules (`logic/catalog`)**:
  - `budgeting.overage_policy` (**Budget overage policy**) — What happens to a purchase order, a supplier bill or an expense by how much of a budget it uses: it goes on, goes on with a warning, needs somebody who may approve budgets, or is refused. Payroll and journals count as spent, but are not held back.

## Capabilities, Events & Tables

- **Provides**: `CapBudgeting`
- **Requires**: None
- **Uses (Optional)**: `CapAuthorization`, `CapCatalogProductReads`, `CapPurchasingCommitments`
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: None
- **Subscribes Events**: None
- **Owned Tables (`erp.*`)**: `budget_lines`
- **Personal Data (`PersonalData`) Tables**: None declared

---
sidebar_position: 1
---

# Sales Commissions Module

Documentation for the `commissions` backend module in **linear-erp** (People & HR suite).

## Overview

The `commissions` module calculates, tracks, approves, pays out, and claws back salesperson commissions across till sales and invoices.

### Earning, Clawbacks & Payroll Integration

- **Commission Rules (`CommissionRule`)**: Configures commission rates by role, product/category, or sales channel and controls whether invoices earn commission on issue or full payment (`earn_on`). Opening invoices, till-generated invoices, and invoices without a salesperson earn nothing.
- **Entries & Clawbacks (`CommissionEntry`)**: Evaluates `commissions.calculate` on checkout sales and invoices, and `commissions.clawback_policy` on returns, credit notes, or voids (voiding unpaid entries or creating negative clawback entries for paid ones).
- **Accounting & Payouts**: Approval posts commission cost (`6050`) and liability (`2160`). Payouts settle either directly from cash/bank or—when HR enables `commission_with_payroll`—inside the employee's next payroll run (`commissions.payroll`), never both.

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `commissions` |
| **Suite** | People & HR (`people`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `promoted-entity` |
| **Workspace Policy** | Optional (enabled by default on new workspaces; toggleable in Settings → Apps) |
| **HTTP Mount** | Plugin prefix (`/api/v1/plugins/commissions`) |
| **Frontend Module(s)** | Commissions (`/erp/commissions`) |
| **Source Directory** | `backend/internal/modules/commissions` |

## Entities & Lifecycles

| Entity | Table | Mode | Fields | Statuses (Default) | Filter Fields | Sort Fields |
| --- | --- | --- | --- | --- | --- | --- |
| `CommissionRule` | `commission_rules` | Read / Write | 23 | `draft`, `active`, `inactive` (default: `draft`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `CommissionEntry` | `commission_entries` | Read / Write | 43 | `pending`, `approved`, `paid`, `voided` (default: `pending`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `employee_id`, `sale_id`, `invoice_id`, `commission_rule_id`, `payroll_item_id` | `id`, `name`, `created_at`, `updated_at` |

## Business Functions

Invoked via `POST /api/v1/functions/<name>`:

| Function | Access | Accepted Input Fields |
| --- | --- | --- |
| `calculateCommission` | Read-only | `employee_id`, `sale_id`, `sale_total`, `sales_channel` |
| `getCommissionPayout` | Read-only | — |
| `approveCommissionEntries` | Mutating | `id`, `ids`, `reason` |
| `markCommissionEntriesPaid` | Mutating | `id`, `ids`, `payment_method`, `reference`, `register_id`, `session_id` |
| `voidCommissionEntries` | Mutating | `id`, `ids`, `reason` |

## HTTP Endpoints

| Method | Path | Access |
| --- | --- | --- |
| `GET` | `/api/v1/plugins/commissions/status` | Authenticated (`workspace / platform`) |

## Permissions & Business Rules

- **Declared Permissions**: `commission_entries` (view, create, edit, delete)
- **Workflow Business Rules (`logic/catalog`)**:
  - `commissions.clawback_policy` (**Commission clawback policy**) — How much of a commission a return, a credit note, or a voided sale or invoice takes back, by what happened, its age, payout status and reason.
  - `commissions.calculate` (**Commission calculation**) — What a salesperson earns on a sale or an invoice. Your own version comes before your commission rules. The built-in one counts for sales while you have no commission rule, and for tiered commission rules.

## Capabilities, Events & Tables

- **Provides**: `CapCommissionPayroll`
- **Requires**: `CapAuthorization`
- **Uses (Optional)**: `CapFinancePost`, `CapPOSSessionOps`
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: None
- **Subscribes Events**: None
- **Owned Tables (`erp.*`)**: `commission_entries`, `commission_rules`
- **Personal Data (`PersonalData`) Tables**: `commission_entries`

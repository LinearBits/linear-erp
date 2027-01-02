---
sidebar_position: 1
---

# Loyalty Rewards Module

Documentation for the `loyalty` backend module in **linear-erp** (Commerce & POS suite).

## Overview

The `loyalty` module manages customer loyalty programs, points earn/redeem ledgers, tier evaluation, and redeemable rewards across POS and sales invoices.

### Points, Tiers & Record Extensions

- **Programs, Accounts & Rewards (`LoyaltyProgram`, `LoyaltyAccount`, `LoyaltyLedger`, `LoyaltyReward`)**: Tracks accrued, redeemed, and reversed points (`award`, `redeem`, `reverseSale`, `restoreReturnPoints`) and reward redemptions (`redeemReward`).
- **Business Rules**: Evaluates `loyalty.calculate` (points earned and tier assignment) and `loyalty.validate_redemption` (minimum balance and redemption rules) across checkout and invoicing.
- **Customer Record Hooks (`Extends customer Before/After`)**: Automatically mirrors points onto customer records, optionally awards welcome points to new customers, and blocks archiving customers with remaining loyalty balances.

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `loyalty` |
| **Suite** | Commerce & POS (`commerce`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `core` |
| **Workspace Policy** | Optional (enabled by default on new workspaces; toggleable in Settings → Apps) |
| **HTTP Mount** | Root (`/api/v1`) · custom prefix `/loyalty` |
| **Frontend Module(s)** | Loyalty (`/erp/loyalty`) |
| **Source Directory** | `backend/internal/modules/loyalty` |

## Entities & Lifecycles

| Entity | Table | Mode | Fields | Statuses (Default) | Filter Fields | Sort Fields |
| --- | --- | --- | --- | --- | --- | --- |
| `loyaltyaccount` | `loyalty_accounts` | Read / Write | 24 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at`, `total_points` |
| `loyaltyledger` | `loyalty_ledgers` | Read-only | 27 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `loyaltyreward` | `loyalty_rewards` | Read / Write | 20 | `available`, `redeemed`, `expired`, `cancelled` (default: `available`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `loyaltyprogram` | `loyalty_programs` | Read / Write | 19 | `draft`, `active`, `inactive` (default: `active`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `is_active` | `id`, `name`, `created_at`, `updated_at` |

## Business Functions

Invoked via `POST /api/v1/functions/<name>`:

| Function | Access | Accepted Input Fields |
| --- | --- | --- |
| `redeemReward` | Mutating | `customer_id`, `id` |
| `getLoyaltyPointsOutstanding` | Read-only | — |

## HTTP Endpoints

| Method | Path | Access |
| --- | --- | --- |
| `POST` | `/api/v1/loyalty/award` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/loyalty/points/{customerId}` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/loyalty/redeem` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/loyalty/take-back` | Authenticated (`workspace / platform`) |

## Permissions & Business Rules

- **Declared Permissions**: `loyalty_account` (create, read, update, delete, list, redeem); `loyalty_ledger` (create, read, update, delete, list); `loyaltyreward` (edit); `loyaltyaccount` (view); `loyaltyledger` (edit)
- **Workflow Business Rules (`logic/catalog`)**:
  - `loyalty.calculate` (**Loyalty points calculation**) — How many points a purchase earns, and the loyalty tier it puts the customer on: for every sale and every paid invoice. While this rule is off, the rate of your loyalty program and the usual multiplier of the tier decide.
  - `loyalty.validate_redemption` (**Loyalty redemption validation**) — Whether a customer may spend points, by how many, how many they have and their tier. Nobody spends more points than they have, whatever the rule says.

## Capabilities, Events & Tables

- **Provides**: `CapCustomerPoints`, `CapLoyaltyPoints`, `CapSalesLoyalty`
- **Requires**: `CapAuthorization`
- **Uses (Optional)**: `CapCustomerLoyaltyMirror`, `CapMembershipTiers`, `CapOrderDeposits`
- **Record Extensions (`Extends`)**: `customerEntity, extensions.Before, extensions.After`
- **Publishes Events**: None
- **Subscribes Events**: `customer.created`, `return.completed`, `sale.created`, `sale.voided`
- **Owned Tables (`erp.*`)**: `loyalty_accounts`, `loyalty_ledgers`, `loyalty_programs`, `loyalty_rewards`
- **Personal Data (`PersonalData`) Tables**: `loyalty_accounts`, `loyalty_ledgers`

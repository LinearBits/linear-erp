---
sidebar_position: 1
---

# Tax Engine Module

Documentation for the `tax` backend module in **linear-erp** (Finance & Accounting suite).

## Overview

The `tax` module manages tax zones, tax rules, historical rate snapshots, and line-item tax calculation across sales, purchases, and POS checkout.

### Zones, Historical Rates & Policy Overrides

- **Zones, Rules & Ledger Entries (`TaxZone`, `TaxRule`, `TaxEntry`)**: Each company maintains a default tax zone (protected from deletion while active or referenced) with rates scoped by product tax category, location, and channel.
- **Audit-Safe Rate History (`tax_rate_history`)**: Retains historical tax rates so offline POS sales or backdated documents calculate using the exact rate active at transaction time.
- **Rule Engine (`tax.determine_rate`)**: Allows companies to override tax rate selection by category, sales channel, or region while honoring tax-exempt customers and items.

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `tax` |
| **Suite** | Finance & Accounting (`finance`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `core` |
| **Workspace Policy** | Essential (always on; cannot be disabled) |
| **HTTP Mount** | Root (`/api/v1`) |
| **Frontend Module(s)** | Tax (`/erp/tax`) |
| **Source Directory** | `backend/internal/modules/tax` |

## Entities & Lifecycles

| Entity | Table | Mode | Fields | Statuses (Default) | Filter Fields | Sort Fields |
| --- | --- | --- | --- | --- | --- | --- |
| `TaxZone` | `tax_zones` | Read / Write | 23 | `active`, `inactive` (default: `active`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `TaxRule` | `tax_rules` | Read / Write | 25 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `is_active` | `id`, `name`, `created_at`, `updated_at` |
| `TaxEntry` | `tax_entries` | Read-only | 14 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |

## Business Functions

This module registers no generic `/api/v1/functions/*` commands.

## HTTP Endpoints

Uses the platform generic `/api/v1/entities/*` and `/api/v1/functions/*` routes (plus `/api/v1/plugins/tax/status` when mounted as a plugin).

## Permissions & Business Rules

- **Declared Permissions**: `tax_zone` (create, read, update, delete, list); `taxrule` (create, read, update, delete, list); `tax_entry` (read, list)
- **Workflow Business Rules (`logic/catalog`)**:
  - `tax.determine_rate` (**Tax determination policy**) — The tax rate of a product category, or none, by channel and place. An exempt customer or product stays untaxed, and a product keeps a tax rate of its own. The built-in version decides only where a workflow taxes a document.

## Capabilities, Events & Tables

- **Provides**: `CapTaxCalculation`, `CapTaxProvisioning`
- **Requires**: None
- **Uses (Optional)**: None
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: None
- **Subscribes Events**: `company.provisioned`
- **Owned Tables (`erp.*`)**: `tax_entries`, `tax_rate_history`, `tax_rules`, `tax_zones`
- **Personal Data (`PersonalData`) Tables**: None declared

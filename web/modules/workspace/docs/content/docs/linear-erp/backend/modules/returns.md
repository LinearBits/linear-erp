---
sidebar_position: 1
---

# Returns & Exchanges Module

Documentation for the `returns` backend module in **linear-erp** (Commerce & POS suite).

## Overview

The `returns` module processes immediate customer returns, refunds, and store-credit exchanges at the POS or against prior sales.

### Immediate Returns & RMA Settlement

- **Direct Return Processing (`processReturn`)**: Validates return eligibility and restocking fees against `pos.return.policy`, restores stocked items (including serial/batch tracking), reverses loyalty points/commissions proportionally, and issues cash/card/store-credit refunds.
- **RMA Handoff**: When an `rma` request for a POS sale is settled, `returns` executes the underlying return and refund (`CapReturnsProcess`) while `rma` records the final settlement numbers.

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `returns` |
| **Suite** | Commerce & POS (`commerce`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `promoted-entity` |
| **Workspace Policy** | Essential (always on; cannot be disabled) |
| **HTTP Mount** | Plugin prefix (`/api/v1/plugins/returns`) |
| **Frontend Module(s)** | Returns (`/erp/returns`) |
| **Source Directory** | `backend/internal/modules/returns` |

## Entities & Lifecycles

This module exposes no generic CRUD entities under `/api/v1/entities/*`; it operates through dedicated HTTP endpoints, functions, and capability ports.

## Business Functions

Invoked via `POST /api/v1/functions/<name>`:

| Function | Access | Accepted Input Fields |
| --- | --- | --- |
| `validateReturn` | Read-only | `approval_token`, `company_id`, `items`, `reason`, `restocking_fee_percent`, `return_window_days`, `sale_id`, `tenant_id` |
| `getReturnMetrics` | Read-only | `from` |

## HTTP Endpoints

| Method | Path | Access |
| --- | --- | --- |
| `GET` | `/api/v1/plugins/returns/status` | Authenticated (`workspace / platform`) |

## Permissions & Business Rules

- **Declared Permissions**: `return` (view, create, edit, delete)
- **Workflow Business Rules (`logic/catalog`)**:
  - `pos.return.policy` (**POS return policy**) — Whether goods of a sale may come back, and the restocking fee, by the age of the sale, the reason and the value. The return window and the fee of Settings → POS are what it goes by, and what counts when it cannot run or no row matches.

## Capabilities, Events & Tables

- **Provides**: `CapReturnsProcess`
- **Requires**: `CapAuthorization`, `CapSalesLookup`, `CapSalesPolicy`
- **Uses (Optional)**: None
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: None
- **Subscribes Events**: None
- **Owned Tables (`erp.*`)**: None
- **Personal Data (`PersonalData`) Tables**: None declared

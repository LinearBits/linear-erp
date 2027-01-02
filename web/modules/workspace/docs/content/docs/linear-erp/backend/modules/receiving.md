---
sidebar_position: 1
---

# Receiving & Putaway Module

Documentation for the `receiving` backend module in **linear-erp** (Supply Chain & Inventory suite).

## Overview

The `receiving` module records warehouse goods receipts against purchase orders (or standalone quick receipts), handles over/short delivery variances, returns goods to suppliers, and generates supplier bills.

### Putaway, Variances & Billing

- **Order & Quick Receiving (`receivePurchaseOrder`, `quickReceive`)**: Accepts pieces or supplier packs, resolves destination warehouses (order warehouse falling back to the company receiving default), and evaluates `receiving.variance_policy` when delivered quantities differ from ordered quantities.
- **Supplier Returns & Billing (`returnToSupplier`, `billPurchaseOrder`)**: Records outbound return adjustments with batch/serial tracking, updates draft supplier bills, or issues supplier credit notes via `finance`.

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `receiving` |
| **Suite** | Supply Chain & Inventory (`supply`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `promoted-entity` |
| **Workspace Policy** | Essential (always on; cannot be disabled) |
| **HTTP Mount** | Plugin prefix (`/api/v1/plugins/receiving`) |
| **Frontend Module(s)** | Inventory (`/erp/inventory`) |
| **Source Directory** | `backend/internal/modules/receiving` |

## Entities & Lifecycles

This module exposes no generic CRUD entities under `/api/v1/entities/*`; it operates through dedicated HTTP endpoints, functions, and capability ports.

## Business Functions

Invoked via `POST /api/v1/functions/<name>`:

| Function | Access | Accepted Input Fields |
| --- | --- | --- |
| `receivePurchaseOrder` | Mutating | `lines`, `notes`, `purchase_order_id`, `receipt_id`, `received_date`, `warehouse_id` |
| `quickReceive` | Mutating | `lines`, `notes`, `receipt_id`, `received_date`, `reference`, `register_id`, `supplier_id`, `warehouse_id` |
| `returnToSupplier` | Mutating | `lines`, `reason`, `receipt_id`, `replace`, `return_id`, `returned_date` |
| `billPurchaseOrder` | Mutating | `due_at`, `invoice_date`, `purchase_order_id`, `supplier_invoice_ref`, `total` |

## HTTP Endpoints

| Method | Path | Access |
| --- | --- | --- |
| `GET` | `/api/v1/plugins/receiving/status` | Authenticated (`workspace / platform`) |

## Permissions & Business Rules

- **Declared Permissions**: Enforces entity/function permissions from its owning resource definitions or platform admin/authenticated checks.
- **Workflow Business Rules (`logic/catalog`)**:
  - `receiving.variance_policy` (**Receiving variance policy**) — Whether a delivery that differs from its purchase order is taken, taken with a warning, taken only by somebody who may approve purchase orders, or refused. Your own version also decides on a delivery above the over-receipt setting, up to twice the order.

## Capabilities, Events & Tables

- **Provides**: None
- **Requires**: `CapAuthorization`, `CapInventoryStock`, `CapInventoryTracking`, `CapPurchasingReceive`
- **Uses (Optional)**: `CapFinanceDocuments`, `CapFinancePost`, `CapPOSRegisters`
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: None
- **Subscribes Events**: None
- **Owned Tables (`erp.*`)**: None
- **Personal Data (`PersonalData`) Tables**: None declared

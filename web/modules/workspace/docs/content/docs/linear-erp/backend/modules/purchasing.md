---
sidebar_position: 1
---

# Purchasing Module

Documentation for the `purchasing` backend module in **linear-erp** (Supply Chain & Inventory suite).

## Overview

The `purchasing` module manages purchase orders, purchase requests, requests for quotation (RFQs), supplier quotations, reorder planning, and supplier PDF/email dispatch.

### Procurement Workflow

- **Requests & RFQs (`PurchaseRequest`, `RFQ`, `VendorQuotation`)**: Staff submit `PurchaseRequest` items that buyers convert into orders (`orderPurchaseRequest`) or decline (`decidePurchaseRequest`). Multi-quote sourcing creates an `RFQ`, logs `VendorQuotation` bids, and awards one via `awardRfq` (marking competing quotes rejected).
- **Purchase Orders & Reorder (`PurchaseOrder`, `PurchaseOrderItem`)**: Defaults prices from `VendorItem` tiers, preserves ordered pack unit/size metadata alongside base quantities, enforces `purchasing.po_policy` (when RFQs or approvals are required), checks budget commitments (`CapBudgeting`), generates PO PDFs (`getPurchaseOrderPdf`), and drafts morning reorder POs (`getReorderPlan`, `draftReorderOrders`).

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `purchasing` |
| **Suite** | Supply Chain & Inventory (`supply`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `core` |
| **Workspace Policy** | Essential (always on; cannot be disabled) |
| **HTTP Mount** | Root (`/api/v1`) |
| **Frontend Module(s)** | Purchasing (`/erp/purchasing`) |
| **Source Directory** | `backend/internal/modules/purchasing` |

## Entities & Lifecycles

| Entity | Table | Mode | Fields | Statuses (Default) | Filter Fields | Sort Fields |
| --- | --- | --- | --- | --- | --- | --- |
| `purchaseorder` | `purchase_orders` | Read / Write | 35 | default: `draft` | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `supplier_id`, `expected_at` | `id`, `name`, `created_at`, `updated_at`, `issued_at`, `expected_at`, `received_at` |
| `purchaseorderitem` | `purchase_order_items` | Read / Write | 24 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `product_id`, `purchase_order_id` | `id`, `name`, `created_at`, `updated_at` |
| `rfq` | `rfqs` | Read / Write | 17 | `draft`, `sent`, `awarded`, `cancelled` (default: `draft`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `vendorquotation` | `vendor_quotations` | Read / Write | 18 | `received`, `awarded`, `rejected` (default: `received`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `rfq_id`, `supplier_id` | `id`, `name`, `created_at`, `updated_at` |
| `purchaserequest` | `purchase_requests` | Read / Write | 17 | `submitted`, `ordered`, `declined`, `cancelled` (default: `submitted`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `warehouse_id`, `needed_by` | `id`, `name`, `created_at`, `updated_at`, `needed_by` |

## Business Functions

Invoked via `POST /api/v1/functions/<name>`:

| Function | Access | Accepted Input Fields |
| --- | --- | --- |
| `approvePurchaseOrder` | Mutating | `action`, `comments`, `purchase_order_id` |
| `awardRfq` | Mutating | `quotation_id`, `rfq_id` |
| `getPurchaseOrderMetrics` | Read-only | — |
| `getPurchaseOrderApproveOutcomes` | Read-only | `purchase_order_ids` |
| `emailPurchaseOrder` | Mutating | `purchase_order_id`, `to` |
| `getPurchaseOrderPdf` | Read-only | `purchase_order_id` |
| `getReorderPlan` | Read-only | — |
| `draftReorderOrders` | Mutating | `lines`, `request_id` |
| `orderPurchaseRequest` | Mutating | `lines`, `purchase_request_id` |
| `decidePurchaseRequest` | Mutating | `action`, `purchase_request_id`, `reason` |

## HTTP Endpoints

Uses the platform generic `/api/v1/entities/*` and `/api/v1/functions/*` routes (plus `/api/v1/plugins/purchasing/status` when mounted as a plugin).

## Permissions & Business Rules

- **Declared Permissions**: `purchaseorder` (view, create, edit, approve, receive); `rfq` (view, create, edit, delete); `vendorquotation` (view, create, edit, delete); `purchaserequest` (view, create, edit, approve)
- **Workflow Business Rules (`logic/catalog`)**:
  - `purchasing.po_policy` (**Purchase order policy**) — Whether a purchase order may go on, needs a request for quotation first, or is approved by itself, by its total, the supplier and who submits it. One that is not approved by itself goes to its approval chain or the approval rule.

## Capabilities, Events & Tables

- **Provides**: `CapPurchasingCommitments`, `CapPurchasingLookup`, `CapPurchasingReceive`
- **Requires**: `CapAuthorization`, `CapVendorLookup`
- **Uses (Optional)**: `CapBudgeting`, `CapCatalogLookup`, `CapFinancePost`, `CapInventoryReorder`, `CapTaxCalculation`
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: None
- **Subscribes Events**: None
- **Owned Tables (`erp.*`)**: `purchase_order_items`, `purchase_orders`, `purchase_requests`, `rfqs`, `vendor_quotations`
- **Personal Data (`PersonalData`) Tables**: None declared

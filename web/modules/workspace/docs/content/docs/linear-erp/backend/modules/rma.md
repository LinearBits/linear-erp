---
sidebar_position: 1
---

# RMA Module

Documentation for the `rma` backend module in **linear-erp** (Commerce & POS suite).

## Overview

The `rma` module governs formal Return Merchandise Authorization workflows for both POS sales and sales invoices, from request submission through inspection, receipt, settlement, and reopening.

### Authorization, Inspection & Settlement

- **Requests & Items (`RmaRequest`, `RmaItem`)**: Links back to the originating sale or invoice (`getRmaSource`, `createRmaFromDocument`, `linkRmaDocument`) to cap returnable quantities. Evaluates `rma.eligibility_policy` at submission, approval, and settlement.
- **Receiving & Disposition (`receiveRmaRequest`)**: Inspects arrived items by condition, serial number, and batch, routing them to warehouse stock, scrap, or supplier return.
- **Settlement & Reopen (`settleRmaRequest`, `reopenRmaRequest`)**: Completes settlement as a refund, credit note, store credit, or replacement order (less restocking fees) and writes stock write-offs for scrapped goods. Voiding the generated settlement document allows reopening the RMA.

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `rma` |
| **Suite** | Commerce & POS (`commerce`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `promoted-entity` |
| **Workspace Policy** | Optional (enabled by default on new workspaces; toggleable in Settings → Apps) |
| **HTTP Mount** | Plugin prefix (`/api/v1/plugins/rma`) |
| **Frontend Module(s)** | Returns (`/erp/returns`) |
| **Source Directory** | `backend/internal/modules/rma` |

## Entities & Lifecycles

| Entity | Table | Mode | Fields | Statuses (Default) | Filter Fields | Sort Fields |
| --- | --- | --- | --- | --- | --- | --- |
| `RmaRequest` | `rma_requests` | Read / Write | 51 | default: `draft` | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `customer_id`, `sale_id`, `invoice_id` | `id`, `name`, `created_at`, `updated_at` |
| `RmaItem` | `rma_items` | Read / Write | 30 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `rma_request_id`, `product_id` | `id`, `name`, `created_at`, `updated_at` |

## Business Functions

Invoked via `POST /api/v1/functions/<name>`:

| Function | Access | Accepted Input Fields |
| --- | --- | --- |
| `submitRmaRequest` | Mutating | `id` |
| `approveRmaRequest` | Mutating | `id` |
| `rejectRmaRequest` | Mutating | `id`, `reason` |
| `getRmaSource` | Read-only | `id`, `invoice_id`, `sale_id` |
| `createRmaFromDocument` | Mutating | `description`, `id`, `invoice_id`, `lines`, `priority`, `reason`, `sale_id` |
| `linkRmaDocument` | Mutating | `id`, `invoice_id`, `sale_id` |
| `receiveRmaRequest` | Mutating | `id`, `lines` |
| `settleRmaRequest` | Mutating | `approval_token`, `card_refund_confirmed`, `card_refund_reference`, `cash_refund_approval_token`, `id`, `outcome`, `payment_account_id`, `reference`, `refund_method`, `register_id`, `restocking_fee_percent`, `session_id` (+1 more) |
| `closeRmaRequest` | Mutating | `id`, `reason` |
| `reopenRmaRequest` | Mutating | `id`, `reason` |

## HTTP Endpoints

| Method | Path | Access |
| --- | --- | --- |
| `GET` | `/api/v1/plugins/rma/status` | Authenticated (`workspace / platform`) |

## Permissions & Business Rules

- **Declared Permissions**: `rmarequest` (view, create, edit, delete)
- **Workflow Business Rules (`logic/catalog`)**:
  - `rma.eligibility_policy` (**RMA eligibility policy**) — Whether goods may be sent back, the restocking fee, and how the return should end, by age, condition and reason. The built-in version only suggests a fee and an outcome, and does not know how old the purchase is. Goods of a till sale keep to the POS return policy as well.

## Capabilities, Events & Tables

- **Provides**: None
- **Requires**: None
- **Uses (Optional)**: `CapAuthorization`, `CapInventoryStock`, `CapReturnSettlement`
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: None
- **Subscribes Events**: None
- **Owned Tables (`erp.*`)**: `rma_items`, `rma_requests`
- **Personal Data (`PersonalData`) Tables**: `rma_requests`

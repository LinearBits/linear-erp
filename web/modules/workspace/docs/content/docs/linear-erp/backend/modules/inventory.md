---
sidebar_position: 1
---

# Inventory Module

Documentation for the `inventory` backend module in **linear-erp** (Supply Chain & Inventory suite).

## Overview

The `inventory` module manages multi-warehouse stock levels, movements, stock counts, transfers, batches, serial numbers, stock assemblies, landed costs, and daily stock valuation snapshots.

### Traceability, Assemblies, Counts & Valuation

- **Stock, Batches & Serials (`StockLevel`, `Batch`, `SerialNumber`, `batch_stock`)**: Maintains reserved vs. on-hand stock per warehouse and enforces batch/serial tracking on sales, returns, invoices, and credit notes (`retryRefusedStockPosting`).
- **Assemblies & Bundles (`makeItems`, `undoMadeItems`, `stock_assemblies`)**: Combines component parts into stocked assembled items at exact component cost in one atomic transaction (or disassembles them while still on hand).
- **Live Stock Counts & Landed Costs**: Supports concurrent multi-device stock counts (`startStockCount`, `saveStockCountLines`, `completeStockCount`) compared against book quantities as of each line's count timestamp, plus landed cost allocation and reversal (`reverseLandedCost`).
- **Rules & Daily Valuation**: Evaluates `inventory.adjustment_policy` and `inventory.reorder.policy`, and records daily end-of-day stock values (`stock_value_days`, `stock_value_positions`) reconcilable with finance inventory accounts.

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `inventory` |
| **Suite** | Supply Chain & Inventory (`supply`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `core` |
| **Workspace Policy** | Essential (always on; cannot be disabled) |
| **HTTP Mount** | Root (`/api/v1`) |
| **Frontend Module(s)** | Inventory (`/erp/inventory`) |
| **Source Directory** | `backend/internal/modules/inventory` |

## Entities & Lifecycles

| Entity | Table | Mode | Fields | Statuses (Default) | Filter Fields | Sort Fields |
| --- | --- | --- | --- | --- | --- | --- |
| `warehouse` | `warehouses` | Read / Write | 28 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `is_active` | `id`, `name`, `created_at`, `updated_at`, `warehouse_id` |
| `stocklevel` | `stock_levels` | Read-only | 25 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `product_id`, `product_variant_id`, `warehouse_id` | `id`, `name`, `created_at`, `updated_at`, `warehouse_id`, `product_id`, `quantity_available` |
| `stockmovement` | `stock_movements` | Read-only | 35 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `product_id`, `warehouse_id`, `moved_at` | `id`, `name`, `created_at`, `updated_at`, `moved_at` |
| `stocktransfer` | `stock_transfers` | Read / Write | 21 | `draft`, `in_transit`, `received`, `cancelled` (default: `draft`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at`, `transferred_at` |
| `stockcount` | `stock_counts` | Read / Write | 26 | `draft`, `in_progress`, `completed`, `approved`, `cancelled` (default: `draft`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at`, `counted_at` |
| `batch` | `batches` | Read / Write | 17 | `active`, `depleted`, `on_hold` (default: `active`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `expiry_date`, `product_id`, `quantity`, `batch_number` | `id`, `name`, `created_at`, `updated_at`, `expiry_date` |
| `productwarehousesetting` | `product_warehouse_settings` | Read / Write | 13 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `product_id`, `product_variant_id`, `warehouse_id` | `id`, `name`, `created_at`, `updated_at`, `bin_location`, `warehouse_id`, `product_id` |
| `landedcost` | `landed_costs` | Read-only | 19 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `goods_receipt_id` | `id`, `name`, `created_at`, `updated_at` |
| `stockreservation` | `stock_reservations` | Read / Write | 22 | `active`, `released`, `fulfilled`, `expired` (default: `active`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `expires_at`, `transaction_id` | `id`, `name`, `created_at`, `updated_at` |
| `stockadjustment` | `stock_adjustments` | Read / Write | 32 | `posted`, `pending_approval`, `cancelled` (default: `posted`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `stocktransferitem` | `stock_transfer_items` | Read-only | 18 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `stock_transfer_id` | `id`, `name`, `created_at`, `updated_at` |
| `stockcountitem` | `stock_count_items` | Read-only | 27 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `stock_count_id` | `id`, `name`, `created_at`, `updated_at` |
| `goodsreceipt` | `goods_receipts` | Read-only | 40 | `draft`, `received` (default: `draft`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `is_active`, `purchase_order_id`, `warehouse_id` | `id`, `name`, `created_at`, `updated_at`, `received_at`, `receipt_date` |
| `serialnumber` | `serial_numbers` | Read / Write | 25 | `available`, `reserved`, `sold`, `returned`, `in_repair`, `retired`, `in_transit`, `written_off` (default: `available`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `product_id`, `serial`, `warehouse_id` | `id`, `name`, `created_at`, `updated_at`, `received_date` |

## Business Functions

Invoked via `POST /api/v1/functions/<name>`:

| Function | Access | Accepted Input Fields |
| --- | --- | --- |
| `adjustStock` | Mutating | `adjustment_number`, `adjustment_type`, `batch_number`, `company_id`, `expiry_date`, `id`, `product_id`, `quantity`, `reason`, `serial_numbers`, `tenant_id`, `unit_cost` (+2 more) |
| `getInventoryHubStats` | Read-only | `company_id`, `tenant_id`, `warehouse_id` |
| `getLowStockItems` | Read-only | `by_product`, `limit`, `product_ids` |
| `saveWarehouseLevels` | Mutating | `levels`, `product_id`, `product_variant_id` |
| `reserveStock` | Mutating | `cart_tab_id`, `expires_in_minutes`, `product_id`, `quantity`, `reason`, `register_id`, `reservation_id`, `session_id`, `variant_id`, `warehouse_id` |
| `releaseStockReservation` | Mutating | `cart_tab_id`, `expires_in_minutes`, `product_id`, `quantity`, `reason`, `register_id`, `reservation_id`, `session_id`, `variant_id`, `warehouse_id` |
| `createStockTransfer` | Mutating | `from_warehouse_id`, `id`, `items`, `notes`, `reason`, `receive_now`, `to_warehouse_id`, `transfer_date` |
| `shipStockTransfer` | Mutating | `items`, `transfer_id` |
| `receiveStockTransfer` | Mutating | `items`, `transfer_id` |
| `cancelStockTransfer` | Mutating | `items`, `transfer_id` |
| `createStockCount` | Mutating | `company_id`, `count_type`, `counted_at`, `id`, `items`, `notes`, `snapshot_at`, `status`, `tenant_id`, `warehouse_id` |
| `startStockCount` | Mutating | `bin_prefix`, `category_id`, `count_type`, `id`, `notes`, `warehouse_id` |
| `saveStockCountLines` | Mutating | `lines`, `stock_count_id` |
| `completeStockCount` | Mutating | `blank_lines`, `notes`, `stock_count_id` |
| `reopenStockCount` | Mutating | `stock_count_id` |
| `getStockCountSheet` | Read-only | `after`, `changed_since`, `size`, `stock_count_id` |
| `getStockCountUnits` | Read-only | `product_id`, `product_variant_id`, `stock_count_id` |
| `approveStockCount` | Mutating | `stock_count_id` |
| `cancelStockCount` | Mutating | `stock_count_id` |
| `getWarehouseStock` | Read-only | `page`, `product_id`, `size`, `warehouse_id` |
| `getSellableTracking` | Read-only | `product_id`, `quantity`, `search`, `variant_id`, `warehouse_id` |
| `getProductSupply` | Read-only | `product_ids`, `warehouse_id` |
| `listMakeableItems` | Read-only | `search`, `warehouse_id` |
| `previewMakeItems` | Read-only | `product_id`, `quantity`, `variant_id`, `warehouse_id` |
| `listMadeItems` | Read-only | `limit`, `offset`, `warehouse_id` |
| `makeItems` | Mutating | `batch_number`, `expiry_date`, `id`, `notes`, `parts`, `product_id`, `quantity`, `serial_numbers`, `variant_id`, `warehouse_id` |
| `undoMadeItems` | Mutating | `id`, `reason`, `warehouse_id` |
| `listBatchStock` | Read-only | `batch_ids` |
| `getBatchTrace` | Read-only | `batch_id` |
| `setBatchHold` | Mutating | `action`, `batch_id`, `hold`, `reason` |
| `getCOGSReport` | Read-only | `date_from`, `date_to` |
| `getStockValueAsOf` | Read-only | `as_of` |
| `allocateLandedCosts` | Mutating | `allocation_method`, `bill_reference`, `costs`, `goods_receipt_id`, `id` |
| `reverseLandedCost` | Mutating | `id`, `reason` |
| `listRefusedStockPostings` | Read-only | — |
| `retryRefusedStockPosting` | Mutating | `id`, `lines`, `warehouse_id` |
| `dismissRefusedStockPosting` | Mutating | `id`, `lines`, `warehouse_id` |

## HTTP Endpoints

Uses the platform generic `/api/v1/entities/*` and `/api/v1/functions/*` routes (plus `/api/v1/plugins/inventory/status` when mounted as a plugin).

## Permissions & Business Rules

- **Declared Permissions**: `inventory` (view, create, edit, delete); `warehouse` (view, create, edit, delete); `sale` (create); `purchaseorder` (view); `stockadjustment` (view); `stockcount` (view, create, edit, approve); `stocktransfer` (create, edit); `stocklevel` (view, edit); `stockmovement` (view); `batch` (view, edit); `landedcost` (view, create, void); `inventory_reports` (view, export)
- **Workflow Business Rules (`logic/catalog`)**:
  - `inventory.reorder.policy` (**Reorder policy**) — When an item counts as low on stock and what to order: the level, whether to order it at all, how much and how urgently. It decides in the low stock list, the reorder plan and the orders drafted from it, the replenishment plan of your forecasts, and when a workflow hears that stock is low.
  - `inventory.adjustment_policy` (**Stock adjustment policy**) — Whether a stock adjustment, a write-off, a counted difference or a loss in transfer goes through, waits for approval, or is refused, by its quantity, cost value, reason and who asks.

## Capabilities, Events & Tables

- **Provides**: `CapInventoryLookup`, `CapInventoryLowStock`, `CapInventoryProvisioning`, `CapInventoryReorder`, `CapInventoryStock`, `CapInventoryTracking`, `CapInvoiceStock`, `CapSalesOrderStock`
- **Requires**: `CapAuthorization`, `CapPurchasingLookup`
- **Uses (Optional)**: `CapCatalogLookup`, `CapCatalogProductSnapshot`, `CapCatalogStockFacts`, `CapFinanceLookup`, `CapFinancePost`, `CapInvoiceUnits`, `CapWorkflow`
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: None
- **Subscribes Events**: `inventory.invoice_stock_requested`
- **Owned Tables (`erp.*`)**: `batch_stock`, `batches`, `delivered_goods_costs`, `goods_receipts`, `invoice_stock_documents`, `landed_costs`, `product_warehouse_settings`, `serial_numbers`, `stock_adjustments`, `stock_assemblies`, `stock_assembly_lines`, `stock_count_items`, `stock_counts`, `stock_levels`, `stock_movement_batches`, `stock_movements`, `stock_reservations`, `stock_transfer_items`, `stock_transfers`, `stock_value_days`, `stock_value_positions`, `warehouses`
- **Personal Data (`PersonalData`) Tables**: None declared

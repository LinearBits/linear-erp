---
sidebar_position: 1
---

# Vendor Management Module

Documentation for the `vendors` backend module in **linear-erp** (Supply Chain & Inventory suite).

## Overview

The `vendors` module manages supplier master records, tax/registration profiles, restricted bank details, item/pack price lists, and supplier contracts.

### Suppliers, Bank Security & Price Tiers

- **Vendors (`Vendor`)**: Stores supplier addresses, payment terms, tax numbers, and bank account details gated by the `vendorbank` permission.
- **Supplier Prices & Contracts (`VendorItem`, `VendorContract`)**: Maintains quantity- and date-effective pricing per product or supplier pack (`getSupplierPrices`) alongside agreed contracts (`activateVendorContract`, `terminateVendorContract`). Purchasing defaults new PO line prices from `VendorItem` automatically.

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `vendors` |
| **Suite** | Supply Chain & Inventory (`supply`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `promoted-entity` |
| **Workspace Policy** | Built-in provider / kernel service (always on) |
| **HTTP Mount** | Plugin prefix (`/api/v1/plugins/vendors`) |
| **Frontend Module(s)** | Purchasing (`/erp/purchasing`) |
| **Source Directory** | `backend/internal/modules/vendors` |

## Entities & Lifecycles

| Entity | Table | Mode | Fields | Statuses (Default) | Filter Fields | Sort Fields |
| --- | --- | --- | --- | --- | --- | --- |
| `Vendor` | `vendors` | Read / Write | 36 | `active`, `inactive`, `draft`, `pending`, `suspended` (default: `active`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `VendorContract` | `vendor_contracts` | Read / Write | 23 | `draft`, `active`, `expired`, `terminated` (default: `draft`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `vendor_id`, `end_date` | `id`, `name`, `created_at`, `updated_at`, `end_date` |
| `VendorItem` | `vendor_items` | Read / Write | 20 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `vendor_id`, `product_id`, `currency`, `valid_to` | `id`, `name`, `created_at`, `updated_at`, `unit_price`, `min_quantity`, `valid_from` |

## Business Functions

Invoked via `POST /api/v1/functions/<name>`:

| Function | Access | Accepted Input Fields |
| --- | --- | --- |
| `activateVendor` | Mutating | `id` |
| `suspendVendor` | Mutating | `id` |
| `getSupplierPrices` | Read-only | `currency`, `date`, `items` |

## HTTP Endpoints

| Method | Path | Access |
| --- | --- | --- |
| `GET` | `/api/v1/plugins/vendors/status` | Authenticated (`workspace / platform`) |

## Permissions & Business Rules

- **Declared Permissions**: `vendorbank` (view, create, edit, delete)
- **Workflow Business Rules**: Supports standard `record.<entity>.<moment>` and `action.<function>` rule hooks.

## Capabilities, Events & Tables

- **Provides**: `CapVendorLookup`
- **Requires**: `CapAuthorization`
- **Uses (Optional)**: None
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: None
- **Subscribes Events**: None
- **Owned Tables (`erp.*`)**: `vendor_contracts`, `vendor_items`, `vendors`
- **Personal Data (`PersonalData`) Tables**: None declared

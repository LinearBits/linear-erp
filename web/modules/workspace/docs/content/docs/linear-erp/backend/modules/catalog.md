---
sidebar_position: 1
---

# Product Catalog Module

Documentation for the `catalog` backend module in **linear-erp** (Commerce & POS suite).

## Overview

The `catalog` module is the master source of truth for products, variants, categories, brands, attributes, units of measure, barcodes, and product bundles/assemblies.

### Products, Packs, Bundles & Item Codes

- **Products & Variants (`Product`, `ProductVariant`)**: Manages SKUs, pricing, cost prices, tax classes, attribute combinations (`ProductAttribute`, `ProductAttributeValue`), categories, and brands.
- **Units & Case Packs (`UnitOfMeasure`, `product_barcodes`)**: Products can be stocked and sold in multiple packs (for example, a case of 12) each with its own barcode and price (`getItemUnits`).
- **Bundles & Manufactured Components (`product_components`, `setProductComponents`)**: Declares the bill of parts for either a sales bundle (sold as one priced line whose parts deduct from stock) or a stocked assembly item (`CapCatalogStockFacts`).
- **Standard Item Codes**: Supports public classification codes (`item_code`, `item_code_list` such as HS, CPV, or UNSPSC) validated by `platform/itemcode` for electronic invoicing.

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `catalog` |
| **Suite** | Commerce & POS (`commerce`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `core` |
| **Workspace Policy** | Built-in provider / kernel service (always on) |
| **HTTP Mount** | Root (`/api/v1`) |
| **Frontend Module(s)** | Catalog (`/erp/catalog`) |
| **Source Directory** | `backend/internal/modules/catalog` |

## Entities & Lifecycles

| Entity | Table | Mode | Fields | Statuses (Default) | Filter Fields | Sort Fields |
| --- | --- | --- | --- | --- | --- | --- |
| `product` | `products` | Read / Write | 76 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `is_active`, `supplier_id`, `track_inventory`, `category_id`, `sku`, `barcode`, `scale_number`, `product_type`, `available_in_pos`, `tax_category` | `id`, `name`, `created_at`, `updated_at` |
| `productvariant` | `product_variants` | Read / Write | 48 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `product_id`, `barcode`, `is_active`, `scale_number`, `sku`, `tax_category` | `id`, `name`, `created_at`, `updated_at` |
| `category` | `categories` | Read / Write | 21 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `is_active`, `parent_id` | `id`, `name`, `created_at`, `updated_at` |
| `brand` | `brands` | Read / Write | 21 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `is_active` | `id`, `name`, `created_at`, `updated_at` |
| `unitofmeasure` | `unit_of_measures` | Read / Write | 26 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `is_active`, `uom_type`, `is_base_unit` | `id`, `name`, `created_at`, `updated_at` |
| `productattribute` | `product_attributes` | Read / Write | 26 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `is_active` | `id`, `name`, `created_at`, `updated_at`, `attribute_name` |
| `pricehistory` | `price_histories` | Read-only | 27 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `product_id` | `id`, `name`, `created_at`, `updated_at` |
| `package` | `packages` | Read / Write | 22 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `is_active` | `id`, `name`, `created_at`, `updated_at` |

## Business Functions

Invoked via `POST /api/v1/functions/<name>`:

| Function | Access | Accepted Input Fields |
| --- | --- | --- |
| `bulkUpdateProducts` | Mutating | `ids`, `updates` |
| `productEditHistory` | Mutating | `action`, `history_id`, `include_variants`, `product_id`, `variant_id` |
| `duplicateVariant` | Mutating | `variant_id` |
| `importVariantsFromCsv` | Mutating | `company_id`, `variants` |
| `importProducts` | Mutating | `company_id`, `default_warehouse_id`, `dry_run`, `mode`, `products` |
| `validateBarcodesUnique` | Read-only | `barcodes`, `codes`, `company_id`, `currentProductId`, `currentVariantId` |
| `getProductNavigation` | Read-only | `product_id` |
| `getProductQuickStats` | Read-only | `product_id` |
| `lookupBarcode` | Read-only | `barcode`, `company_id`, `first_match` |
| `getProductComponents` | Read-only | `product_id` |
| `setProductComponents` | Mutating | `components`, `product_id`, `variant_id` |
| `getItemUnits` | Read-only | `items` |

## HTTP Endpoints

Uses the platform generic `/api/v1/entities/*` and `/api/v1/functions/*` routes (plus `/api/v1/plugins/catalog/status` when mounted as a plugin).

## Permissions & Business Rules

- **Declared Permissions**: `product` (view, create, edit, delete); `productvariant` (view, create, edit, delete); `category` (view, create, edit, delete); `brand` (view, create, edit, delete)
- **Workflow Business Rules**: Supports standard `record.<entity>.<moment>` and `action.<function>` rule hooks.

## Capabilities, Events & Tables

- **Provides**: `CapCatalogLookup`, `CapCatalogProductReads`, `CapCatalogProductSnapshot`, `CapCatalogStockFacts`
- **Requires**: `CapAuthorization`
- **Uses (Optional)**: `CapFinanceDocuments`, `CapForecastProductMove`, `CapInventoryLookup`, `CapInventoryStock`, `CapPurchasingLookup`, `CapSalesLookup`
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: None
- **Subscribes Events**: None
- **Owned Tables (`erp.*`)**: `brands`, `categories`, `packages`, `price_histories`, `product_attributes`, `product_barcodes`, `product_components`, `product_variants`, `products`, `unit_of_measures`
- **Personal Data (`PersonalData`) Tables**: None declared

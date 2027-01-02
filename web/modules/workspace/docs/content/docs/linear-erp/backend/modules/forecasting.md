---
sidebar_position: 1
---

# Demand Forecasting Module

Documentation for the `forecasting` backend module in **linear-erp** (Supply Chain & Inventory suite).

## Overview

The `forecasting` module trains time-series demand models on historical ERP sales/movement data and generates replenishment plans per product and warehouse.

### Time-Series Forecasting & Replenishment

- **Models & Predictions (`ForecastModel`, `ForecastPrediction`)**: Evaluates candidate methods (moving averages, exponential smoothing, and Holt-Winters seasonal models when history length permits) across trailing origins to pick the lowest-error fit and generate period-by-period confidence intervals (`trainForecastModel`, `publishForecast`).
- **Replenishment Planning (`planReplenishment`)**: Combines forecast demand with current stock and warehouse targets via the company's `inventory.reorder.policy` business rule to propose transfers or purchase orders.
- **Cross-Company Product Moves**: Implements `forecasting.product_move` so forecast models and predictions transfer cleanly if a product moves between companies in a tenant.

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `forecasting` |
| **Suite** | Supply Chain & Inventory (`supply`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `promoted-entity` |
| **Workspace Policy** | Optional (enabled by default on new workspaces; toggleable in Settings → Apps) |
| **HTTP Mount** | Plugin prefix (`/api/v1/plugins/forecasting`) |
| **Frontend Module(s)** | Budgeting (`/erp/budgeting`) |
| **Source Directory** | `backend/internal/modules/forecasting` |

## Entities & Lifecycles

| Entity | Table | Mode | Fields | Statuses (Default) | Filter Fields | Sort Fields |
| --- | --- | --- | --- | --- | --- | --- |
| `ForecastModel` | `forecast_models` | Read / Write | 36 | `draft`, `trained`, `published` (default: `draft`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `ForecastPrediction` | `forecast_predictions` | Read-only | 29 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |

## Business Functions

Invoked via `POST /api/v1/functions/<name>`:

| Function | Access | Accepted Input Fields |
| --- | --- | --- |
| `trainForecastModel` | Mutating | `id` |
| `publishForecast` | Mutating | `id` |
| `getForecastOutlook` | Read-only | `id` |
| `planReplenishment` | Read-only | `cycle_days`, `review_days`, `service_level`, `warehouse_id` |

## HTTP Endpoints

| Method | Path | Access |
| --- | --- | --- |
| `GET` | `/api/v1/plugins/forecasting/status` | Authenticated (`workspace / platform`) |

## Permissions & Business Rules

- **Declared Permissions**: `forecastmodel` (view, create, edit, delete)
- **Workflow Business Rules**: Supports standard `record.<entity>.<moment>` and `action.<function>` rule hooks.

## Capabilities, Events & Tables

- **Provides**: `CapForecastProductMove`
- **Requires**: `CapAuthorization`
- **Uses (Optional)**: `CapCatalogProductReads`, `CapInventoryReorder`
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: None
- **Subscribes Events**: None
- **Owned Tables (`erp.*`)**: `forecast_models`, `forecast_predictions`
- **Personal Data (`PersonalData`) Tables**: None declared

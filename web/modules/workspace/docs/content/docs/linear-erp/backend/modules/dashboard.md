---
sidebar_position: 1
---

# Dashboard Module

Documentation for the `dashboard` backend module in **linear-erp** (Analytics & Reporting suite).

## Overview

The `dashboard` module aggregates cross-module KPIs, sales analytics, customizable role-based dashboard layouts, and an ad-hoc self-service report builder.

### KPIs, Custom Dashboards & Ad-Hoc Datasets

- **Executive & Shop Dashboards**: Computes live revenue, invoice/POS totals, payment method breakdowns, top products, and reorder alerts (`getDashboardData`, `getShopDashboard`, `getKPIMetrics`, `getSalesAnalytics`) respecting the caller's branch scope (`data_scope`).
- **Dashboard Designer (`dashboards`, `dashboard_definitions`, `dashboard_widget_instances`)**: Lets workspaces design custom widget layouts, bind dashboards to roles (`assignDashboardToRole`), and query widget batches (`queryWidgetsData`).
- **Ad-Hoc Report Explorer (`report_catalog.go`)**: Lists permitted record datasets (`listReportDatasets`), distinct field values (`listReportFieldValues`), and executes live user-scoped aggregations (`runReport`).

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `dashboard` |
| **Suite** | Analytics & Reporting (`analytics`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `core` |
| **Workspace Policy** | Built-in provider / kernel service (always on) |
| **HTTP Mount** | Root (`/api/v1`) |
| **Frontend Module(s)** | Dashboard (`/erp/dashboard`) |
| **Source Directory** | `backend/internal/modules/dashboard` |

## Entities & Lifecycles

This module exposes no generic CRUD entities under `/api/v1/entities/*`; it operates through dedicated HTTP endpoints, functions, and capability ports.

## Business Functions

Invoked via `POST /api/v1/functions/<name>`:

| Function | Access | Accepted Input Fields |
| --- | --- | --- |
| `assignDashboardToRole` | Mutating | `company_id`, `dashboard_key`, `is_default`, `label`, `layout`, `role_id`, `template_id`, `tenant_id`, `user_id` |
| `deleteWidgetInstance` | Mutating | `company_id`, `id`, `tenant_id` |
| `getDashboardData` | Read-only | `company_id`, `limit`, `period`, `tenant_id` |
| `getDashboardSales` | Read-only | `company_id`, `limit`, `period`, `tenant_id` |
| `getKPIMetrics` | Read-only | `company_id`, `limit`, `period`, `tenant_id` |
| `getSalesAnalytics` | Read-only | `compare_previous`, `date_from`, `date_to`, `granularity`, `product_limit`, `register_id`, `warehouse_id` |
| `getShopDashboard` | Read-only | `recent_limit` |
| `getTopProducts` | Read-only | `company_id`, `limit`, `period`, `tenant_id` |
| `listDashboardTemplates` | Read-only | `company_id`, `dashboard_key`, `page`, `size`, `tenant_id` |
| `listReportDatasets` | Read-only | `company_id`, `tenant_id` |
| `listReportFieldValues` | Read-only | `company_id`, `dataset`, `field`, `limit`, `tenant_id` |
| `listWidgetInstances` | Read-only | `company_id`, `dashboard_key`, `page`, `size`, `tenant_id` |
| `listWidgetTypes` | Read-only | `module_code`, `tenant_id` |
| `queryWidgetData` | Read-only | `company_id`, `config`, `period`, `tenant_id`, `widget_type_key` |
| `queryWidgetsData` | Read-only | `company_id`, `tenant_id`, `widgets` |
| `resolveDashboardForUser` | Read-only | `company_id`, `dashboard_key`, `role_id`, `tenant_id`, `user_id` |
| `runReport` | Read-only | `columns`, `company_id`, `dataset`, `date_field`, `date_from`, `date_to`, `filters`, `limit`, `measures`, `sort`, `tenant_id` |
| `saveDashboardTemplate` | Mutating | `company_id`, `dashboard_key`, `id`, `is_default`, `label`, `layout`, `role_id`, `scope`, `tenant_id`, `user_id` |
| `saveWidgetInstance` | Mutating | `company_id`, `config`, `dashboard_definition_id`, `dashboard_key`, `default_height`, `default_size`, `drill_down`, `id`, `is_visible_default`, `tenant_id`, `title`, `user_id` (+1 more) |

## HTTP Endpoints

Uses the platform generic `/api/v1/entities/*` and `/api/v1/functions/*` routes (plus `/api/v1/plugins/dashboard/status` when mounted as a plugin).

## Permissions & Business Rules

- **Declared Permissions**: `dashboard` (view); `report` (view); `settings` (configure); `widget_builder` (view)
- **Workflow Business Rules**: Supports standard `record.<entity>.<moment>` and `action.<function>` rule hooks.

## Capabilities, Events & Tables

- **Provides**: None
- **Requires**: `CapAuthorization`, `CapReportsGeneration`
- **Uses (Optional)**: `CapCatalogLookup`, `CapCatalogProductReads`, `CapCustomerLookup`, `CapFinanceDocuments`, `CapFinanceLookup`, `CapInventoryLowStock`, `CapSalesLookup`, `CapSalesReporting`
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: None
- **Subscribes Events**: None
- **Owned Tables (`erp.*`)**: `dashboard_definitions`, `dashboard_widget_instances`, `dashboards`, `erp.dashboard_definitions`
- **Personal Data (`PersonalData`) Tables**: `erp.dashboard_definitions`

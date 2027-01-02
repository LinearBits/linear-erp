---
sidebar_position: 1
---

# Reports Module

Documentation for the `reports` backend module in **linear-erp** (Analytics & Reporting suite).

## Overview

The `reports` module computes financial statements, tax returns, aging schedules, stock valuation reports, cost-center P&L, multi-company consolidated statements, and scheduled email deliveries.

### Statements, Consolidation & Schedules

- **Financial, Inventory & Tax Reports**: Produces Trial Balance, Profit & Loss (including by cost center via `getProfitLossByCostCenter`), Balance Sheet, Cash Flow, AR/AP aging, Tax Returns (`generateTaxReport`), Sales/POS summaries, and Inventory Valuation / COGS (`getInventoryValuationReport`, `getCOGSReport`).
- **Multi-Company Consolidation (`getConsolidatedStatements`)**: Combines P&L and Trial Balance side by side across selected workspace companies the caller can read (`CapCompanyActing`), eliminating matching intercompany balances (`IntercompanyLedger`) and flagging mismatches.
- **Scheduled Reports (`reports/schedules`)**: Emails configured reports on recurring schedules (`report_schedules`) re-checking the schedule owner's live permissions at every run.

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `reports` |
| **Suite** | Analytics & Reporting (`analytics`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `core` |
| **Workspace Policy** | Essential (always on; cannot be disabled) |
| **HTTP Mount** | Root (`/api/v1`) |
| **Frontend Module(s)** | Reports (`/erp/reports`), Sales (`/erp/sales`) |
| **Source Directory** | `backend/internal/modules/reports` |

## Entities & Lifecycles

This module exposes no generic CRUD entities under `/api/v1/entities/*`; it operates through dedicated HTTP endpoints, functions, and capability ports.

## Business Functions

Invoked via `POST /api/v1/functions/<name>`:

| Function | Access | Accepted Input Fields |
| --- | --- | --- |
| `getTrialBalance` | Read-only | `company_id`, `date_from`, `date_to`, `tenant_id` |
| `getBalanceSheet` | Read-only | `company_id`, `date_from`, `date_to`, `tenant_id` |
| `getProfitLoss` | Read-only | `company_id`, `date_from`, `date_to`, `tenant_id` |
| `getProfitLossByCostCenter` | Read-only | `company_id`, `date_from`, `date_to`, `tenant_id` |
| `getConsolidatedStatements` | Read-only | `company_ids`, `date_from`, `date_to`, `rates` |
| `getCashFlow` | Read-only | `company_id`, `date_from`, `date_to`, `tenant_id` |
| `getCashForecast` | Read-only | `collection_slip_days`, `company_id`, `overdue_collection_percent`, `tenant_id`, `weeks` |
| `getCollectionsWorklist` | Read-only | `company_id`, `limit`, `policy`, `tenant_id` |
| `getBillMatching` | Read-only | `company_id`, `limit`, `only_exceptions`, `tenant_id`, `tolerance` |
| `getVendorScorecards` | Read-only | `company_id`, `days`, `limit`, `tenant_id` |
| `getLedgerAnomalies` | Read-only | `company_id`, `days`, `limit`, `tenant_id` |
| `getOrderPromising` | Read-only | `company_id`, `limit`, `tenant_id` |
| `getARAgingReport` | Read-only | `company_id`, `date_from`, `date_to`, `tenant_id` |
| `getAPAgingReport` | Read-only | `company_id`, `date_from`, `date_to`, `tenant_id` |
| `getInventoryValuation` | Read-only | `company_id`, `date_from`, `date_to`, `tenant_id` |
| `getTransactionReport` | Read-only | `company_id`, `date_from`, `date_to`, `tenant_id` |
| `getBudgetVsActual` | Read-only | `company_id`, `date_from`, `date_to`, `fiscal_year`, `tenant_id` |
| `getTaxSummary` | Read-only | `company_id`, `date_from`, `date_to`, `tenant_id` |
| `generateTaxReport` | Mutating | `due_date`, `period_end`, `period_start`, `report_type` |
| `listReportSchedules` | Read-only | — |
| `listReportScheduleRuns` | Read-only | `id` |
| `saveReportSchedule` | Mutating | `active`, `frequency`, `id`, `month_day`, `name`, `new`, `period`, `recipients`, `report`, `time`, `time_zone`, `weekday` |
| `setReportScheduleActive` | Mutating | `active`, `id` |
| `deleteReportSchedule` | Mutating | `id` |
| `sendReportSchedule` | Mutating | `id`, `request_id` |

## HTTP Endpoints

Uses the platform generic `/api/v1/entities/*` and `/api/v1/functions/*` routes (plus `/api/v1/plugins/reports/status` when mounted as a plugin).

## Permissions & Business Rules

- **Declared Permissions**: `report` (view, create, edit, delete, export); `taxreport` (view, create); `invoice` (view); `journalentry` (view); `budget` (view); `inventory_reports` (view)
- **Workflow Business Rules**: Supports standard `record.<entity>.<moment>` and `action.<function>` rule hooks.

## Capabilities, Events & Tables

- **Provides**: `CapReportsGeneration`
- **Requires**: `CapAuthorization`
- **Uses (Optional)**: `CapBudgeting`, `CapCatalogLookup`, `CapCompanyActing`, `CapCustomerLookup`, `CapFinanceLookup`, `CapInventoryLookup`
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: None
- **Subscribes Events**: None
- **Owned Tables (`erp.*`)**: `report_schedule_runs`, `report_schedules`
- **Personal Data (`PersonalData`) Tables**: `report_schedules`

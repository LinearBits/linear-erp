---
sidebar_position: 8
---

# Analytics & Reporting Suite

KPI dashboards, ad-hoc report datasets, financial/inventory statements, consolidated multi-company reporting, scheduled email reports, and bulk CSV/JSON import-export with 30-day undo.

## Backend Modules (3)

| Module | Title | Entities | Functions | Summary |
| --- | --- | --- | --- | --- |
| [`dashboard`](../linear-erp/backend/modules/dashboard.md) | Dashboard | 0 | 19 | KPI widgets, sales charts and top-product metrics for the home dashboard. |
| [`export`](../linear-erp/backend/modules/export.md) | Data Import and Export | 1 | 7 | Export of entity data to CSV or JSON, and imports from a file that the server runs and can undo. |
| [`reports`](../linear-erp/backend/modules/reports.md) | Reports | 0 | 25 | Scheduled and on-demand business reports with configurable filters and layouts. |

## Frontend Modules (4)

| Module | Title | Route | Pages | Backend Modules |
| --- | --- | --- | --- | --- |
| `assistant` | Assistant | `/erp/assistant` | 2 | `ai` |
| `dashboard` | Dashboard | `/erp/dashboard` | 4 | `core_dashboard` |
| `operations` | Operations | `/erp/operations` | 5 | — |
| `reports` | Reports | `/erp/reports` | 6 | `reports` |

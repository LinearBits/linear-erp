---
sidebar_position: 1
---

# Suites Overview

Linear ERP partitions its **56 backend modules** and **45 frontend modules** into **eight composable suites**. One suite (`kernel`) is mandatory on every build; the remaining seven business suites can be selected independently at Go compile time (`erp_custom` + suite tags), at Vite web bundle time (`VITE_ERP_SUITES`), and per customer workspace at runtime (**Settings → Apps**).

## The Eight Suites

| Suite | Backend ID | Frontend ID | Backend Modules | Frontend Modules | Primary Domain |
| --- | --- | --- | --- | --- | --- |
| Platform Kernel | `kernel` | `kernel` | 8 | 3 | Identity, RBAC, API keys, billing, attachments, invitations, observability, platform admin, system |
| Commerce & POS | `commerce` | `commerce` | 10 | 9 | Catalog, B2B, POS, POS sessions, promotions, gift cards, loyalty, returns, RMA, sales |
| Supply Chain & Inventory | `supply` | `supply` | 5 | 2 | Forecasting, inventory, purchasing, receiving, vendors |
| Finance & Accounting | `finance` | `finance` | 4 | 4 | Fixed assets, budgeting, finance (GL/AR/AP/e-invoice), tax engine |
| People & HR | `people` | `people` | 10 | 10 | Benefits, commissions, HR, payroll, performance, recruitment, scheduling, timesheets, tips, training |
| CRM & Service Operations | `crmops` | `crm-ops` | 11 | 9 | Bookings, collaboration, customers, events, knowledge, memberships, reservations, subscriptions, support, ticketing, tickets |
| Analytics & Reporting | `analytics` | `analytics` | 3 | 4 | Dashboard, data import/export, reports |
| Automation & AI | `automation` | `automation` | 5 | 4 | AI assistant, edge functions, document templates, webhooks, workflow automation |

## Three Independent Filters

| Layer | Mechanism | Scope |
| --- | --- | --- |
| **Go Binary** | `-tags erp_custom,erp_<suite>` | Strips unselected suites' Go code and routes from the compiled binary (`backend/internal/suites/profile`). |
| **Web Bundle** | `VITE_ERP_SUITES=commerce,supply` | `viteErpSuites.mts` omits unselected suites and splits output into `erp-core` + `erp-suite-<suite>` chunks. |
| **Workspace Runtime** | **Settings → Apps** & `TENANT_TOGGLEABLE_PLUGINS` | Controls which optional apps a tenant/company keeps active; essential apps stay on and optional modules degrade gracefully via `plugincaps`. |

---
sidebar_position: 9
---

# Automation & AI Suite

Visual workflows, Zen decision tables & trees, business rule hooks, sandboxed JavaScript edge functions, Handlebars document templates, outbound webhooks, and the AI assistant.

## Backend Modules (5)

| Module | Title | Entities | Functions | Summary |
| --- | --- | --- | --- | --- |
| [`ai`](../linear-erp/backend/modules/ai.md) | AI Assistant | 0 | 0 | Assistant chat and text and image generation for other modules, metered per workspace. |
| [`edge_functions`](../linear-erp/backend/modules/edge_functions.md) | Edge Functions | 1 | 1 | Run custom serverless JS functions in the platform. |
| [`templates`](../linear-erp/backend/modules/templates.md) | Document Templates | 2 | 0 | Configurable document templates for invoices, receipts, purchase orders and other printable outputs. |
| [`webhooks`](../linear-erp/backend/modules/webhooks.md) | Webhooks | 3 | 8 | Outbound webhook delivery for platform domain events to external HTTP endpoints. |
| [`workflow`](../linear-erp/backend/modules/workflow.md) | Workflow Automation | 8 | 3 | Visual workflow canvas, logic engine, decision tables, a built-in node library and background scheduler. |

## Frontend Modules (4)

| Module | Title | Route | Pages | Backend Modules |
| --- | --- | --- | --- | --- |
| `dev-tools` | Developer tools | `/erp/dev-tools` | 5 | — |
| `edge-functions` | Edge functions | `/erp/edge-functions` | 1 | `edge_functions` |
| `templates` | Templates | `/erp/templates` | 6 | `templates` |
| `workflow` | Workflows | `/erp/workflow` | 9 | `workflow` |

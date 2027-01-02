---
sidebar_position: 2
---

# Platform Kernel Suite

The mandatory foundation providing identity, RBAC, workspace provisioning, API keys, billing, attachments, invitations, observability, and cross-tenant administration.

## Backend Modules (8)

| Module | Title | Entities | Functions | Summary |
| --- | --- | --- | --- | --- |
| [`apikeys`](../linear-erp/backend/modules/apikeys.md) | API Keys | 0 | 0 | Tenant API key issuance, rotation and revocation for programmatic access. |
| [`attachments`](../linear-erp/backend/modules/attachments.md) | Attachments | 0 | 2 | Private files kept with any business record, opened only by people who may open the record. |
| [`auth`](../linear-erp/backend/modules/auth.md) | Authentication & Authorization | 7 | 52 | User login, JWT sessions, MFA, OIDC/SSO, password management, roles and RBAC. A person can hold several roles in a company. |
| [`billing`](../linear-erp/backend/modules/billing.md) | Billing | 0 | 2 | Platform plans, Stripe checkout and portal, invoices, payment methods and Stripe webhooks. |
| [`invitations`](../linear-erp/backend/modules/invitations.md) | Invitations | 0 | 2 | Team member invitation issuance, acceptance and revocation. |
| [`observability`](../linear-erp/backend/modules/observability.md) | Observability | 0 | 0 | Database performance and schema health endpoints for the platform observability UI. |
| [`platformadmin`](../linear-erp/backend/modules/platformadmin.md) | Platform Admin | 0 | 12 | Cross-tenant operator functions: system health, background jobs, tenant counts, and tenant deletion, restore and erasure. |
| [`system`](../linear-erp/backend/modules/system.md) | System | 12 | 45 | Tenant provisioning and workspace settings, signup, audit logs, custom fields, document locks and the tenant IP allowlist. |

## Frontend Modules (3)

| Module | Title | Route | Pages | Backend Modules |
| --- | --- | --- | --- | --- |
| `access` | People and access | `/erp/access` | 18 | — |
| `docs` | Docs library | `/erp/docs` | 3 | — |
| `settings` | Settings | `/erp/settings` | 19 | — |

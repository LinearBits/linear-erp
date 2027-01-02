---
sidebar_position: 4
---

# Module & Public HTTP Routes

Beyond generic entity and function endpoints, the router mounts **381 explicit HTTP routes** across kernel services, module handlers, public portals, diagnostics, and platform operator endpoints.

## Public Unauthenticated & Token Routes (66)

- `GET /api/v1/public/auth/oidc/config`
- `GET /api/v1/public/booking-pages/{link}`
- `GET /api/v1/public/booking-pages/{link}/times`
- `GET /api/v1/public/campaign-mail/l/{link}/{token}`
- `GET /api/v1/public/campaign-mail/o/{token}`
- `GET /api/v1/public/customer-pages/{link}`
- `GET /api/v1/public/files/*`
- `GET /api/v1/public/interview-canvas/{token}`
- `GET /api/v1/public/interview-canvas/{token}/ws`
- `GET /api/v1/public/order-pages/{link}`
- `GET /api/v1/public/pos/device/me`
- `GET /api/v1/public/stop-emails/{secret}`
- `GET /api/v1/public/system/privacy-copies/{tenant}/{company}/{id}`
- `GET /api/v1/public/system/workspace-exports/{id}`
- `GET /api/v1/public/workflow/share/{token}`
- `GET /api/v1/public/workflow/tenants/{tenantId}/ws/{workflowId}`
- `POST /api/v1/public/auth/device-link/claim`
- `POST /api/v1/public/auth/handoff/redeem`
- `POST /api/v1/public/auth/login`
- `POST /api/v1/public/auth/mfa/enrollment/begin`
- `POST /api/v1/public/auth/mfa/enrollment/confirm`
- `POST /api/v1/public/auth/oidc/callback`
- `POST /api/v1/public/auth/oidc/mfa`
- `POST /api/v1/public/auth/refresh`
- `POST /api/v1/public/auth/session-logout`
- `POST /api/v1/public/billing/webhooks/stripe`
- `POST /api/v1/public/booking-pages/{link}`
- `POST /api/v1/public/booking-visits/cancel`
- `POST /api/v1/public/booking-visits/move`
- `POST /api/v1/public/booking-visits/times`
- `POST /api/v1/public/booking-visits/view`
- `POST /api/v1/public/customer-pages/{link}/send`
- `POST /api/v1/public/customer-visits/document`
- `POST /api/v1/public/customer-visits/leave`
- `POST /api/v1/public/customer-visits/open`
- `POST /api/v1/public/customer-visits/paid`
- `POST /api/v1/public/customer-visits/pay`
- `POST /api/v1/public/customer-visits/pdf`
- `POST /api/v1/public/customer-visits/ticket`
- `POST /api/v1/public/customer-visits/view`
- `POST /api/v1/public/demo-request`
- `POST /api/v1/public/order-pages/{link}`
- `POST /api/v1/public/order-pages/{link}/quote`
- `POST /api/v1/public/order-visits/cancel`
- `POST /api/v1/public/order-visits/paid`
- `POST /api/v1/public/order-visits/pay`
- `POST /api/v1/public/order-visits/view`
- `POST /api/v1/public/payment-webhooks/{provider}/{key}`
- `POST /api/v1/public/pos/device/cashier-bundle`
- `POST /api/v1/public/pos/device/verify`
- `POST /api/v1/public/pos/sessions/cashier-login`
- `POST /api/v1/public/pos/sessions/cashier-logout`
- `POST /api/v1/public/pos/sessions/cashier-refresh`
- `POST /api/v1/public/pos/sessions/clock`
- `POST /api/v1/public/public-settings`
- `POST /api/v1/public/shared-documents/answer`
- `POST /api/v1/public/shared-documents/paid`
- `POST /api/v1/public/shared-documents/pay`
- `POST /api/v1/public/shared-documents/pdf`
- `POST /api/v1/public/shared-documents/view`
- `POST /api/v1/public/stop-emails`
- `POST /api/v1/public/stop-emails/view`
- `POST /api/v1/public/stop-emails/{secret}`
- `POST /api/v1/public/system/web-vitals`
- `POST /api/v1/public/text-replies/{key}`
- `POST /api/v1/public/workflow/trigger/{tenantId}/workflows/{id}`

## Full Registered Route Inventory (381 Routes)

| Method | Path |
| --- | --- |
| `GET` | `/api/health` |
| `GET` | `/api/platform/pluginz` |
| `GET` | `/api/platform/tenants` |
| `GET` | `/api/v1/ai/assistant` |
| `POST` | `/api/v1/ai/assistant` |
| `POST` | `/api/v1/ai/bill` |
| `POST` | `/api/v1/ai/bill/files` |
| `POST` | `/api/v1/ai/chat` |
| `GET` | `/api/v1/ai/predictions` |
| `GET` | `/api/v1/ai/predictions/summary` |
| `POST` | `/api/v1/ai/report` |
| `POST` | `/api/v1/attachments/{entityType}/{entityId}/files` |
| `GET` | `/api/v1/attachments/{id}/file` |
| `POST` | `/api/v1/auth/admin/jwt/rotate` |
| `POST` | `/api/v1/auth/admin/oidc/config` |
| `POST` | `/api/v1/auth/change-password` |
| `POST` | `/api/v1/auth/device-link/generate` |
| `POST` | `/api/v1/auth/device-link/revoke` |
| `GET` | `/api/v1/auth/device-link/status` |
| `POST` | `/api/v1/auth/handoff` |
| `POST` | `/api/v1/auth/logout` |
| `GET` | `/api/v1/auth/me` |
| `PATCH` | `/api/v1/auth/me` |
| `POST` | `/api/v1/auth/mfa/confirm` |
| `POST` | `/api/v1/auth/mfa/disable` |
| `POST` | `/api/v1/auth/mfa/recovery-codes` |
| `POST` | `/api/v1/auth/mfa/setup` |
| `GET` | `/api/v1/auth/mfa/status` |
| `GET` | `/api/v1/auth/permission-revision` |
| `GET` | `/api/v1/auth/session-policy` |
| `POST` | `/api/v1/auth/switch-company` |
| `POST` | `/api/v1/billing/checkout` |
| `GET` | `/api/v1/billing/customer` |
| `GET` | `/api/v1/billing/invoices` |
| `GET` | `/api/v1/billing/payment-methods` |
| `GET` | `/api/v1/billing/plans` |
| `POST` | `/api/v1/billing/portal` |
| `GET` | `/api/v1/billing/subscription` |
| `GET` | `/api/v1/bootstrap/context` |
| `GET` | `/api/v1/code-revisions/pending` |
| `GET` | `/api/v1/code-revisions/revisions/{id}` |
| `POST` | `/api/v1/code-revisions/revisions/{id}/approve` |
| `POST` | `/api/v1/code-revisions/revisions/{id}/reject` |
| `POST` | `/api/v1/code-revisions/revisions/{id}/request-live-restore` |
| `GET` | `/api/v1/code-revisions/{resourceType}/{resourceId}/revisions` |
| `POST` | `/api/v1/code-revisions/{resourceType}/{resourceId}/submit` |
| `GET` | `/api/v1/companies/{companyId}/api-keys` |
| `POST` | `/api/v1/companies/{companyId}/api-keys` |
| `GET` | `/api/v1/companies/{companyId}/api-keys/scopes` |
| `DELETE` | `/api/v1/companies/{companyId}/api-keys/{keyId}` |
| `POST` | `/api/v1/companies/{companyId}/api-keys/{keyId}/roll` |
| `GET` | `/api/v1/companies/{companyId}/invitations` |
| `POST` | `/api/v1/companies/{companyId}/invitations` |
| `DELETE` | `/api/v1/companies/{companyId}/invitations/{id}` |
| `POST` | `/api/v1/companies/{companyId}/invitations/{id}/resend` |
| `GET` | `/api/v1/entities/{entityName}/` |
| `POST` | `/api/v1/entities/{entityName}/` |
| `POST` | `/api/v1/entities/{entityName}/bulk-create` |
| `POST` | `/api/v1/entities/{entityName}/bulk-delete` |
| `POST` | `/api/v1/entities/{entityName}/bulk-update` |
| `POST` | `/api/v1/entities/{entityName}/filter` |
| `GET` | `/api/v1/entities/{entityName}/lifecycle` |
| `POST` | `/api/v1/entities/{entityName}/list` |
| `GET` | `/api/v1/entities/{entityName}/schema` |
| `POST` | `/api/v1/entities/{entityName}/search` |
| `DELETE` | `/api/v1/entities/{entityName}/{id}` |
| `GET` | `/api/v1/entities/{entityName}/{id}` |
| `PATCH` | `/api/v1/entities/{entityName}/{id}` |
| `PUT` | `/api/v1/entities/{entityName}/{id}` |
| `POST` | `/api/v1/entities/{entityName}/{id}/archive` |
| `POST` | `/api/v1/entities/{entityName}/{id}/restore` |
| `GET` | `/api/v1/entities/{entityName}/{id}/revisions` |
| `POST` | `/api/v1/entities/{entityName}/{id}/rollback/{revisionId}` |
| `POST` | `/api/v1/entities/{entityName}/{id}/void` |
| `POST` | `/api/v1/export/` |
| `POST` | `/api/v1/files` |
| `POST` | `/api/v1/functions/{fn}` |
| `GET` | `/api/v1/giftcards/balance/{code}` |
| `POST` | `/api/v1/giftcards/breakage` |
| `POST` | `/api/v1/giftcards/breakage/reviewed` |
| `POST` | `/api/v1/giftcards/issue` |
| `POST` | `/api/v1/giftcards/load/{code}` |
| `GET` | `/api/v1/giftcards/outstanding` |
| `POST` | `/api/v1/giftcards/replace/{id}` |
| `POST` | `/api/v1/giftcards/reset-pin/{id}` |
| `POST` | `/api/v1/giftcards/verify` |
| `POST` | `/api/v1/integrations/core/GenerateImage` |
| `POST` | `/api/v1/integrations/core/InvokeLLM` |
| `POST` | `/api/v1/integrations/core/SendEmail` |
| `POST` | `/api/v1/integrations/core/SendSMS` |
| `POST` | `/api/v1/loyalty/award` |
| `GET` | `/api/v1/loyalty/points/{customerId}` |
| `POST` | `/api/v1/loyalty/redeem` |
| `POST` | `/api/v1/loyalty/take-back` |
| `GET` | `/api/v1/observability/index-suggestions` |
| `GET` | `/api/v1/observability/query-insights` |
| `GET` | `/api/v1/observability/query-performance` |
| `GET` | `/api/v1/platform/dlq/` |
| `DELETE` | `/api/v1/platform/dlq/{id}` |
| `POST` | `/api/v1/platform/dlq/{id}/replay` |
| `GET` | `/api/v1/platform/logging/level` |
| `PUT` | `/api/v1/platform/logging/level` |
| `GET` | `/api/v1/platform/plugins/enablement` |
| `GET` | `/api/v1/plugins/` |
| `GET` | `/api/v1/plugins/assets/status` |
| `GET` | `/api/v1/plugins/b2b/status` |
| `GET` | `/api/v1/plugins/benefits/status` |
| `GET` | `/api/v1/plugins/bookings/status` |
| `GET` | `/api/v1/plugins/commissions/status` |
| `GET` | `/api/v1/plugins/events/status` |
| `GET` | `/api/v1/plugins/forecasting/status` |
| `GET` | `/api/v1/plugins/memberships/status` |
| `GET` | `/api/v1/plugins/packs` |
| `POST` | `/api/v1/plugins/packs/{id}/apply` |
| `GET` | `/api/v1/plugins/payroll/status` |
| `GET` | `/api/v1/plugins/performance/status` |
| `GET` | `/api/v1/plugins/receiving/status` |
| `GET` | `/api/v1/plugins/recruitment/interview-canvas/sessions` |
| `POST` | `/api/v1/plugins/recruitment/interview-canvas/sessions` |
| `GET` | `/api/v1/plugins/recruitment/interview-canvas/sessions/{id}` |
| `PATCH` | `/api/v1/plugins/recruitment/interview-canvas/sessions/{id}` |
| `POST` | `/api/v1/plugins/recruitment/interview-canvas/sessions/{id}/end` |
| `POST` | `/api/v1/plugins/recruitment/interview-canvas/sessions/{id}/reopen` |
| `POST` | `/api/v1/plugins/recruitment/interview-canvas/sessions/{id}/rotate-token` |
| `POST` | `/api/v1/plugins/recruitment/interview-canvas/ws-ticket` |
| `GET` | `/api/v1/plugins/recruitment/status` |
| `GET` | `/api/v1/plugins/reservations/status` |
| `GET` | `/api/v1/plugins/returns/status` |
| `GET` | `/api/v1/plugins/rma/status` |
| `GET` | `/api/v1/plugins/scheduling/status` |
| `GET` | `/api/v1/plugins/subscriptions/status` |
| `GET` | `/api/v1/plugins/support/status` |
| `GET` | `/api/v1/plugins/ticketing/status` |
| `GET` | `/api/v1/plugins/tickets/status` |
| `GET` | `/api/v1/plugins/timesheets/status` |
| `GET` | `/api/v1/plugins/tips/status` |
| `POST` | `/api/v1/plugins/toggle/{id}` |
| `GET` | `/api/v1/plugins/training/status` |
| `GET` | `/api/v1/plugins/vendors/status` |
| `POST` | `/api/v1/pos/device/bind` |
| `POST` | `/api/v1/pos/device/unbind` |
| `GET` | `/api/v1/pos/devices` |
| `GET` | `/api/v1/pos/tenant-security` |
| `PUT` | `/api/v1/pos/tenant-security` |
| `POST` | `/api/v1/public/auth/device-link/claim` |
| `POST` | `/api/v1/public/auth/handoff/redeem` |
| `POST` | `/api/v1/public/auth/login` |
| `POST` | `/api/v1/public/auth/mfa/enrollment/begin` |
| `POST` | `/api/v1/public/auth/mfa/enrollment/confirm` |
| `POST` | `/api/v1/public/auth/oidc/callback` |
| `GET` | `/api/v1/public/auth/oidc/config` |
| `POST` | `/api/v1/public/auth/oidc/mfa` |
| `POST` | `/api/v1/public/auth/refresh` |
| `POST` | `/api/v1/public/auth/session-logout` |
| `POST` | `/api/v1/public/billing/webhooks/stripe` |
| `GET` | `/api/v1/public/booking-pages/{link}` |
| `POST` | `/api/v1/public/booking-pages/{link}` |
| `GET` | `/api/v1/public/booking-pages/{link}/times` |
| `POST` | `/api/v1/public/booking-visits/cancel` |
| `POST` | `/api/v1/public/booking-visits/move` |
| `POST` | `/api/v1/public/booking-visits/times` |
| `POST` | `/api/v1/public/booking-visits/view` |
| `GET` | `/api/v1/public/campaign-mail/l/{link}/{token}` |
| `GET` | `/api/v1/public/campaign-mail/o/{token}` |
| `GET` | `/api/v1/public/customer-pages/{link}` |
| `POST` | `/api/v1/public/customer-pages/{link}/send` |
| `POST` | `/api/v1/public/customer-visits/document` |
| `POST` | `/api/v1/public/customer-visits/leave` |
| `POST` | `/api/v1/public/customer-visits/open` |
| `POST` | `/api/v1/public/customer-visits/paid` |
| `POST` | `/api/v1/public/customer-visits/pay` |
| `POST` | `/api/v1/public/customer-visits/pdf` |
| `POST` | `/api/v1/public/customer-visits/ticket` |
| `POST` | `/api/v1/public/customer-visits/view` |
| `POST` | `/api/v1/public/demo-request` |
| `GET` | `/api/v1/public/files/*` |
| `GET` | `/api/v1/public/interview-canvas/{token}` |
| `GET` | `/api/v1/public/interview-canvas/{token}/ws` |
| `GET` | `/api/v1/public/order-pages/{link}` |
| `POST` | `/api/v1/public/order-pages/{link}` |
| `POST` | `/api/v1/public/order-pages/{link}/quote` |
| `POST` | `/api/v1/public/order-visits/cancel` |
| `POST` | `/api/v1/public/order-visits/paid` |
| `POST` | `/api/v1/public/order-visits/pay` |
| `POST` | `/api/v1/public/order-visits/view` |
| `POST` | `/api/v1/public/payment-webhooks/{provider}/{key}` |
| `POST` | `/api/v1/public/pos/device/cashier-bundle` |
| `GET` | `/api/v1/public/pos/device/me` |
| `POST` | `/api/v1/public/pos/device/verify` |
| `POST` | `/api/v1/public/pos/sessions/cashier-login` |
| `POST` | `/api/v1/public/pos/sessions/cashier-logout` |
| `POST` | `/api/v1/public/pos/sessions/cashier-refresh` |
| `POST` | `/api/v1/public/pos/sessions/clock` |
| `POST` | `/api/v1/public/public-settings` |
| `POST` | `/api/v1/public/shared-documents/answer` |
| `POST` | `/api/v1/public/shared-documents/paid` |
| `POST` | `/api/v1/public/shared-documents/pay` |
| `POST` | `/api/v1/public/shared-documents/pdf` |
| `POST` | `/api/v1/public/shared-documents/view` |
| `POST` | `/api/v1/public/stop-emails` |
| `POST` | `/api/v1/public/stop-emails/view` |
| `GET` | `/api/v1/public/stop-emails/{secret}` |
| `POST` | `/api/v1/public/stop-emails/{secret}` |
| `GET` | `/api/v1/public/system/privacy-copies/{tenant}/{company}/{id}` |
| `POST` | `/api/v1/public/system/web-vitals` |
| `GET` | `/api/v1/public/system/workspace-exports/{id}` |
| `POST` | `/api/v1/public/text-replies/{key}` |
| `GET` | `/api/v1/public/workflow/share/{token}` |
| `GET` | `/api/v1/public/workflow/tenants/{tenantId}/ws/{workflowId}` |
| `POST` | `/api/v1/public/workflow/trigger/{tenantId}/workflows/{id}` |
| `GET` | `/api/v1/status` |
| `POST` | `/api/v1/system/logs` |
| `GET` | `/api/v1/templates/partials` |
| `POST` | `/api/v1/templates/partials` |
| `POST` | `/api/v1/templates/preview` |
| `POST` | `/api/v1/templates/render` |
| `GET` | `/api/v1/templates/saved` |
| `POST` | `/api/v1/templates/saved` |
| `POST` | `/api/v1/templates/saved/import` |
| `DELETE` | `/api/v1/templates/saved/{id}` |
| `GET` | `/api/v1/templates/standard` |
| `POST` | `/api/v1/templates/validate` |
| `GET` | `/api/v1/tenants/{tenantId}/security/ip-allowlist` |
| `PUT` | `/api/v1/tenants/{tenantId}/security/ip-allowlist` |
| `PUT` | `/api/v1/users/me/developer-mode` |
| `GET` | `/api/v1/workflow/platform/feature-flags/revisions` |
| `POST` | `/api/v1/workflow/platform/feature-flags/revisions/{revisionId}/approve` |
| `POST` | `/api/v1/workflow/platform/feature-flags/revisions/{revisionId}/reject` |
| `POST` | `/api/v1/workflow/platform/feature-flags/revisions/{revisionId}/request-live-restore` |
| `POST` | `/api/v1/workflow/platform/feature-flags/submit` |
| `GET` | `/api/v1/workflow/platform/logic/catalog` |
| `GET` | `/api/v1/workflow/platform/logic/templates` |
| `POST` | `/api/v1/workflow/platform/logic/templates` |
| `DELETE` | `/api/v1/workflow/platform/logic/templates/{id}` |
| `GET` | `/api/v1/workflow/platform/logic/templates/{id}` |
| `PUT` | `/api/v1/workflow/platform/logic/templates/{id}` |
| `GET` | `/api/v1/workflow/platform/logic/templates/{id}/revisions` |
| `POST` | `/api/v1/workflow/platform/logic/templates/{id}/revisions/{revisionId}/approve` |
| `POST` | `/api/v1/workflow/platform/logic/templates/{id}/revisions/{revisionId}/reject` |
| `POST` | `/api/v1/workflow/platform/logic/templates/{id}/revisions/{revisionId}/request-live-restore` |
| `POST` | `/api/v1/workflow/platform/logic/templates/{id}/submit` |
| `GET` | `/api/v1/workflow/platform/logic/validate/{logicKey}` |
| `GET` | `/api/v1/workflow/platform/logic/{logicKey}` |
| `GET` | `/api/v1/workflow/platform/workflow/templates` |
| `POST` | `/api/v1/workflow/platform/workflow/templates` |
| `DELETE` | `/api/v1/workflow/platform/workflow/templates/{id}` |
| `GET` | `/api/v1/workflow/platform/workflow/templates/{id}` |
| `PUT` | `/api/v1/workflow/platform/workflow/templates/{id}` |
| `GET` | `/api/v1/workflow/platform/workflow/templates/{id}/revisions` |
| `POST` | `/api/v1/workflow/platform/workflow/templates/{id}/revisions/{revisionId}/approve` |
| `POST` | `/api/v1/workflow/platform/workflow/templates/{id}/revisions/{revisionId}/reject` |
| `POST` | `/api/v1/workflow/platform/workflow/templates/{id}/revisions/{revisionId}/request-live-restore` |
| `POST` | `/api/v1/workflow/platform/workflow/templates/{id}/submit` |
| `GET` | `/api/v1/workflow/templates/{id}` |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/canvas/documents` |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/canvas/templates` |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/canvas/templates` |
| `DELETE` | `/api/v1/workflow/tenants/{tenantId}/canvas/templates/{id}` |
| `PUT` | `/api/v1/workflow/tenants/{tenantId}/canvas/templates/{id}` |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/canvas/templates/{id}/instantiate` |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/catalog` |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/decision-tables` |
| `DELETE` | `/api/v1/workflow/tenants/{tenantId}/decision-tables/{id}` |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/decision-tables/{id}` |
| `PUT` | `/api/v1/workflow/tenants/{tenantId}/decision-tables/{id}` |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/decision-tables/{id}/evaluate` |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/dependencies` |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/events/stream` |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/executions` |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/executions/{id}` |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/executions/{id}/cancel` |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/executions/{id}/retry` |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/expression/functions` |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/expression/preview` |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/feature-flags/revisions` |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/feature-flags/revisions/{revisionId}/approve` |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/feature-flags/revisions/{revisionId}/reject` |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/feature-flags/revisions/{revisionId}/request-live-restore` |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/feature-flags/submit` |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/layout/evaluate` |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/logic-executions` |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/logic-executions/{id}` |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/logic-processes/runs` |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/logic-processes/{runId}` |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/logic-processes/{runId}/cancel` |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/logic-processes/{runId}/signal` |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/logic/approval-gate` |
| `PUT` | `/api/v1/workflow/tenants/{tenantId}/logic/approval-gate` |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/logic/catalog` |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/logic/places` |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/logic/revisions/pending` |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/logic/templates` |
| `DELETE` | `/api/v1/workflow/tenants/{tenantId}/logic/templates/{templateId}` |
| `PATCH` | `/api/v1/workflow/tenants/{tenantId}/logic/templates/{templateId}` |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/logic/templates/{templateId}/fork-tenant` |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/logic/templates/{templateId}/install` |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/logic/tenant-templates` |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}` |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/decision-tables` |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/decision-tables` |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/decision-tables/evaluate` |
| `PATCH` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/entity-links` |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/execute` |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/executions` |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/export` |
| `PUT` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/graph` |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/guide` |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/import` |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/platform-default` |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/process/runs` |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/process/start` |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/publish` |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/reset` |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/revisions` |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/revisions/{revisionId}/approve` |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/revisions/{revisionId}/reject` |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/revisions/{revisionId}/request-live-restore` |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/revisions/{revisionId}/restore-draft` |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/revisions/{revisionId}/withdraw` |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/simulate` |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/steps/reset` |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/submit` |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/templates` |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/try` |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/unpublish` |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/validate` |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/record-fields/{entityType}` |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/secrets/` |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/secrets/` |
| `DELETE` | `/api/v1/workflow/tenants/{tenantId}/secrets/{id}` |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/secrets/{id}` |
| `PUT` | `/api/v1/workflow/tenants/{tenantId}/secrets/{id}` |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/workflow/templates` |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/workflow/templates/{templateId}/fork-tenant` |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/workflow/tenant-templates` |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/workflows` |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/workflows` |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/workflows/execute-node` |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/workflows/from-template` |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/workflows/revisions/pending` |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/workflows/schedule/preview` |
| `DELETE` | `/api/v1/workflow/tenants/{tenantId}/workflows/{id}` |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/workflows/{id}` |
| `PUT` | `/api/v1/workflow/tenants/{tenantId}/workflows/{id}` |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/workflows/{id}/dependencies` |
| `PATCH` | `/api/v1/workflow/tenants/{tenantId}/workflows/{id}/enabled` |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/workflows/{id}/endpoint-trigger` |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/workflows/{id}/execute` |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/workflows/{id}/execute/dev` |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/workflows/{id}/publish` |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/workflows/{id}/revisions` |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/workflows/{id}/revisions/{revisionId}/approve` |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/workflows/{id}/revisions/{revisionId}/reject` |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/workflows/{id}/revisions/{revisionId}/request-live-restore` |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/workflows/{id}/revisions/{revisionId}/restore-draft` |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/workflows/{id}/revisions/{revisionId}/withdraw` |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/workflows/{id}/run-node` |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/workflows/{id}/schedule` |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/workflows/{id}/sharing` |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/workflows/{id}/sharing/collaborators` |
| `DELETE` | `/api/v1/workflow/tenants/{tenantId}/workflows/{id}/sharing/collaborators/{userId}` |
| `PUT` | `/api/v1/workflow/tenants/{tenantId}/workflows/{id}/sharing/collaborators/{userId}` |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/workflows/{id}/sharing/link` |
| `PUT` | `/api/v1/workflow/tenants/{tenantId}/workflows/{id}/sharing/visibility` |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/workflows/{id}/submit` |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/workflows/{id}/trigger-test` |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/workflows/{id}/webhook-secret` |
| `GET` | `/api/v1/workflow/types` |
| `POST` | `/api/v1/workflow/ws-ticket` |
| `GET` | `/api/v1/ws` |
| `POST` | `/api/v1/ws/ticket` |
| `GET` | `/docs` |
| `GET` | `/docs/` |
| `GET` | `/health` |
| `GET` | `/healthz` |
| `GET` | `/metrics` |
| `GET` | `/openapi.json` |
| `GET` | `/readyz` |
| `GET` | `/startupz` |
| `GET` | `/version` |
| `GET` | `/workerz` |

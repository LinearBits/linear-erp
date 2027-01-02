---
sidebar_position: 1
---

# System Module

Documentation for the `system` backend module in **linear-erp** (Platform Kernel suite).

## Overview

The `system` module is the workspace kernel coordinator: tenant/company provisioning, workspace policies, audit logs, custom field definitions, approval chains & stand-ins, document edit locks, company email/SMS/payment gateway settings, IP allowlists, workspace exports/deletions, and privacy requests.

### Core Workspace Services

- **Provisioning & Configuration (`Tenant`, `Company`, `SystemSetting`, `CompanySettings`)**: Provisions workspaces (`provisionNewTenant`) publishing `company.provisioned` so Finance, Tax, POS, and Inventory seed initial defaults. Manages `CustomFieldDefinition` schemas (`custom_fields` JSON validated across CRUD, imports, and filters), workspace sign-in rules (`tenant_erp_security`), and tenant IP allowlists.
- **Approvals, Stand-Ins & Locks (`ApprovalWorkflow`, `ApprovalChain`, `approval_stand_ins`, `document_locks`)**: Routes approval chains, supports temporary date-bounded approval stand-ins (never allowing self-approval), and prevents concurrent article/template overwrites.
- **Email, SMS, Online Payment Webhooks & GDPR Privacy**: Configures company SMTP (`saveCompanyMail`), SMS (`saveCompanyText`), online payment providers (`saveOnlinePayments`), workspace export bundles (`requestWorkspaceExport`), workspace deletion/restoration, and personal data copy/erasure requests (`PrivacyRequest`).

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `system` |
| **Suite** | Platform Kernel (`kernel`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `core` |
| **Workspace Policy** | Built-in provider / kernel service (always on) |
| **HTTP Mount** | Core (`MountAtRoot`) · custom prefix `/system` |
| **Frontend Module(s)** | None (backend/service or surfaced via parent module) |
| **Source Directory** | `backend/internal/modules/system` |

## Entities & Lifecycles

| Entity | Table | Mode | Fields | Statuses (Default) | Filter Fields | Sort Fields |
| --- | --- | --- | --- | --- | --- | --- |
| `tenant` | `tenants` | Read-only | 31 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `is_active` | `id`, `name`, `created_at`, `updated_at` |
| `company` | `companies` | Read / Write | 36 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `module` | `modules` | Read-only | 19 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `code`, `is_active`, `is_core` | `id`, `name`, `created_at`, `updated_at`, `display_order` |
| `tenantmodule` | `tenant_modules` | Read-only | 26 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `module_code`, `module_id` | `id`, `name`, `created_at`, `updated_at` |
| `auditlog` | `audit_logs` | Read-only | 48 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `user_id`, `entity_type`, `entity_id`, `entity_name`, `action`, `severity` | `id`, `name`, `created_at`, `updated_at` |
| `systemsetting` | `system_settings` | Read / Write | 20 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `category`, `setting_key`, `key` | `id`, `name`, `created_at`, `updated_at` |
| `companysettings` | `company_settings` | Read-only | 13 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `key` | `id`, `name`, `created_at`, `updated_at` |
| `entityrevisions` | `entity_revisions` | Read-only | 14 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `approvalworkflow` | `approval_workflows` | Read / Write | 22 | `pending`, `approved`, `rejected`, `cancelled` (default: `pending`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `entity_type`, `entity_id` | `id`, `name`, `created_at`, `updated_at` |
| `approvalchain` | `approval_chains` | Read / Write | 13 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `record_type`, `is_active` | `id`, `name`, `created_at`, `updated_at` |
| `notification` | `notifications` | Read / Write | 38 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `auth_user_id`, `is_read`, `priority`, `type`, `entity_type`, `entity_id` | `id`, `name`, `created_at`, `updated_at` |
| `idempotencyrecord` | `idempotency_records` | Read-only | 16 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |

## Business Functions

Invoked via `POST /api/v1/functions/<name>`:

| Function | Access | Accepted Input Fields |
| --- | --- | --- |
| `checkTenantHostAvailability` | Read-only | `host` |
| `createPrivacyRequest` | Mutating | `kind`, `note`, `person_id`, `person_kind`, `received_on` |
| `decideApprovalRequest` | Mutating | `approval_id`, `decision`, `reason` |
| `decidePrivacyRequest` | Mutating | `decision`, `id`, `reason` |
| `deleteTenantSsoConfig` | Mutating | — |
| `deleteTenantWorkspace` | Mutating | `confirmation_name` |
| `documentLocking` | Mutating | `action`, `document_id`, `document_type`, `ttl_minutes` |
| `endApprovalStandIn` | Mutating | `id` |
| `getCompanyMail` | Read-only | — |
| `getCompanyText` | Read-only | — |
| `getModuleSettings` | Read-only | `category` |
| `getMyApprovalRequests` | Read-only | `record_type`, `status` |
| `getOnlinePayments` | Read-only | — |
| `getPendingApprovals` | Read-only | `record_ids`, `record_type` |
| `getPlatformIntegrationStatus` | Read-only | — |
| `getPrivacyCopyLink` | Mutating | `id` |
| `getPrivacyRequest` | Read-only | `id` |
| `getPrivacySettings` | Read-only | — |
| `getTenantSsoConfig` | Read-only | — |
| `getTenantWorkspacePolicies` | Read-only | — |
| `getWorkspaceExportLink` | Mutating | `id` |
| `getWorkspaceSignInRules` | Read-only | — |
| `getWorkspaceUsage` | Read-only | — |
| `listApprovalStandIns` | Read-only | — |
| `listCustomFields` | Read-only | `entity`, `include_retired` |
| `listPrivacyRequests` | Read-only | `offset`, `status` |
| `listWorkspaceExports` | Read-only | — |
| `orderCustomFields` | Mutating | `entity`, `ids` |
| `provisionNewTenant` | Mutating | `country`, `currency`, `enabled_modules`, `host`, `industry`, `owner_email`, `owner_pos_pin`, `phone`, `prices_include_tax`, `sales_tax_rate`, `store_name`, `timezone` |
| `publicRegisterCustomer` | Mutating | `company_id`, `email`, `full_name`, `password`, `phone`, `turnstile_token` |
| `removeCompanyMail` | Mutating | — |
| `removeCompanyText` | Mutating | — |
| `removeOnlinePayments` | Mutating | — |
| `requestWorkspaceExport` | Mutating | — |
| `retireCustomField` | Mutating | `id`, `retired` |
| `saveApprovalStandIn` | Mutating | `approver_id`, `ends_on`, `id`, `record_types`, `stand_in_id`, `starts_on` |
| `saveCompanyMail` | Mutating | `campaign_per_day`, `from_address`, `host`, `password`, `port`, `username` |
| `saveCompanyText` | Mutating | `account_sid`, `auth_token`, `order_texts`, `per_day`, `sender`, `test_to` |
| `saveCustomField` | Mutating | `all_companies`, `entity`, `help`, `id`, `in_list`, `label`, `options`, `required`, `type` |
| `saveModuleSettings` | Mutating | `category`, `values` |
| `saveOnlinePayments` | Mutating | `live`, `pay_invoices`, `pay_orders`, `provider`, `secret_key`, `webhook_secret` |
| `savePrivacySettings` | Mutating | `answer_days`, `customer_name`, `employee_name`, `keep_names_years` |
| `updateTenantSsoConfig` | Mutating | `client_id`, `client_secret`, `domain_allowlist`, `enabled`, `issuer`, `provider_label`, `trust_provider_email` |
| `updateTenantWorkspacePolicies` | Mutating | `audit_retention_days`, `mfa_enforcement` |
| `updateWorkspaceSignInRules` | Mutating | `allowed_methods`, `max_session_hours` |

## HTTP Endpoints

| Method | Path | Access |
| --- | --- | --- |
| `POST` | `/api/v1/public/payment-webhooks/{provider}/{key}` | Public (`unauthenticated / token`) |
| `GET` | `/api/v1/public/system/privacy-copies/{tenant}/{company}/{id}` | Public (`unauthenticated / token`) |
| `POST` | `/api/v1/public/system/web-vitals` | Public (`unauthenticated / token`) |
| `GET` | `/api/v1/public/system/workspace-exports/{id}` | Public (`unauthenticated / token`) |
| `POST` | `/api/v1/public/text-replies/{key}` | Public (`unauthenticated / token`) |
| `POST` | `/api/v1/system/logs` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/tenants/{tenantId}/security/ip-allowlist` | Authenticated (`workspace / platform`) |
| `PUT` | `/api/v1/tenants/{tenantId}/security/ip-allowlist` | Authenticated (`workspace / platform`) |

## Permissions & Business Rules

- **Declared Permissions**: `approvalworkflow` (approve); `customfield` (manage); `settings` (view, configure); `tenant` (admin); `privacyrequest` (view, create, approve, export, configure)
- **Workflow Business Rules (`logic/catalog`)**:
  - `approval.route` (**Approval routing**) — Who approves a record when no approval chain covers it, by what it is, its amount and who asks. Timesheets, leave, stock counts, journals, budgets, supplier bills, payments and refunds follow it once your own version names them.

## Capabilities, Events & Tables

- **Provides**: `CapSystemLookup`
- **Requires**: `CapAuthService`, `CapAuthorization`
- **Uses (Optional)**: `CapCustomerSignup`, `CapFinanceProvisioning`, `CapHRAccounts`, `CapInventoryProvisioning`, `CapPOSProvisioning`, `CapPayrollPayslips`, `CapTaxProvisioning`, `CapWorkflowOwner`
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: `company.provisioned`
- **Subscribes Events**: None
- **Owned Tables (`erp.*`)**: `approval_chains`, `approval_stand_ins`, `approval_token_nonces`, `approval_workflows`, `audit_logs`, `audit_logs_archive`, `backup_runs`, `code_revisions`, `companies`, `company_mail_accounts`, `company_settings`, `company_text_accounts`, `company_text_days`, `custom_field_definitions`, `document_locks`, `document_sequences`, `entity_revisions`, `event_outbox`, `event_outbox_dead`, `event_outbox_deliveries`, `http_idempotency_keys`, `idempotency_records`, `inbound_webhook_deliveries`, `job_runs`, `modules`, `notifications`, `online_payment_accounts`, `online_payment_attempts`, `online_payment_events`, `online_payment_refund_jobs`, `online_payment_refunds`, `outbound_emails`, `outbound_texts`, `privacy_requests`, `privacy_settings`, `system_settings`, `tenant_erp_security`, `tenant_modules`, `tenant_oidc_secrets`, `tenant_plugin_settings`, `tenant_settings`, `tenants`, `text_stops`, `workspace_deletions`, `workspace_exports`, `workspace_mail_days`, `ws_tickets`
- **Personal Data (`PersonalData`) Tables**: `notifications`, `outbound_emails`, `outbound_texts`

---
sidebar_position: 1
---

# Authentication & Authorization Module

Documentation for the `auth` backend module in **linear-erp** (Platform Kernel suite).

## Overview

The `auth` module owns user identity, JWT/cookie session validation, multi-factor authentication (TOTP), OIDC/SSO integration, password lifecycle, custom roles, multi-role RBAC evaluation, POS cashier PIN verification, and segregation-of-duties reviews.

### Multi-Role RBAC & Access Governance

- **Embedded vs. Standalone Auth**: When embedded in LinearBits (`authMode: 'linearbits'`), browser sign-in, password changes, and OIDC/MFA are governed by the LinearBits session cookie and workspace security policies (`system` / `erpsecurity`); standalone mode serves login, refresh, MFA enrollment, and OIDC callbacks directly.
- **Up to 10 Roles per Company**: Permissions, discount limits (`generatedRoleMaxDiscountPercent`), branch restrictions (`data_scope: locations | own | company`), hidden/read-only fields (`field_permissions`), and explicit `restrictions` ("Never allow") resolve cleanly through `authcore`.
- **Segregation of Duties (`auth/duties`)**: Tracks risky permission pairs (`permission_pairs`), warns when assigning conflicting roles without blocking, and records signed-off `access_reviews` snapshots.
- **POS Cashier PINs & Manager Overrides**: Manages cashier PINs (`changeEmployeePIN`, `verifyEmployeePIN`) and supervisor/manager credential elevation (`verifyManagerCredentials`) at paired tills.

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `auth` |
| **Suite** | Platform Kernel (`kernel`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `exception` |
| **Workspace Policy** | Built-in provider / kernel service (always on) |
| **HTTP Mount** | Core (`MountAtRoot`) · custom prefix `/auth` |
| **Frontend Module(s)** | None (backend/service or surfaced via parent module) |
| **Source Directory** | `backend/internal/modules/auth` |

## Entities & Lifecycles

| Entity | Table | Mode | Fields | Statuses (Default) | Filter Fields | Sort Fields |
| --- | --- | --- | --- | --- | --- | --- |
| `user` | `workspace_members` | Read-only | 73 | default: `active` | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `email` | `id`, `name`, `created_at`, `updated_at`, `full_name` |
| `role` | `roles` | Read / Write | 33 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `is_system_role` | `id`, `name`, `created_at`, `updated_at` |
| `rolepermission` | `role_permissions` | Read-only | 7 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `userrole` | `user_roles` | Read-only | 27 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `member_id`, `is_active`, `role_id`, `role_type`, `role_name`, `base_role_type` | `id`, `name`, `created_at`, `updated_at` |
| `roletemplate` | `role_templates` | Read-only | 20 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `usersession` | `user_sessions` | Read-only | 26 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `user_id`, `is_active` | `id`, `name`, `created_at`, `updated_at` |
| `userpreference` | `user_preferences` | Read-only | 21 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `user_id` | `id`, `name`, `created_at`, `updated_at` |

## Business Functions

Invoked via `POST /api/v1/functions/<name>`:

| Function | Access | Accepted Input Fields |
| --- | --- | --- |
| `approveRoleChange` | Mutating | `from_role`, `tenant_id`, `to_role`, `user_id` |
| `assignSuperAdmin` | Mutating | `tenantId`, `userEmail`, `user_id` |
| `assignTenantAdmin` | Mutating | `tenantId`, `userEmail`, `user_id` |
| `assignUserRole` | Mutating | `approval_note`, `company_id`, `expires_at`, `is_active`, `is_default`, `role_id`, `role_type`, `scope`, `status`, `tenant_id`, `user_id`, `valid_from` (+1 more) |
| `assignUserRoles` | Mutating | `assignments` |
| `bulkUpdateUserRoles` | Mutating | `updates` |
| `changeEmployeePIN` | Mutating | `employee_id`, `new_pin`, `old_pin`, `self`, `user_id` |
| `createCustomRole` | Mutating | `base_role_type`, `data_scope`, `description`, `field_rules`, `name`, `permissions`, `restrictions` |
| `createPosStaff` | Mutating | `allowed_register_ids`, `allowed_warehouse_ids`, `badge_id`, `company_id`, `employee_id`, `full_name`, `pin`, `pos_role` |
| `createUserWithDetails` | Mutating | `avatar_url`, `badge_id`, `barcode`, `company_id`, `department_name`, `email`, `employee_id`, `employee_number`, `full_name`, `hire_date`, `mobile`, `password` (+7 more) |
| `deleteCustomRole` | Mutating | `role_id` |
| `deleteUser` | Mutating | `user_id` |
| `getAccessReview` | Read-only | — |
| `getCustomRolePermissions` | Read-only | `role_id` |
| `getMySessions` | Read-only | — |
| `getSignedAccessReview` | Read-only | `id` |
| `listBuiltInRoles` | Read-only | — |
| `listCompanyUserSessions` | Read-only | `page`, `search`, `size`, `status` |
| `listPermissionPairs` | Read-only | — |
| `listRoleAssignments` | Read-only | `page`, `role_types`, `search`, `size`, `status` |
| `listUserAccessSummaries` | Read-only | `user_ids` |
| `getPlatformUsers` | Read-only | `filters`, `page`, `query`, `size` |
| `getSetupAdminEligibility` | Read-only | — |
| `getUser` | Read-only | `user_id` |
| `getUserCompanies` | Read-only | `user_id` |
| `getUserRoles` | Read-only | `company_id`, `tenant_id`, `userId`, `user_id` |
| `getUsers` | Read-only | `across_companies`, `company_id`, `filters`, `page`, `query`, `size`, `tenant_id` |
| `previewPermissionPairs` | Read-only | `base_role_type`, `except_assignment_ids`, `permissions`, `restrictions`, `roles`, `user_id` |
| `requestPasswordReset` | Mutating | `app_url`, `email` |
| `removePermissionPair` | Mutating | `first`, `second` |
| `removePosStaff` | Mutating | `employee_id` |
| `revokeUserSessions` | Mutating | `session_ids` |
| `savePermissionPair` | Mutating | `first`, `mode`, `reason`, `second` |
| `signOffAccessReview` | Mutating | `fingerprint`, `note` |
| `revokeUserRole` | Mutating | `assignment_id` |
| `revokeUserRoles` | Mutating | `assignment_ids` |
| `resendVerificationEmail` | Mutating | `app_url`, `email` |
| `resetPasswordWithToken` | Mutating | `new_password`, `token` |
| `updateUserRoleAssignment` | Mutating | `approval_note`, `assignment_id`, `expires_at`, `is_active`, `is_default`, `role_id`, `role_type`, `status`, `valid_from`, `warehouse_ids` |
| `resetUserMFA` | Mutating | `user_id` |
| `resetUserPassword` | Mutating | `new_password`, `user_id` |
| `sendPasswordResetEmail` | Mutating | `user_id` |
| `setupAdmin` | Mutating | — |
| `trackSession` | Mutating | `action`, `company_id`, `employee_id`, `location`, `role_id`, `role_type`, `session_id`, `tenant_id`, `user_agent`, `user_id` |
| `updateCustomRolePermissions` | Mutating | `data_scope`, `field_rules`, `permissions`, `restrictions`, `role_id`, `updated_at` |
| `updatePosStaff` | Mutating | `allowed_register_ids`, `allowed_warehouse_ids`, `badge_id`, `employee_id`, `pos_role` |
| `updateUser` | Mutating | `avatar_url`, `badge_id`, `barcode`, `current_password`, `customer_id`, `department_name`, `email`, `employee_id`, `employee_number`, `full_name`, `hire_date`, `is_system_user` (+9 more) |
| `validatePermission` | Read-only | `action`, `base_role_type`, `permission`, `resource`, `resource_id`, `role`, `role_id`, `user_id` |
| `validateSecurityAction` | Read-only | `action`, `context`, `userId`, `user_id` |
| `verifyEmail` | Mutating | `token` |
| `verifyEmployeePIN` | Mutating | `approval_action`, `approval_amount`, `approval_discount_pct`, `approval_resource_id`, `approver_role_filter`, `company_id`, `employee_id`, `pin`, `register_id`, `user_id` |
| `verifyManagerCredentials` | Mutating | `approval_action`, `approval_amount`, `approval_discount_pct`, `approval_resource_id`, `approver_role_filter`, `company_id`, `email`, `mfa_code`, `password`, `register_id` |

## HTTP Endpoints

| Method | Path | Access |
| --- | --- | --- |
| `POST` | `/api/v1/auth/admin/jwt/rotate` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/auth/admin/oidc/config` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/auth/change-password` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/auth/handoff` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/auth/logout` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/auth/me` | Authenticated (`workspace / platform`) |
| `PATCH` | `/api/v1/auth/me` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/auth/mfa/confirm` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/auth/mfa/disable` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/auth/mfa/recovery-codes` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/auth/mfa/setup` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/auth/mfa/status` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/auth/permission-revision` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/auth/session-policy` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/auth/switch-company` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/public/auth/handoff/redeem` | Public (`unauthenticated / token`) |
| `POST` | `/api/v1/public/auth/login` | Public (`unauthenticated / token`) |
| `POST` | `/api/v1/public/auth/mfa/enrollment/begin` | Public (`unauthenticated / token`) |
| `POST` | `/api/v1/public/auth/mfa/enrollment/confirm` | Public (`unauthenticated / token`) |
| `POST` | `/api/v1/public/auth/oidc/callback` | Public (`unauthenticated / token`) |
| `GET` | `/api/v1/public/auth/oidc/config` | Public (`unauthenticated / token`) |
| `POST` | `/api/v1/public/auth/oidc/mfa` | Public (`unauthenticated / token`) |
| `POST` | `/api/v1/public/auth/refresh` | Public (`unauthenticated / token`) |
| `POST` | `/api/v1/public/auth/session-logout` | Public (`unauthenticated / token`) |
| `POST` | `/api/v1/public/demo-request` | Public (`unauthenticated / token`) |
| `POST` | `/api/v1/public/public-settings` | Public (`unauthenticated / token`) |
| `PUT` | `/api/v1/users/me/developer-mode` | Authenticated (`workspace / platform`) |

## Permissions & Business Rules

- **Declared Permissions**: `user` (view, create, edit, delete, admin); `role` (view, create, edit, delete); `userrole` (view); `usersession` (view); `accesscontrol` (view, manage); `employee` (view); `pos` (view)
- **Workflow Business Rules**: Supports standard `record.<entity>.<moment>` and `action.<function>` rule hooks.

## Capabilities, Events & Tables

- **Provides**: `CapAuthService`, `CapAuthorization`, `CapCompanyActing`, `CapOIDCConfig`, `CapUserLookup`, `CapUserWrite`
- **Requires**: `CapSystemLookup`
- **Uses (Optional)**: `CapHRAccounts`, `CapHRLookup`, `CapPOSPinLocks`
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: None
- **Subscribes Events**: None
- **Owned Tables (`erp.*`)**: `access_reviews`, `auth_tokens`, `auth_totp_used_steps`, `extension_storage`, `permission_pairs`, `permissions`, `role_permissions`, `role_templates`, `roles`, `user_preferences`, `user_roles`, `user_sessions`, `workspace_members`
- **Personal Data (`PersonalData`) Tables**: `access_reviews`, `user_sessions`, `workspace_members`

---
sidebar_position: 4
---

# Sessions, Workspaces & RBAC

When embedded in LinearBits, there is no separate ERP login, password prompt, or secondary JWT handoff. The LinearBits session cookie is the single root of trust.

## Session Resolution Flow

1. **Workspace Discovery (`GET /api/erp/workspaces`)**: Lists company workspaces the signed-in LinearBits account may access (`backend/internal/domains/enterprise/erpbridge`), keeping display names synchronized with `SyncPadProfile`.
2. **Scope Selection (`WorkspaceGate`)**: Selects `{ tenantId, companyId }` in `@erp-platform/api/session` (or presents workspace onboarding + standalone tools `/erp/docs` and `/erp/dev-tools` when the member belongs to zero company workspaces). Deep links like `/erp?tenant=<id>&company=<id>` switch scope directly.
3. **In-Process Claims (`backend/erp/session_auth.go`)**: Every `/api/v1/*` call sends `credentials: 'include'`, `X-Tenant-ID`, `X-Company-ID`, and `Idempotency-Key` on mutations. The Go server resolves the LinearBits session into ERP identity, company access, and effective roles (cached for 10 seconds and invalidated on workspace/role changes).
4. **Platform Operators (`/admin/erp`)**: Platform owners and delegated `erp-platform` operators access cross-tenant operator endpoints (`/api/platform/*`, `/api/v1/platform/*`) with either `view` (read-only) or `manage` (read-write) grants.

## Multi-Role & Rule Enforcement

A member may hold up to **10 roles** in a company. `authcore` evaluates them together, and `/api/v1/bootstrap/context` reports:

- `role`: Strongest active role (display label only — authorization always checks the full set).
- `roles` & `permissions`: Union of grants, with explicit `restrictions` ("Never allow") and highest-allowed discount/refund/approval limits.
- `hiddenFields` & `readOnlyFields`: Field-level rules enforced by the API and mirrored automatically by `EntityTablePage`, `EntityForm`, `RecordProperties`, and custom hooks (`useFieldShown()`, `useOwnBranches()` in `hooks/useRoleView.ts`).
- `authMode: 'linearbits'`: Locks standalone SSO, password reset, and two-step controls read-only on the Access pages (`409 managed_by_linearbits` on server), delegating workspace sign-in method and session lifetime rules to **Access → Security** (`tenant_erp_security`).

## Invitations & Public Customer Pages

- **Invitations (`/erp/accept-invite?token=`)**: Verifies the invited email matches the signed-in account's verified email, prevents privilege escalation beyond the inviter's own assignable role rank, and allows admins to renew pending/expired links (immediately revoking prior tokens).
- **No-Account Customer Pages**: `/erp/book/<link>`, `/erp/shared#<token>`, `/erp/my/<link>`, `/erp/order/<link>`, and `/erp/order/status#<token>` render in the company's name without LinearBits shell chrome (`web/src/shell/companyPage.ts`), using opaque tokens and short-lived one-time visits.

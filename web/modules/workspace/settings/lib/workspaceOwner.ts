/** Roles the server treats as running the whole workspace (`IsTenantAdminRole`). */
const WORKSPACE_OWNER_ROLES = new Set(['owner', 'admin', 'tenant_admin', 'platform_admin']);

export function ownsWorkspace(roles: readonly string[] | undefined): boolean {
  return (roles ?? []).some((role) => WORKSPACE_OWNER_ROLES.has(role.trim().toLowerCase()));
}

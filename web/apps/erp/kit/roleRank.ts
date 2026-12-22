/**
 * The rank rule the ERP applies to every grant (`backend/internal/platform/
 * rolelevel`): somebody may give, or manage a person who holds, only a role
 * ranked strictly below their own (lower number = more authority).
 */
const ROLE_RANK: Readonly<Record<string, number>> = {
  platform_admin: 0,
  setup_admin: 0,
  owner: 1,
  tenant_admin: 1,
  admin: 1,
  company_admin: 2,
  manager: 3,
  kb_admin: 3,
  supervisor: 4,
  inventory_manager: 4,
  kb_editor: 4,
  accountant: 5,
  cashier: 5,
  pos_cashier: 5,
  pos_user: 5,
  sales_rep: 5,
  kb_author: 5,
  kb_reviewer: 5,
  inventory_clerk: 6,
  inventory_staff: 6,
  employee: 7,
  read_only: 7,
  viewer: 7,
  customer: 8,
};

const UNRANKED = 999;

function rank(role: string | undefined): number {
  return ROLE_RANK[(role ?? '').trim().toLowerCase()] ?? UNRANKED;
}

/** Whether `caller` may grant `target` (rolelevel.CanAssign). */
export function canGrantRole(caller: string | undefined, target: string): boolean {
  const targetRank = rank(target);
  if (targetRank >= UNRANKED) return false;
  if ((caller ?? '').trim().toLowerCase() === 'platform_admin') return true;
  const callerRank = rank(caller);
  return callerRank < UNRANKED && callerRank < targetRank;
}

/** Whether `caller` ranks above somebody holding `target`; a custom role is left to the server. */
export function outranksRole(caller: string | undefined, target: string): boolean {
  return rank(target) >= UNRANKED || canGrantRole(caller, target);
}

/** Whether `role` administers every company of the workspace (`IsTenantAdminRole`). */
export function managesEveryCompany(role: string | undefined): boolean {
  return rank(role) <= 1;
}

/** Whether `role` holds every permission of its company already. */
export function administersCompany(role: string | undefined): boolean {
  return rank(role) <= 2;
}

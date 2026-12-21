import type { ErpRecord } from '@erp/kit/entity';
import { currentTerminalBearerToken } from '@erp-platform/api/session';
import { fetchPosUsers } from './posRegisterApi';
import { fetchTerminalCashiers, type TerminalCashier } from './terminalAuth';

/** What a person may do at a till, lowest first (the PIN sign-in's role tiers). */
export type TillTier = 'cashier' | 'supervisor' | 'admin';

const ADMIN_ROLES = new Set([
  'platform_admin',
  'company_admin',
  'tenant_admin',
  'admin',
  'pos_admin',
]);
const APPROVER_ROLES = new Set(['manager', 'supervisor', 'pos_supervisor']);

/** The till tier of an account role, an HR till role or a PIN sign-in tier. */
export function tillTier(role: unknown): TillTier {
  const key = String(role ?? '')
    .trim()
    .toLowerCase();
  if (ADMIN_ROLES.has(key)) return 'admin';
  return APPROVER_ROLES.has(key) ? 'supervisor' : 'cashier';
}

const ROLE_NAMES: Readonly<Record<string, string>> = {
  cashier: 'Cashier',
  pos_cashier: 'Cashier',
  sales_rep: 'Sales',
  inventory_staff: 'Stock clerk',
  inventory_clerk: 'Stock clerk',
  inventory_manager: 'Stock manager',
  supervisor: 'Supervisor',
  pos_supervisor: 'Supervisor',
  manager: 'Manager',
};

/** The role in the words of a shop: never a code such as `pos_admin`. */
export function tillRoleName(role: unknown): string {
  const key = String(role ?? '')
    .trim()
    .toLowerCase();
  if (ADMIN_ROLES.has(key)) return 'Admin';
  return ROLE_NAMES[key] ?? 'Cashier';
}

/** What to call a person on a paired terminal: a custom role by its own name. */
export function terminalRoleName(
  staff: Pick<TerminalCashier, 'roleTier' | 'role' | 'roleName'>,
): string {
  return staff.roleName || tillRoleName(staff.role || staff.roleTier);
}

export interface TillStaffMember {
  readonly employeeId: string;
  readonly userId: string;
  readonly name: string;
  readonly role: string;
  readonly tier: TillTier;
  readonly hasPin: boolean;
}

export function tillStaffMember(row: ErpRecord): TillStaffMember {
  const read = (key: string) => (typeof row[key] === 'string' ? row[key].trim() : '');
  const role = read('pos_role');
  return {
    employeeId: read('id'),
    userId: read('user_id'),
    name:
      read('full_name') ||
      [read('first_name'), read('last_name')].filter(Boolean).join(' ') ||
      'Unnamed',
    role,
    tier: tillTier(role),
    hasPin: row['has_pin'] === true,
  };
}

/**
 * Who can approve with a PIN at this till: supervisors and above who set one.
 * A paired terminal lists the staff of its own register; a signed-in till, the
 * company's till staff.
 */
export async function fetchTillApprovers(
  signal?: AbortSignal,
): Promise<
  readonly { readonly employeeId: string; readonly name: string; readonly role: string }[]
> {
  if (currentTerminalBearerToken()) {
    return (await fetchTerminalCashiers())
      .filter((s) => s.employeeId && tillTier(s.roleTier) !== 'cashier')
      .map((s) => ({ employeeId: s.employeeId, name: s.fullName, role: terminalRoleName(s) }));
  }
  return (await fetchPosUsers(signal))
    .map(tillStaffMember)
    .filter((s) => s.hasPin && s.userId && s.employeeId && s.tier !== 'cashier')
    .map((s) => ({ employeeId: s.employeeId, name: s.name, role: tillRoleName(s.role) }));
}

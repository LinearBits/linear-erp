import type { ErpRecord } from '@erp/kit/entity';
import { formatRoleToken, heldRoleName } from '@erp/kit/roleAccess';
import { canGrantRole, outranksRole } from '@erp/kit/roleRank';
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
  readonly employeeNumber: string;
  readonly role: string;
  readonly tier: TillTier;
  readonly hasPin: boolean;
  /** An account made for the till: no ERP sign-in, and its role is set here. */
  readonly tillOnly: boolean;
  readonly isYou: boolean;
  /** When wrong PINs stop keeping them out; null while they may sign in. */
  readonly lockedUntil: string | null;
  readonly badgeId: string;
  readonly lastSignIn: string;
  /** Empty is every location, or register. */
  readonly warehouseIds: readonly string[];
  readonly registerIds: readonly string[];
  /** Every role their ERP account holds here, the strongest first. */
  readonly accountRoles: readonly string[];
}

const ids = (value: unknown): readonly string[] =>
  Array.isArray(value) ? value.filter((id): id is string => typeof id === 'string' && !!id) : [];

/** Role names as `getPosUsers` lists them for the account behind a till sign-in. */
function accountRoleNames(value: unknown): readonly string[] {
  if (!Array.isArray(value)) return [];
  const names = (value as Record<string, unknown>[]).map((role) => {
    const type = typeof role?.['role_type'] === 'string' ? role['role_type'].toLowerCase() : '';
    const name = typeof role?.['role_name'] === 'string' ? role['role_name'] : '';
    return heldRoleName(type, name, ids(role?.['warehouse_ids']).length, (code) =>
      ADMIN_ROLES.has(code) || ROLE_NAMES[code] ? tillRoleName(code) : formatRoleToken(code),
    );
  });
  return [...new Set(names.filter(Boolean))];
}

function nameFromEmail(email: string): string {
  const local = email.split('@')[0]?.trim() ?? '';
  if (!local) return '';
  return local
    .split(/[._-]+/)
    .filter(Boolean)
    .map((part) => part[0]!.toUpperCase() + part.slice(1))
    .join(' ');
}

export function tillStaffMember(row: ErpRecord, now: number = Date.now()): TillStaffMember {
  const read = (key: string) => (typeof row[key] === 'string' ? row[key].trim() : '');
  const lockedUntil = read('pin_locked_until');
  const role = read('pos_role');
  return {
    employeeId: read('id'),
    userId: read('user_id'),
    name:
      read('full_name') ||
      [read('first_name'), read('last_name')].filter(Boolean).join(' ') ||
      nameFromEmail(read('email')) ||
      'Unnamed',
    employeeNumber: read('employee_number'),
    role,
    tier: tillTier(role),
    hasPin: row['has_pin'] === true,
    tillOnly: row['till_only'] === true,
    isYou: row['is_you'] === true,
    lockedUntil: Date.parse(lockedUntil) > now ? lockedUntil : null,
    badgeId: read('badge_id'),
    lastSignIn: read('last_pos_login_at'),
    warehouseIds: ids(row['allowed_warehouse_ids']),
    registerIds: ids(row['allowed_register_ids']),
    accountRoles: accountRoleNames(row['roles']),
  };
}

/** A role somebody may be given at the till, and the account role it stands for. */
const TILL_ROLES = [
  {
    value: 'cashier',
    accountRole: 'cashier',
    hint: 'Sells and takes returns; anything bigger needs an approval.',
  },
  {
    value: 'supervisor',
    accountRole: 'supervisor',
    hint: 'Approves what a cashier may not do alone.',
  },
  { value: 'manager', accountRole: 'manager', hint: 'Approves larger discounts and refunds.' },
  { value: 'pos_admin', accountRole: 'company_admin', hint: 'No limits at the till.' },
] as const;

export interface TillRole {
  readonly value: string;
  readonly label: string;
  readonly hint: string;
}

/** The till roles `caller` may give: those ranked below their own. */
export function grantableTillRoles(caller: string | undefined): readonly TillRole[] {
  return TILL_ROLES.filter((r) => canGrantRole(caller, r.accountRole)).map((r) => ({
    value: r.value,
    label: tillRoleName(r.value),
    hint: r.hint,
  }));
}

/**
 * Why `caller` may not change this person's till access, as the server will
 * answer; null when they may.
 */
export function whyNotManaged(caller: string | undefined, member: TillStaffMember): string | null {
  if (member.isYou) return 'This is you. Change your own PIN on your Me page.';
  return outranksRole(caller, member.role)
    ? null
    : 'Only somebody with a higher role than theirs can change this.';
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

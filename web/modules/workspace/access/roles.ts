import { humanize } from '@erp/kit/entity';
import { heldRoleName } from '@erp/kit/roleAccess';
import { canGrantRole } from '@erp/kit/roleRank';

export { administersCompany, canGrantRole, managesEveryCompany } from '@erp/kit/roleRank';

/** Company roles a person can be given; who may give them is `@erp/kit/roleRank`. */
export interface CompanyRole {
  readonly value: string;
  readonly label: string;
  readonly hint: string;
}

const COMPANY_ROLES: readonly CompanyRole[] = [
  {
    value: 'company_admin',
    label: 'Admin',
    hint: 'Runs the company: settings, people, and every app.',
  },
  { value: 'manager', label: 'Manager', hint: 'Approves discounts, voids, and leave.' },
  { value: 'supervisor', label: 'Supervisor', hint: 'Oversees the till and the floor.' },
  { value: 'accountant', label: 'Accountant', hint: 'Books, invoices, and reports.' },
  { value: 'inventory_manager', label: 'Stock manager', hint: 'Products, stock, and purchasing.' },
  { value: 'cashier', label: 'Cashier', hint: 'Sells at the till, takes returns.' },
  { value: 'sales_rep', label: 'Sales rep', hint: 'Customers, quotations, and orders.' },
  { value: 'inventory_staff', label: 'Stock clerk', hint: 'Receives and counts stock.' },
  {
    value: 'employee',
    label: 'Employee',
    hint: 'Clocks in and sees their own shifts, leave, and payslips. No company records.',
  },
  { value: 'viewer', label: 'Viewer', hint: 'Sees everything, changes nothing.' },
];

export function grantableRoles(caller: string | undefined): readonly CompanyRole[] {
  return COMPANY_ROLES.filter((role) => canGrantRole(caller, role.value));
}

const EXTRA_LABELS: Readonly<Record<string, string>> = {
  owner: 'Owner',
  tenant_admin: 'Workspace admin',
  admin: 'Workspace admin',
  platform_admin: 'Platform admin',
  read_only: 'Read only',
  pos_cashier: 'Cashier',
};

export function roleLabel(role: string): string {
  const key = role.trim().toLowerCase();
  return COMPANY_ROLES.find((r) => r.value === key)?.label ?? EXTRA_LABELS[key] ?? humanize(key);
}

/** A role somebody holds, by the names this app gives the built-in ones. */
export function heldRoleLabel(roleType: string, roleName: string, branches = 0): string {
  return heldRoleName(roleType, roleName, branches, roleLabel);
}

export interface PermissionLine {
  readonly resource: string;
  /** Granted actions, or `['all']` for every action. */
  readonly actions: readonly string[];
}

function grantedActions(value: unknown): string[] {
  if (value === true) return ['all'];
  if (Array.isArray(value)) return value.filter((v): v is string => typeof v === 'string');
  if (value && typeof value === 'object') {
    const entries = Object.entries(value as Record<string, unknown>).filter(([, v]) => v === true);
    if (entries.some(([action]) => action === '*' || action === 'admin')) return ['all'];
    return entries.map(([action]) => action);
  }
  return [];
}

/**
 * A role's grants as one line per resource. Reads the shapes the ERP stores:
 * `{ resource: { action: true } }`, `{ resource: ['view'] }`, and
 * `[{ resource, action, granted }]` rows (custom roles).
 */
export function summarizePermissions(raw: unknown): PermissionLine[] {
  let value = raw;
  if (typeof value === 'string') {
    try {
      value = JSON.parse(value) as unknown;
    } catch {
      return [];
    }
  }
  const byResource = new Map<string, Set<string>>();
  const add = (resource: string, actions: readonly string[]) => {
    if (!resource || actions.length === 0) return;
    let set = byResource.get(resource);
    if (!set) byResource.set(resource, (set = new Set()));
    for (const action of actions) set.add(action);
  };
  if (Array.isArray(value)) {
    for (const row of value as unknown[]) {
      if (!row || typeof row !== 'object') continue;
      const entry = row as Record<string, unknown>;
      if (entry['granted'] === false) continue;
      const resource = typeof entry['resource'] === 'string' ? entry['resource'] : '';
      const action = typeof entry['action'] === 'string' ? entry['action'] : '';
      add(resource, action ? [action === '*' ? 'all' : action] : []);
    }
  } else if (value && typeof value === 'object') {
    for (const [resource, grant] of Object.entries(value as Record<string, unknown>)) {
      add(resource, grantedActions(grant));
    }
  }
  return [...byResource.entries()]
    .map(([resource, actions]) => ({
      resource,
      actions: actions.has('all') ? ['all'] : [...actions].sort(),
    }))
    .sort((a, b) =>
      a.resource === '*' ? -1 : b.resource === '*' ? 1 : a.resource.localeCompare(b.resource),
    );
}

export function resourceLabel(resource: string): string {
  return resource === '*' ? 'Everything' : humanize(resource);
}

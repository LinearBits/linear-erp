import { formatRoleToken } from '@erp/kit/roleAccess';
import type { RuleOption } from './ruleFields';

/** The roles every company has, by the names the team page gives them. */
export const BUILT_IN_ROLES: readonly RuleOption[] = [
  { value: 'company_admin', label: 'Admin' },
  { value: 'manager', label: 'Manager' },
  { value: 'supervisor', label: 'Supervisor' },
  { value: 'accountant', label: 'Accountant' },
  { value: 'inventory_manager', label: 'Stock manager' },
  { value: 'cashier', label: 'Cashier' },
  { value: 'sales_rep', label: 'Sales rep' },
  { value: 'inventory_staff', label: 'Stock clerk' },
  { value: 'employee', label: 'Employee' },
  { value: 'viewer', label: 'Viewer' },
];

/** A role's name in the spelling rules compare roles in: "Store manager" is `store_manager`. */
export const roleCode = (name: string): string => name.trim().toLowerCase().replaceAll(' ', '_');

export function roleLabel(role: string, roles: readonly RuleOption[] = BUILT_IN_ROLES): string {
  const code = roleCode(role);
  return roles.find((option) => roleCode(option.value) === code)?.label ?? formatRoleToken(role);
}

/** The roles named in an answer: `manager, store_manager`. */
export const splitRoles = (value: string): string[] =>
  value
    .split(',')
    .map((role) => role.trim())
    .filter(Boolean);

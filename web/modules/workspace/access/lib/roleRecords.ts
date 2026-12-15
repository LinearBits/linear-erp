import { humanize, type ErpRecord } from '@erp/kit/entity';

/** A trimmed string field, or `''` for anything else. */
export function text(value: unknown): string {
  return typeof value === 'string' ? value.trim() : '';
}

/** A role's display name: its name, else its role name, else its humanized code. */
export function roleName(role: ErpRecord): string {
  return text(role['name']) || text(role['role_name']) || humanize(text(role['role_code']));
}

/** A role LinearBits ships, as opposed to one the workspace made. */
export function isSystemRole(role: ErpRecord): boolean {
  return role['is_system_role'] === true;
}

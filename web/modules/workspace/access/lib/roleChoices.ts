import { useMemo } from 'react';
import type { ErpRecord } from '@erp/kit/entity';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { canGrantRole, grantableRoles, roleLabel } from '../roles';
import { needsBranches } from './roleRules';

/** A role somebody may be given: a built-in one, or one the workspace made. */
export interface RoleChoice {
  /** `type:cashier` for a built-in role, `id:<role id>` for a custom one. */
  readonly key: string;
  readonly label: string;
  readonly hint: string;
  readonly roleType: string;
  /** Empty for a built-in role. */
  readonly roleId: string;
  /** The role works only in branches chosen for each person who holds it. */
  readonly needsBranches: boolean;
}

/** Why `roles` cannot be given with these branches, or null when they can. */
export function missingBranches(
  roles: readonly (RoleChoice | undefined)[],
  branches: readonly string[],
): string | null {
  const asks = roles.find((r) => r?.needsBranches);
  return asks && branches.length === 0
    ? `${asks.label} works only in the branches you choose. Tick at least one.`
    : null;
}

/** The fields every endpoint that gives a role reads it from. */
export function roleGrant(choice: RoleChoice): {
  readonly role_type: string;
  readonly role_id?: string;
} {
  return {
    role_type: choice.roleType,
    ...(choice.roleId ? { role_id: choice.roleId } : {}),
  };
}

export function sameList(a: readonly string[], b: readonly string[]): boolean {
  return a.length === b.length && a.every((v) => b.includes(v));
}

export interface RoleChoices {
  readonly builtIn: readonly RoleChoice[];
  readonly custom: readonly RoleChoice[];
  /** The custom roles could not be read; the built-in ones still can be given. */
  readonly customError: string | null;
  readonly find: (key: string) => RoleChoice | undefined;
}

/** The roles `callerRole` may give, read while `open`. */
export function useRoleChoices(open: boolean, callerRole: string | undefined): RoleChoices {
  const builtIn = useMemo(
    () =>
      grantableRoles(callerRole).map((r): RoleChoice => ({
        key: `type:${r.value}`,
        label: r.label,
        hint: r.hint,
        roleType: r.value,
        roleId: '',
        needsBranches: false,
      })),
    [callerRole],
  );
  const stored = useErpResource(open ? 'access:assignments:custom-roles' : null, async (signal) => {
    const page = await listEntities('Role', {
      page: 1,
      size: 100,
      sort: 'name',
      fields: ['id', 'name', 'base_role_type', 'is_system_role', 'is_active', 'data_scope'],
      signal,
    });
    return page.items
      .filter((r: ErpRecord) => r['is_system_role'] !== true && r['is_active'] !== false)
      .map((r: ErpRecord): RoleChoice => {
        const roleType = String(r['base_role_type'] ?? '').toLowerCase();
        return {
          key: `id:${String(r.id ?? '')}`,
          label: String(r['name'] ?? 'Custom role'),
          hint: `A custom role, on ${roleLabel(roleType)}.`,
          roleType,
          roleId: String(r.id ?? ''),
          needsBranches: needsBranches(r['data_scope']),
        };
      })
      .filter((r) => r.roleId);
  });
  return useMemo(() => {
    const custom = (stored.data ?? []).filter((r) => canGrantRole(callerRole, r.roleType));
    return {
      builtIn,
      custom,
      customError: stored.error ?? null,
      find: (key: string) => [...builtIn, ...custom].find((r) => r.key === key),
    };
  }, [builtIn, callerRole, stored.data, stored.error]);
}

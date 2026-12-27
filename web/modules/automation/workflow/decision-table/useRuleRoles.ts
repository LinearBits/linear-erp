import { useMemo } from 'react';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import type { RuleOption } from '../lib/ruleFields';
import { BUILT_IN_ROLES, roleCode } from '../lib/ruleRoles';

/** The company's roles: the ones every company has, and its own when they may be read. */
export function useRuleRoles(): readonly RuleOption[] {
  const can = useErpCan();
  const own = useErpResource(can('roles:view') ? 'entity:Role:rule-roles' : null, (signal) =>
    listEntities('Role', {
      size: 100,
      sort: 'name',
      fields: ['id', 'name', 'is_system_role', 'is_active'],
      signal,
    }),
  );
  const items = own.data?.items;
  return useMemo(() => {
    const added = (items ?? [])
      .filter((role) => role['is_system_role'] !== true && role['is_active'] !== false)
      .map((role) => String(role['name'] ?? ''))
      .filter((name) => name !== '')
      .map((name) => ({ value: roleCode(name), label: name }))
      .filter((role) => !BUILT_IN_ROLES.some((known) => known.value === role.value));
    return added.length > 0 ? [...BUILT_IN_ROLES, ...added] : BUILT_IN_ROLES;
  }, [items]);
}

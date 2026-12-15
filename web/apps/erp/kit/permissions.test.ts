import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import {
  canAccessPermission,
  RBAC_ACTION_ALIASES,
  RBAC_RESOURCE_ALIASES,
  registerRbacAliases,
} from '@linearbits/sdk';
import { GENERATED_ACTION_ALIASES } from '@linearbits/erp-shared/shared/rbac/actionAliases.generated';
import { GENERATED_RESOURCE_ALIASES } from '@linearbits/erp-shared/apps/tenants/src/domains/auth/runtime/resources.generated';

registerRbacAliases({
  resources: GENERATED_RESOURCE_ALIASES,
  actions: GENERATED_ACTION_ALIASES,
});

const catalog = readFileSync(
  new URL(
    '../../../../backend/internal/platform/authcore/rbac_catalog.generated.go',
    import.meta.url,
  ),
  'utf8',
);

function goMap(name: string): Record<string, string> {
  const body =
    new RegExp(`var ${name} = map\\[string\\]string\\{([\\s\\S]*?)\\n\\}`).exec(catalog)?.[1] ?? '';
  return Object.fromEntries(
    [...body.matchAll(/"([^"]+)":\s*"([^"]+)"/g)].map((m) => [m[1]!, m[2]!]),
  );
}

describe('ERP RBAC aliases', () => {
  it('mirror the backend catalog exactly', () => {
    expect(GENERATED_RESOURCE_ALIASES).toEqual(goMap('generatedResourceAliases'));
    expect(GENERATED_ACTION_ALIASES).toEqual(goMap('generatedActionAliases'));
    expect(RBAC_RESOURCE_ALIASES).toEqual(goMap('generatedResourceAliases'));
    expect(RBAC_ACTION_ALIASES).toMatchObject(goMap('generatedActionAliases'));
  });

  it('resolve frontend resource and action names to the canonical bootstrap rows', () => {
    const perms = { tipentries: { view: true, edit: true }, invoice: { view: true, edit: false } };
    expect(canAccessPermission(perms, 'tip_entries:view')).toBe(true);
    expect(canAccessPermission(perms, 'tip_entries:update')).toBe(true);
    expect(canAccessPermission(perms, 'invoices:view')).toBe(true);
    expect(canAccessPermission(perms, 'invoices:update')).toBe(false);
    expect(canAccessPermission(perms, 'invoices:read')).toBe(true);
  });
});

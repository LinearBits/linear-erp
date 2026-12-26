import { describe, expect, it } from 'vitest';
import {
  canGrantRole,
  grantableRoles,
  managesEveryCompany,
  roleLabel,
  summarizePermissions,
} from './roles';

describe('role grants', () => {
  it('follows the ERP rank rule: strictly below the caller', () => {
    expect(canGrantRole('tenant_admin', 'company_admin')).toBe(true);
    expect(canGrantRole('company_admin', 'company_admin')).toBe(false);
    expect(canGrantRole('admin', 'company_admin')).toBe(true);
    expect(canGrantRole('manager', 'cashier')).toBe(true);
    expect(canGrantRole('cashier', 'manager')).toBe(false);
    expect(canGrantRole('viewer', 'cashier')).toBe(false);
    expect(canGrantRole('platform_admin', 'company_admin')).toBe(true);
    expect(canGrantRole(undefined, 'viewer')).toBe(false);
  });

  it('offers an owner every company role and a manager only the ones below', () => {
    expect(grantableRoles('owner').map((r) => r.value)).toContain('company_admin');
    expect(grantableRoles('manager').map((r) => r.value)).not.toContain('manager');
    expect(grantableRoles('manager').map((r) => r.value)).toEqual(
      expect.arrayContaining(['employee', 'viewer']),
    );
    expect(grantableRoles('employee')).toEqual([]);
  });

  it('labels roles', () => {
    expect(roleLabel('inventory_staff')).toBe('Stock clerk');
    expect(roleLabel('tenant_admin')).toBe('Workspace admin');
    expect(roleLabel('kb_editor')).toBe('Kb editor');
  });
});

describe('permission summary', () => {
  it('reads a resource → action map, with wildcards as full access', () => {
    expect(
      summarizePermissions({
        sales: { view: true, edit: true, delete: false },
        '*': { view: true, admin: true },
      }),
    ).toEqual([
      { resource: '*', actions: ['all'] },
      { resource: 'sales', actions: ['edit', 'view'] },
    ]);
  });

  it('reads custom-role grant rows and JSON text', () => {
    expect(
      summarizePermissions([
        { resource: 'customers', action: 'view', granted: true },
        { resource: 'customers', action: 'delete', granted: false },
        { resource: 'invoices', action: 'create', granted: true },
      ]),
    ).toEqual([
      { resource: 'customers', actions: ['view'] },
      { resource: 'invoices', actions: ['create'] },
    ]);
    expect(summarizePermissions('{"pos":["access","view"]}')).toEqual([
      { resource: 'pos', actions: ['access', 'view'] },
    ]);
    expect(summarizePermissions('not json')).toEqual([]);
  });
});

describe('managesEveryCompany', () => {
  it('is the workspace owner and tenant admins only', () => {
    for (const role of ['owner', 'tenant_admin', 'admin', 'platform_admin']) {
      expect(managesEveryCompany(role)).toBe(true);
    }
    for (const role of ['company_admin', 'manager', 'cashier', undefined, 'unknown']) {
      expect(managesEveryCompany(role)).toBe(false);
    }
  });
});

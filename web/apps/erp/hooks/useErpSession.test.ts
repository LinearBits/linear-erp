import { describe, expect, it } from 'vitest';
import { canAccessPermission } from '@linearbits/sdk';
import type { ErpBootstrap } from '@erp-platform/api/client';
import type { ErpSessionState } from '@erp-platform/api/session';
import { erpPermissionGate, gateAllows, useErpCan } from './useErpSession';

const ready: ErpSessionState = {
  status: 'ready',
  selection: { tenantId: 't1', companyId: 'c1' },
  epoch: 1,
};

function bootstrap(permissions: ErpBootstrap['permissions']): ErpBootstrap {
  return { enabledModules: new Set(), companies: [], permissions, role: 'cashier' };
}

describe('useErpSession', () => {
  it('registers the ERP permission aliases without the /erp router shell', () => {
    expect(useErpCan).toBeTypeOf('function');
    expect(canAccessPermission({ employee: { view: true } }, 'employees:view')).toBe(true);
    expect(canAccessPermission({ invoice: { view: false } }, 'invoices:view')).toBe(false);
  });

  it('grants nothing while an open workspace’s permissions load or after they failed', () => {
    // useErpBootstrap has no data both while it loads and when it failed.
    const gate = erpPermissionGate(ready, undefined);
    expect(gate).toBe('none');
    expect(gateAllows(gate, 'invoices:delete')).toBe(false);
    // A screen that names no permission is still shown.
    expect(gateAllows(gate, undefined)).toBe(true);
  });

  it('hides nothing for an older tenant whose bootstrap has no permission payload', () => {
    const gate = erpPermissionGate(ready, bootstrap(null));
    expect(gate).toBe('all');
    expect(gateAllows(gate, 'invoices:delete')).toBe(true);
  });

  it('checks the loaded permissions', () => {
    const gate = erpPermissionGate(ready, bootstrap({ invoice: { view: true } }));
    expect(gateAllows(gate, 'invoices:view')).toBe(true);
    expect(gateAllows(gate, 'invoices:delete')).toBe(false);
  });

  it('leaves personal mode (no company workspace) to module access', () => {
    expect(erpPermissionGate({ status: 'idle' }, undefined)).toBe('all');
  });
});

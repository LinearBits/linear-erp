/**
 * @vitest-environment happy-dom
 */
import { afterEach, describe, expect, it } from 'vitest';
import type { ErpWorkspaceSummary } from './bridgeApi';
import { pickInitialWorkspace } from './initialWorkspace';

const workspace = (tenantId: string, companies: string[], host?: string): ErpWorkspaceSummary => ({
  tenantId,
  tenantName: tenantId,
  host,
  erpUserId: `u-${tenantId}`,
  email: 'a@example.com',
  role: 'manager',
  defaultCompanyId: companies[0],
  companies: companies.map((id) => ({ id, name: id }) as ErpWorkspaceSummary['companies'][number]),
  enabledModules: [],
});

const list = [workspace('t1', ['c1', 'c2'], 'alpha-shop'), workspace('t2', ['c3'], 'beta-shop')];

afterEach(() => window.localStorage.clear());

describe('pickInitialWorkspace', () => {
  it('opens a deep-linked workspace and company first', () => {
    expect(pickInitialWorkspace(list, 'pad-1', '?tenant=t1&company=c2')).toEqual({
      tenantId: 't1',
      companyId: 'c2',
    });
  });

  it('opens the primary workspace without a link or a remembered one', () => {
    expect(pickInitialWorkspace(list, 'pad-1', '')).toEqual({ tenantId: 't1', companyId: 'c1' });
    expect(pickInitialWorkspace([], 'pad-1', '')).toBeNull();
  });

  it('ignores any legacy personal sentinel and connects to the primary workspace', () => {
    window.localStorage.setItem(
      'linear-erp:workspace:v1',
      JSON.stringify({ tenantId: '__personal__', padUserId: 'pad-1' }),
    );
    expect(pickInitialWorkspace(list, 'pad-1', '')).toEqual({ tenantId: 't1', companyId: 'c1' });
    expect(pickInitialWorkspace(list, 'pad-1', '?tenant=t2')).toEqual({ tenantId: 't2' });
  });

  it('selects the workspace matching a live wildcard subdomain before remembered storage', () => {
    window.localStorage.setItem(
      'linear-erp:workspace:v1',
      JSON.stringify({ tenantId: 't1', companyId: 'c1', padUserId: 'pad-1' }),
    );
    expect(
      pickInitialWorkspace(list, 'pad-1', '', 'beta-shop.linearbits.com', 'linearbits.com'),
    ).toEqual({ tenantId: 't2', companyId: 'c3' });
    expect(pickInitialWorkspace(list, 'pad-1', '', 'beta-shop.localhost')).toEqual({
      tenantId: 't2',
      companyId: 'c3',
    });
  });

  it('selects the matching company inside a shared tenant from its company host subdomain', () => {
    const shared: ErpWorkspaceSummary[] = [
      {
        tenantId: 'lb',
        tenantName: 'LinearBits',
        host: 'noor',
        erpUserId: 'u-lb',
        email: 'admin@linearbits.com',
        role: 'tenant_admin',
        defaultCompanyId: 'noor-co',
        companies: [
          { id: 'noor-co', name: 'Noor Shop', host: 'noor' },
          { id: 'totsy-co', name: 'Totsy Joy', host: 'totsyjoy' },
        ],
        enabledModules: [],
      },
    ];
    expect(
      pickInitialWorkspace(shared, 'pad-1', '', 'noor.linearbits.com', 'linearbits.com'),
    ).toEqual({ tenantId: 'lb', companyId: 'noor-co' });
    expect(
      pickInitialWorkspace(shared, 'pad-1', '', 'totsyjoy.linearbits.com', 'linearbits.com'),
    ).toEqual({ tenantId: 'lb', companyId: 'totsy-co' });
    expect(pickInitialWorkspace(shared, 'pad-1', '', 'totsyjoy.localhost')).toEqual({
      tenantId: 'lb',
      companyId: 'totsy-co',
    });
  });
});

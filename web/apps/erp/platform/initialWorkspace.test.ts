/**
 * @vitest-environment happy-dom
 */
import { afterEach, describe, expect, it } from 'vitest';
import { enterPersonalWorkspace } from '@erp-platform/api/session';
import type { ErpWorkspaceSummary } from './bridgeApi';
import { pickInitialWorkspace } from './initialWorkspace';

const workspace = (tenantId: string, companies: string[]): ErpWorkspaceSummary => ({
  tenantId,
  tenantName: tenantId,
  erpUserId: `u-${tenantId}`,
  email: 'a@example.com',
  role: 'manager',
  defaultCompanyId: companies[0],
  companies: companies.map((id) => ({ id, name: id }) as ErpWorkspaceSummary['companies'][number]),
  enabledModules: [],
});

const list = [workspace('t1', ['c1', 'c2']), workspace('t2', ['c3'])];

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

  it('stays in Personal Mode when the account chose it', () => {
    enterPersonalWorkspace('pad-1');
    expect(pickInitialWorkspace(list, 'pad-1', '')).toBeNull();
    expect(pickInitialWorkspace(list, 'pad-1', '?tenant=t2')).toEqual({ tenantId: 't2' });
  });
});

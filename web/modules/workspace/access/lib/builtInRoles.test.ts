import { beforeEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({ call: vi.fn() }));
vi.mock('@erp-platform/api/client', () => ({ callErpFunction: mocks.call, listEntities: vi.fn() }));

import { loadBuiltInRoles } from './builtInRoles';
import { loadBaseRoles } from './roleTemplates';

const signal = new AbortController().signal;

describe('built-in roles', () => {
  beforeEach(() => {
    mocks.call.mockResolvedValue([
      { role_type: 'supervisor', permissions: { sale: ['create', 'view'] } },
      { role_type: 'viewer', permissions: { '*': ['view'] } },
    ]);
  });

  it('reads what each one allows from the server, not from stored rows', async () => {
    expect(await loadBuiltInRoles(signal)).toEqual([
      { code: 'supervisor', lines: [{ resource: 'sale', actions: ['create', 'view'] }] },
      { code: 'viewer', lines: [{ resource: '*', actions: ['view'] }] },
    ]);
    expect(mocks.call).toHaveBeenCalledWith('listBuiltInRoles', {}, signal);
  });

  it('gives a template the role it is compared with', async () => {
    const base = await loadBaseRoles(signal);
    expect([...base.keys()]).toEqual(['supervisor', 'viewer']);
    expect(base.get('supervisor')?.has('sale')).toBe(true);
  });
});

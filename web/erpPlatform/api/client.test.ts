// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  callErpFunction,
  createEntity,
  erpPlatformRequest,
  fetchEntitiesById,
  fetchErpBootstrap,
  listEntities,
  updateEntity,
} from './client';
import {
  connectErpWorkspace,
  currentSessionOwner,
  getErpSessionState,
  readStoredSelection,
  resetErpSession,
  resetErpSessionForTests,
} from './session';

type Call = { path: string; init: RequestInit };

function pathOf(input: RequestInfo | URL): string {
  const url = new URL(String(input), 'http://api.test');
  return `${url.pathname}${url.search}`;
}

function installFetch(handler: (path: string, init: RequestInit) => Response | Promise<Response>) {
  const calls: Call[] = [];
  vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
    const call = { path: pathOf(input), init: init ?? {} };
    calls.push(call);
    return handler(call.path, call.init);
  });
  return calls;
}

function header(init: RequestInit, name: string): string | null {
  return new Headers(init.headers).get(name);
}

function body(call: Call | undefined): Record<string, unknown> {
  return JSON.parse(String(call?.init.body ?? '{}')) as Record<string, unknown>;
}

beforeEach(() => {
  window.localStorage.clear();
  resetErpSessionForTests();
});

afterEach(() => {
  vi.restoreAllMocks();
  resetErpSessionForTests();
});

describe('ERP session', () => {
  it('opens a workspace directly over the Pad cookie without any SSO handoff, and remembers it per account', () => {
    const calls = installFetch(() => new Response(null, { status: 500 }));
    connectErpWorkspace({ tenantId: 't1', companyId: 'c1' }, 'pad-user-1');

    expect(calls).toEqual([]);
    expect(getErpSessionState()).toMatchObject({
      status: 'ready',
      selection: { tenantId: 't1', companyId: 'c1' },
    });
    expect(currentSessionOwner()).toBe('pad-user-1');
    expect(readStoredSelection('pad-user-1')).toEqual({ tenantId: 't1', companyId: 'c1' });
    expect(readStoredSelection('someone-else')).toBeNull();
  });

  it('switches workspace and ends cleanly on account change', async () => {
    connectErpWorkspace({ tenantId: 't1' }, 'pad-user-1');
    connectErpWorkspace({ tenantId: 't2' }, 'pad-user-1');
    expect(getErpSessionState()).toMatchObject({
      status: 'ready',
      selection: { tenantId: 't2' },
    });

    resetErpSession();
    expect(currentSessionOwner()).toBeNull();
    expect(getErpSessionState()).toEqual({ status: 'idle' });
    await expect(listEntities('Customer')).rejects.toMatchObject({ status: 401 });
  });
});

describe('ERP client', () => {
  it('looks ids up in chunks the server serves whole', async () => {
    const calls = installFetch((_path, init) => {
      const ids = (JSON.parse(String(init.body)) as { filters: { id: { $in: string[] } } }).filters
        .id.$in;
      return Response.json(ids.map((id) => ({ id })));
    });
    connectErpWorkspace({ tenantId: 't1', companyId: 'c1' }, 'pad-user-1');
    const ids = Array.from({ length: 250 }, (_, i) => `p${i}`);
    const rows = await fetchEntitiesById('Product', [...ids, 'p0']);
    expect(rows.map((r) => r['id'])).toEqual(ids);
    expect(calls.map((c) => body(c)['size'])).toEqual([100, 100, 50]);
  });

  it('lists through /filter with Pad cookie credentials, scope headers, and no Bearer token', async () => {
    const calls = installFetch(() =>
      Response.json({
        data: {
          items: [{ id: 'r1', full_name: 'Amira' }],
          total: 41,
          page: 2,
          size: 20,
          has_more: true,
          count_mode: 'exact',
        },
      }),
    );
    connectErpWorkspace({ tenantId: 't1', companyId: 'c1' }, 'pad-user-1');
    const page = await listEntities('Customer', {
      page: 2,
      size: 20,
      q: ' ami ',
      sort: '-created_at',
      filter: { status: 'active' },
      fields: ['id', 'full_name'],
    });

    expect(page).toEqual({
      items: [{ id: 'r1', full_name: 'Amira' }],
      total: 41,
      page: 2,
      size: 20,
      hasMore: true,
    });
    const list = calls.at(-1)!;
    expect(list.path).toBe('/api/v1/entities/Customer/filter');
    expect(list.init.method).toBe('POST');
    expect(list.init.credentials).toBe('include');
    expect(body(list)).toMatchObject({
      filters: { status: 'active' },
      page: 2,
      size: 20,
      q: 'ami',
      sort: '-created_at',
      fields: ['id', 'full_name'],
      response_mode: 'paginated',
    });
    expect(header(list.init, 'Authorization')).toBeNull();
    expect(header(list.init, 'X-Tenant-ID')).toBe('t1');
    expect(header(list.init, 'X-Company-ID')).toBe('c1');
    expect(header(list.init, 'Idempotency-Key')).toBeNull();
  });

  it('gives a company its own fields beside the record’s and sends them back together', async () => {
    const calls = installFetch(() =>
      Response.json({ data: { items: [{ id: 'r1', custom_fields: { area: 'North' } }] } }),
    );
    connectErpWorkspace({ tenantId: 't1', companyId: 'c1' }, 'pad-user-1');
    const page = await listEntities('Customer', {
      filter: { 'custom_fields.area': { $contains: 'nor' } },
      fields: ['id', 'custom_fields.area', 'custom_fields.floor'],
    });
    expect(page.items).toEqual([{ id: 'r1', 'custom_fields.area': 'North' }]);
    expect(body(calls.at(-1))).toMatchObject({
      filters: { 'custom_fields.area': { $contains: 'nor' } },
      fields: ['id', 'custom_fields'],
    });

    await createEntity('Customer', {
      full_name: 'Omar',
      custom_fields: {},
      'custom_fields.area': 'South',
    });
    expect(body(calls.at(-1))).toMatchObject({
      full_name: 'Omar',
      custom_fields: { area: 'South' },
    });
    await updateEntity('Customer', 'r1', { 'custom_fields.floor': null });
    expect(body(calls.at(-1))['custom_fields']).toEqual({ floor: null });
  });

  it('attaches Idempotency-Key on writes and rejects stale results after workspace switch', async () => {
    let release: (() => void) | null = null;
    const calls = installFetch((path) => {
      if (path === '/api/v1/entities/Customer') {
        return Response.json({ data: { id: 'new-1', full_name: 'Omar' } }, { status: 201 });
      }
      return new Promise<Response>((resolve) => {
        release = () => resolve(Response.json({ data: { items: [] } }));
      });
    });
    connectErpWorkspace({ tenantId: 't1' }, 'pad-user-1');
    const created = await createEntity('Customer', { full_name: 'Omar' });
    expect(created).toEqual({ id: 'new-1', full_name: 'Omar' });
    expect(header(calls[0]!.init, 'Idempotency-Key')).toBeTruthy();

    const pending = listEntities('Order');
    await vi.waitFor(() => expect(release).not.toBeNull());
    connectErpWorkspace({ tenantId: 't2' }, 'pad-user-1');
    release!();
    await expect(pending).rejects.toMatchObject({ code: 'workspace_changed' });
  });

  it('keeps the Idempotency-Key a caller gives a function, so a second send runs it once', async () => {
    const calls = installFetch(() => Response.json({ data: { ok: true } }));
    connectErpWorkspace({ tenantId: 't1' }, 'pad-user-1');
    await callErpFunction('issueTicket', {}, undefined, { idempotencyKey: 'k-1' });
    await callErpFunction('issueTicket', {});
    expect(header(calls[0]!.init, 'Idempotency-Key')).toBe('k-1');
    expect(header(calls[1]!.init, 'Idempotency-Key')).toMatch(/.{20,}/);
  });

  it('sends the version an edit started from and allows unscoped platform calls', async () => {
    const calls = installFetch(() => Response.json({ data: { id: 'r1' } }));
    connectErpWorkspace({ tenantId: 't1' }, 'pad-user-1');
    await updateEntity('Customer', 'r1', { phone: '+20' }, '2026-11-28T10:00:00Z');
    expect(body(calls.at(-1))).toEqual({ phone: '+20', __if_updated_at: '2026-11-28T10:00:00Z' });

    await erpPlatformRequest('/api/platform/tenants', { method: 'GET' });
    const platCall = calls.at(-1)!;
    expect(platCall.path).toBe('/api/platform/tenants');
    expect(header(platCall.init, 'X-Tenant-ID')).toBeNull();
    expect(header(platCall.init, 'X-Auth-Surface')).toBe('platform');

    await erpPlatformRequest('/api/v1/functions/platformSetTenantActive', {
      method: 'POST',
      tenantId: 't2',
      body: { tenant_id: 't2', active: false },
    });
    const scopedPlatCall = calls.at(-1)!;
    expect(header(scopedPlatCall.init, 'X-Tenant-ID')).toBe('t2');
    expect(header(scopedPlatCall.init, 'X-Auth-Surface')).toBe('platform');
  });

  it('surfaces ERP problem details and calls functions with their payload', async () => {
    installFetch((path) => {
      if (path === '/api/v1/functions/payoutTips') return Response.json({ data: { paid: 3 } });
      return Response.json(
        { error: { message: 'Insufficient permissions', code: 'FORBIDDEN' } },
        { status: 403 },
      );
    });
    connectErpWorkspace({ tenantId: 't1' }, 'pad-user-1');
    await expect(callErpFunction('payoutTips', { method: 'cash' })).resolves.toEqual({ paid: 3 });
    await expect(listEntities('Payroll')).rejects.toMatchObject({
      status: 403,
      code: 'FORBIDDEN',
      message: 'Insufficient permissions',
    });
  });

  it('reads tenant enablement from bootstrap plugins (both id spellings), not the module catalog', async () => {
    const calls = installFetch(() =>
      Response.json({
        data: {
          modules: [{ id: 'uuid-1', code: 'tips', is_active: true }],
          plugins: [
            { id: 'sales', enabled: true, core: true },
            { id: 'finance', enabled: true },
            { id: 'edge_functions', enabled: true, shopRole: 'provider' },
            { id: 'tips', enabled: false },
          ],
          companies: [
            {
              company_id: 'c1',
              company_name: 'Nile Coffee',
              currency: 'EGP',
              timezone: 'Africa/Cairo',
              is_default: true,
            },
            { company_id: 'c2', company_name: 'Old', archived: true },
          ],
          effectivePermissions: { '*': { view: true } },
        },
      }),
    );
    connectErpWorkspace({ tenantId: 't1' }, 'pad-user-1');
    const bootstrap = await fetchErpBootstrap();
    expect(calls[0]?.path).toBe('/api/v1/bootstrap/context');
    expect([...bootstrap.enabledModules].sort()).toEqual([
      'accounting',
      'edge_functions',
      'finance',
      'sales',
    ]);
    expect(bootstrap.companies).toEqual([
      {
        id: 'c1',
        name: 'Nile Coffee',
        currency: 'EGP',
        timezone: 'Africa/Cairo',
        isDefault: true,
      },
    ]);
    expect(bootstrap.permissions).toEqual({ '*': { view: true } });
  });
});

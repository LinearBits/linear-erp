import { afterEach, describe, expect, it, vi } from 'vitest';
import {
  archiveEntity,
  createEntity,
  fetchEntitiesById,
  getEntityLifecycle,
  listEntities,
} from './client';
import {
  askErpAi,
  browsePlatformEntity,
  checkTenantHostAvailability,
  decidePlatformFeatureFlagRevision,
  exportErpEntities,
  fetchActiveAnnouncements,
  fetchErpOpenApiSpec,
  fetchPlatformEnablementMatrix,
  fetchPlatformFeatureFlagRevisions,
  fetchPlatformTenants,
  fetchPlatformUsers,
  fetchTenantBillingOverview,
  openBillingPortal,
  previewErpTemplate,
  provisionNewTenant,
  replayPlatformDlqEntry,
  savePlatformAnnouncement,
  setPlatformTenantModuleEnabled,
  startBillingCheckout,
  submitPlatformFeatureFlags,
  togglePlatformPlugin,
  updatePlatformUser,
  updateTenantIpAllowlist,
  validateErpTemplate,
} from './platformApi';
import { connectErpWorkspace, resetErpSession } from './session';

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

describe('platformApi', () => {
  afterEach(() => {
    resetErpSession();
    vi.restoreAllMocks();
  });

  it('keeps the all-tenant enablement request and supports a scoped catalog read', async () => {
    const override = { tenant_id: 't-1', module_code: 'knowledge_management', enabled: false };
    const catalogEntry = {
      ...override,
      plugin_id: 'knowledge',
      title: 'Knowledge',
      can_toggle: true,
    };
    const fetchSpy = vi
      .spyOn(globalThis, 'fetch')
      .mockResolvedValueOnce(jsonResponse({ data: [override] }))
      .mockResolvedValueOnce(jsonResponse({ data: [catalogEntry] }));

    await expect(fetchPlatformEnablementMatrix()).resolves.toEqual([override]);
    await expect(fetchPlatformEnablementMatrix(undefined, 't-1')).resolves.toEqual([catalogEntry]);
    const [summaryUrl] = fetchSpy.mock.calls[0]!;
    const [tenantUrl, request] = fetchSpy.mock.calls[1]!;
    expect(summaryUrl).toContain('/api/v1/platform/plugins/enablement');
    expect(summaryUrl).not.toContain('tenant_id');
    expect(tenantUrl).toContain('/api/v1/platform/plugins/enablement?tenant_id=t-1');
    expect((request?.headers as Headers).has('X-Tenant-ID')).toBe(false);
  });

  it('mutates only a toggleable scoped entry and uses its canonical plugin ID', async () => {
    const override = { tenant_id: 't-1', module_code: 'knowledge_management', enabled: false };
    const entry = { ...override, plugin_id: 'knowledge', title: 'Knowledge', can_toggle: true };
    const fetchSpy = vi
      .spyOn(globalThis, 'fetch')
      .mockResolvedValueOnce(jsonResponse({ enabled: true }));

    await expect(setPlatformTenantModuleEnabled(override, true)).rejects.toThrow(
      'cannot be changed',
    );
    await expect(
      setPlatformTenantModuleEnabled({ ...entry, can_toggle: false }, true),
    ).rejects.toThrow('cannot be changed');
    await setPlatformTenantModuleEnabled(entry, true);
    expect(fetchSpy).toHaveBeenCalledOnce();
    const [toggleUrl, request] = fetchSpy.mock.calls[0]!;
    expect(toggleUrl).toContain('/api/v1/plugins/toggle/knowledge');
    expect(JSON.parse(String(request?.body))).toEqual({ enabled: true });
    const headers = request?.headers as Headers;
    expect(headers.get('X-Tenant-ID')).toBe('t-1');
    expect(headers.has('X-Company-ID')).toBe(false);
  });

  it('rejects malformed entity lists and accepts a real empty list', async () => {
    connectErpWorkspace({ tenantId: 't-1', companyId: 'c-1' }, 'pad-1');
    vi.spyOn(globalThis, 'fetch')
      .mockResolvedValueOnce(jsonResponse({ data: { total: 8 } }))
      .mockResolvedValueOnce(jsonResponse({ data: { items: [], total: 0 } }));

    await expect(listEntities('Customer')).rejects.toMatchObject({ code: 'invalid_response' });
    await expect(listEntities('Customer')).resolves.toMatchObject({ items: [], total: 0 });
  });

  it('looks records up by id including archived ones', async () => {
    connectErpWorkspace({ tenantId: 't-1', companyId: 'c-1' }, 'pad-1');
    const fetchSpy = vi
      .spyOn(globalThis, 'fetch')
      .mockResolvedValueOnce(jsonResponse({ data: [{ id: 'cu-1', name: 'Archived Co' }] }));

    await expect(fetchEntitiesById('Customer', ['cu-1'])).resolves.toEqual([
      { id: 'cu-1', name: 'Archived Co' },
    ]);
    const body = JSON.parse(String(fetchSpy.mock.calls[0]?.[1]?.body));
    expect(body.filters).toEqual({ id: { $in: ['cu-1'] }, include_archived: true });
  });

  it('leaves the matches uncounted when asked, and names the columns of a lookup', async () => {
    connectErpWorkspace({ tenantId: 't-1', companyId: 'c-1' }, 'pad-1');
    const pending = (items: unknown[]) =>
      jsonResponse({
        data: {
          items,
          total: 0,
          total_pending: true,
          has_more: items.length === 2,
          page: 3,
          size: 2,
        },
      });
    const fetchSpy = vi
      .spyOn(globalThis, 'fetch')
      .mockResolvedValueOnce(pending([{ id: 'a' }, { id: 'b' }]))
      .mockResolvedValueOnce(pending([]))
      .mockResolvedValueOnce(jsonResponse({ data: { items: [{ id: 'a' }], total: 9 } }))
      .mockResolvedValueOnce(jsonResponse({ data: [{ id: 'cu-1', full_name: 'Amira' }] }));
    const params = { page: 3, size: 2, countMode: 'pending' } as const;

    await expect(listEntities('Customer', params)).resolves.toMatchObject({
      total: 6,
      hasMore: true,
    });
    await expect(listEntities('Customer', params)).resolves.toMatchObject({
      total: 0,
      hasMore: false,
    });
    await expect(listEntities('Customer')).resolves.toMatchObject({ total: 9 });
    await fetchEntitiesById('Customer', ['cu-1'], undefined, ['full_name']);

    const bodies = fetchSpy.mock.calls.map((call) => JSON.parse(String(call[1]?.body)));
    expect(bodies.map((b) => b.count_mode)).toEqual(['pending', 'pending', 'exact', undefined]);
    expect(bodies[3].fields).toEqual(['full_name']);
  });

  it('reads the matches per value of a column, unless the server left values out', async () => {
    connectErpWorkspace({ tenantId: 't-1', companyId: 'c-1' }, 'pad-1');
    const answer = (total_groups: number) =>
      jsonResponse({
        data: { items: [], total: 5, group_counts: { open: 3, closed: 2 }, total_groups },
      });
    const fetchSpy = vi
      .spyOn(globalThis, 'fetch')
      .mockResolvedValueOnce(answer(2))
      .mockResolvedValueOnce(answer(3));

    await expect(listEntities('SalesOrder', { groupBy: 'status' })).resolves.toMatchObject({
      total: 5,
      groupCounts: { open: 3, closed: 2 },
    });
    const partial = await listEntities('SalesOrder', { groupBy: 'status' });
    expect(partial.groupCounts).toBeUndefined();
    expect(JSON.parse(String(fetchSpy.mock.calls[0]?.[1]?.body))).toMatchObject({
      group_by: 'status',
      include_items: false,
      count_mode: 'exact',
    });
  });

  it('reads entity lifecycle policy and archives the record in the selected company', async () => {
    connectErpWorkspace({ tenantId: 't-1', companyId: 'c-1' }, 'pad-1');
    const policy = { can_delete: false, archivable: true };
    const fetchSpy = vi
      .spyOn(globalThis, 'fetch')
      .mockResolvedValueOnce(jsonResponse({ data: policy }))
      .mockResolvedValueOnce(jsonResponse({ data: { archived: true } }));

    await expect(getEntityLifecycle('Customer')).resolves.toEqual(policy);
    await archiveEntity('Customer', 'customer/one');

    const [read, archive] = fetchSpy.mock.calls;
    expect(read?.[0]).toContain('/api/v1/entities/Customer/lifecycle');
    expect(read?.[1]?.method).toBe('GET');
    expect(archive?.[0]).toContain('/api/v1/entities/Customer/customer%2Fone/archive');
    expect(archive?.[1]?.method).toBe('POST');
    const headers = archive?.[1]?.headers as Headers;
    expect(headers.get('X-Tenant-ID')).toBe('t-1');
    expect(headers.get('X-Company-ID')).toBe('c-1');
    expect(headers.has('Idempotency-Key')).toBe(true);
    expect(headers.get('Content-Type')).toBe('application/json');
  });

  it("creates a record under the caller's retry key, else a fresh one each time", async () => {
    connectErpWorkspace({ tenantId: 't-1', companyId: 'c-1' }, 'pad-1');
    const fetchSpy = vi
      .spyOn(globalThis, 'fetch')
      .mockImplementation(async () => jsonResponse({ data: { id: 'p-1' } }));

    await createEntity('Payment', { amount: 5 }, 'retry-key-1');
    await createEntity('Payment', { amount: 5 }, 'retry-key-1');
    await createEntity('Payment', { amount: 5 });
    await createEntity('Payment', { amount: 5 });

    const keys = fetchSpy.mock.calls.map((call) =>
      (call[1]?.headers as Headers).get('Idempotency-Key'),
    );
    expect(keys[0]).toBe('retry-key-1');
    expect(keys[1]).toBe('retry-key-1');
    expect(keys[2]).toBeTruthy();
    expect(keys[3]).toBeTruthy();
    expect(keys[2]).not.toBe(keys[3]);
  });

  it('calls unscoped platform endpoints with credentials include and no tenant header', async () => {
    const fetchSpy = vi
      .spyOn(globalThis, 'fetch')
      .mockResolvedValueOnce(jsonResponse([{ id: 't1', name: 'Acme' }]))
      .mockResolvedValueOnce(jsonResponse({ ok: true }));

    const tenants = await fetchPlatformTenants();
    expect(tenants).toEqual([{ id: 't1', name: 'Acme' }]);
    const firstOpts = fetchSpy.mock.calls[0]?.[1];
    expect(firstOpts?.credentials).toBe('include');
    const firstHeaders = firstOpts?.headers as Headers;
    expect(firstHeaders.has('X-Tenant-ID')).toBe(false);

    await replayPlatformDlqEntry('dlq-1');
    expect(fetchSpy.mock.calls[1]?.[0]).toContain('/api/v1/platform/dlq/dlq-1/replay');
    const secondOpts = fetchSpy.mock.calls[1]?.[1];
    expect(secondOpts?.method).toBe('POST');
    expect((secondOpts?.headers as Headers).has('Idempotency-Key')).toBe(true);
  });

  it('posts export requests, template preview/validate, AI chat, and fetches OpenAPI', async () => {
    connectErpWorkspace({ tenantId: 't-1', companyId: 'c-1' }, 'pad-1');
    const fetchSpy = vi
      .spyOn(globalThis, 'fetch')
      .mockResolvedValueOnce(
        new Response('id,name\n1,Widget\n', {
          status: 200,
          headers: { 'Content-Type': 'text/csv; charset=utf-8' },
        }),
      )
      .mockResolvedValueOnce(jsonResponse({ data: { valid: true } }))
      .mockResolvedValueOnce(jsonResponse({ data: { html: '<h1>Hi</h1>' } }))
      .mockResolvedValueOnce(
        jsonResponse({ data: { text: 'Use FIFO costing.', model: 'm', provider: 'gemini' } }),
      )
      .mockResolvedValueOnce(jsonResponse({ openapi: '3.0.3', paths: { '/api/v1/status': {} } }));

    const exp = await exportErpEntities({ entity_name: 'Product', format: 'csv' });
    expect(exp.filename).toBe('product-export.csv');
    expect(exp.content).toBe('id,name\n1,Widget\n');
    expect(exp.mimeType).toBe('text/csv;charset=utf-8');

    const val = await validateErpTemplate({ content: '<p>{{name}}</p>' });
    expect(val.valid).toBe(true);

    const prev = await previewErpTemplate({ category: 'invoice', content: '<p>{{name}}</p>' });
    expect(prev.html).toBe('<h1>Hi</h1>');

    const ai = await askErpAi({
      messages: [{ role: 'user', content: 'How does costing work?' }],
    });
    // The route decodes `{ messages }` strictly and answers in a `{ data }` envelope.
    expect(ai.text).toBe('Use FIFO costing.');
    expect(JSON.parse(String(fetchSpy.mock.calls[3]?.[1]?.body))).toEqual({
      messages: [{ role: 'user', content: 'How does costing work?' }],
    });

    const spec = await fetchErpOpenApiSpec();
    expect(spec['openapi']).toBe('3.0.3');
    expect(fetchSpy).toHaveBeenCalledTimes(5);
  });

  it('supports platform users, tenant provisioning, feature flag revisions, and plugin toggles', async () => {
    const fetchSpy = vi
      .spyOn(globalThis, 'fetch')
      .mockResolvedValueOnce(jsonResponse({ data: [{ id: 'u-1', email: 'op@test.io' }] }))
      .mockResolvedValueOnce(jsonResponse({ data: { available: true, host: 'spicehouse' } }))
      .mockResolvedValueOnce(jsonResponse({ data: { tenant_id: 't-new' } }))
      .mockResolvedValueOnce(
        jsonResponse({
          revisions: [
            {
              id: 'rev-1',
              status: 'published',
              revisionNumber: 4,
              changeSummary: 'Enable returns',
              content: { pos_returns: true },
            },
          ],
        }),
      )
      .mockResolvedValueOnce(jsonResponse({ id: 'rev-2' }))
      .mockResolvedValueOnce(jsonResponse({ ok: true }))
      .mockResolvedValueOnce(jsonResponse({ enabled: true }));

    const users = await fetchPlatformUsers();
    expect(users).toHaveLength(1);
    expect(users[0]?.email).toBe('op@test.io');

    const host = await checkTenantHostAvailability('spicehouse');
    expect(host.available).toBe(true);

    const provisioned = await provisionNewTenant({
      store_name: 'Spice House',
      host: 'spicehouse',
      owner_email: 'owner@example.com',
    });
    expect(provisioned['tenant_id']).toBe('t-new');
    // The operator names the workspace's owner; it never owns it itself.
    expect(JSON.parse(String(fetchSpy.mock.calls[2]?.[1]?.body))).toMatchObject({
      owner_email: 'owner@example.com',
    });

    const revs = await fetchPlatformFeatureFlagRevisions('t-1');
    expect(revs).toEqual([
      {
        id: 'rev-1',
        status: 'published',
        version: 4,
        change_summary: 'Enable returns',
        flags: { pos_returns: true },
      },
    ]);
    expect(fetchSpy.mock.calls[3]?.[0]).toContain(
      '/api/v1/workflow/tenants/t-1/feature-flags/revisions',
    );

    await submitPlatformFeatureFlags({ pos_returns: true }, 'Enable returns', 't-1');
    expect(fetchSpy.mock.calls[4]?.[0]).toContain(
      '/api/v1/workflow/tenants/t-1/feature-flags/submit',
    );

    await decidePlatformFeatureFlagRevision('rev-2', 'approve', 't-1');
    expect(fetchSpy.mock.calls[5]?.[0]).toContain('/revisions/rev-2/approve');

    await togglePlatformPlugin('pos', true, 't-1');
    expect(fetchSpy.mock.calls[6]?.[0]).toContain('/api/v1/plugins/toggle/pos');
    expect(fetchSpy).toHaveBeenCalledTimes(7);
  });

  it('sends backend-compatible payloads for announcements, IP allowlist, billing, and scoped platform tools', async () => {
    connectErpWorkspace({ tenantId: 't-1', companyId: 'c-1' }, 'pad-1');
    const fetchSpy = vi
      .spyOn(globalThis, 'fetch')
      .mockResolvedValueOnce(jsonResponse({ id: 'ann-1', title: 'Notice', message: 'Maintenance' }))
      .mockResolvedValueOnce(
        jsonResponse([{ id: 'ann-1', title: 'Notice', message: 'Maintenance' }]),
      )
      .mockResolvedValueOnce(
        jsonResponse({
          data: { allowed_cidrs: ['10.0.0.1/32'], enforce_on_web: true, enforce_on_api: false },
        }),
      )
      .mockResolvedValueOnce(jsonResponse({ data: { url: 'https://checkout.stripe.test/s' } }))
      .mockResolvedValueOnce(jsonResponse({ data: { url: 'https://billing.stripe.test/p' } }))
      .mockResolvedValueOnce(jsonResponse({ data: { items: [{ id: 'p-1' }], total: 1 } }))
      .mockResolvedValueOnce(jsonResponse({ csv: 'id\np-1' }));

    await savePlatformAnnouncement({
      title: 'Notice',
      message: 'Maintenance',
      severity: 'warning',
      action_url: 'https://status.linearbits.com',
    });
    const annReq = fetchSpy.mock.calls[0]?.[1];
    expect(JSON.parse(String(annReq?.body))).toEqual({
      title: 'Notice',
      message: 'Maintenance',
      severity: 'warning',
      action_url: 'https://status.linearbits.com',
    });

    const activeAnn = await fetchActiveAnnouncements();
    expect(activeAnn[0]?.message).toBe('Maintenance');

    const allowlist = await updateTenantIpAllowlist('t-1', {
      allowed_cidrs: ['10.0.0.1/32'],
      enforce_on_web: true,
      enforce_on_api: false,
    });
    expect(allowlist.enforce_on_web).toBe(true);

    const checkout = await startBillingCheckout('pro');
    expect(checkout.url).toContain('checkout.stripe.test');
    const checkoutBody = JSON.parse(String(fetchSpy.mock.calls[3]?.[1]?.body)) as Record<
      string,
      unknown
    >;
    expect(checkoutBody['plan_code']).toBe('pro');
    expect(checkoutBody['cycle']).toBe('monthly');
    expect(String(checkoutBody['success_url'])).toMatch(/^https?:\/\//);

    const portal = await openBillingPortal('https://app.linearbits.test/erp/settings');
    expect(portal.url).toContain('billing.stripe.test');
    expect(JSON.parse(String(fetchSpy.mock.calls[4]?.[1]?.body))).toEqual({
      return_url: 'https://app.linearbits.test/erp/settings',
    });

    const browsed = await browsePlatformEntity('Product', 1, 10, undefined, 't-2');
    expect(browsed.total).toBe(1);
    const browseHeaders = new Headers(fetchSpy.mock.calls[5]?.[1]?.headers);
    expect(browseHeaders.get('X-Tenant-ID')).toBe('t-2');
    expect(browseHeaders.get('X-Auth-Surface')).toBe('platform');

    const exported = await exportErpEntities({ entity_name: 'Product', format: 'csv' }, undefined, {
      tenantId: 't-2',
      platform: true,
    });
    expect(exported.content).toContain('p-1');
    const exportHeaders = new Headers(fetchSpy.mock.calls[6]?.[1]?.headers);
    expect(exportHeaders.get('X-Tenant-ID')).toBe('t-2');
    expect(exportHeaders.get('X-Auth-Surface')).toBe('platform');
  });

  it('switches a user off by status, and lists a suspended user as inactive', async () => {
    const fetchSpy = vi
      .spyOn(globalThis, 'fetch')
      .mockResolvedValueOnce(jsonResponse({ data: { user: { id: 'u-1' } } }))
      .mockResolvedValueOnce(
        jsonResponse({
          data: {
            users: [
              { id: 'u-1', is_active: true, status: 'suspended' },
              { id: 'u-2', is_active: true, status: 'active' },
              { id: 'u-3', is_active: false, status: 'active' },
              { id: 'u-4' },
            ],
          },
        }),
      );

    await updatePlatformUser({ user_id: 'u-1', status: 'suspended' });
    expect(JSON.parse(String(fetchSpy.mock.calls[0]?.[1]?.body))).toEqual({
      user_id: 'u-1',
      status: 'suspended',
    });
    const users = await fetchPlatformUsers();
    expect(users.map((user) => user.is_active)).toEqual([false, true, false, true]);
  });

  it('does not read a failed subscription as having none', async () => {
    connectErpWorkspace({ tenantId: 't-1', companyId: 'c-1' }, 'pad-1');
    const serve = (status: number) =>
      vi
        .spyOn(globalThis, 'fetch')
        .mockImplementation(async (input) =>
          String(input instanceof Request ? input.url : input).includes('/billing/subscription')
            ? jsonResponse({ error: { message: 'No' } }, status)
            : jsonResponse({ data: [] }),
        );
    serve(403);
    expect((await fetchTenantBillingOverview()).subscription).toBeNull();
    serve(400);
    await expect(fetchTenantBillingOverview()).rejects.toThrow();
  });
});

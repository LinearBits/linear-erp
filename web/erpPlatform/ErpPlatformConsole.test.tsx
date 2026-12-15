// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { ErpPlatformConsole } from './ErpPlatformConsole';
import { invalidateErpResources } from './api/useErpResource';

const { reads, reload } = vi.hoisted(() => ({
  reads: new Map<
    string,
    { data?: unknown; loading?: boolean; error?: string; errorStatus?: number }
  >(),
  reload: vi.fn(),
}));

vi.mock('./api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => ({
    data: undefined,
    error: null,
    loading: false,
    reload,
    ...(key ? reads.get(key) : {}),
  }),
}));
vi.mock('@linearbits/sdk/ui', async (original) => ({
  ...(await original<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: vi.fn() }),
}));

const tenants = [
  { id: 'a', name: 'Alpine', host: 'alpine.example', user_count: 2 },
  { id: 'b', name: 'Beach', host: 'beach.example', user_count: 1 },
];
const users = [
  {
    id: 'u1',
    tenant_id: 'a',
    tenant_name: 'Alpine',
    full_name: 'Maya Chen',
    email: 'maya@example.test',
  },
  {
    id: 'u2',
    tenant_id: 'b',
    tenant_name: 'Beach',
    full_name: 'Kai Reed',
    email: 'kai@example.test',
  },
];

const tab = (name: string) =>
  fireEvent.click(
    within(screen.getByRole('navigation', { name: 'Platform admin sections' })).getByRole(
      'button',
      {
        name,
      },
    ),
  );

afterEach(() => {
  cleanup();
  reads.clear();
  reload.mockClear();
  vi.clearAllMocks();
  vi.restoreAllMocks();
});

describe('ERP platform administration', () => {
  it('follows a tenant from its details into Users, Logs and Modules without switching workspace', () => {
    reads.set('platform:tenants', { data: tenants });
    reads.set('platform:users', { data: users });
    reads.set('platform:logs-console:24h', {
      data: [
        { id: 'log1', tenant_id: 'a', action: 'invoice.sent' },
        { id: 'log2', tenant_id: 'b', action: 'invoice.paid' },
      ],
    });
    reads.set('platform:enablement', {
      data: [
        { tenant_id: 'a', module_code: 'accounting', enabled: true },
        { tenant_id: 'b', module_code: 'inventory', enabled: false },
      ],
    });
    reads.set('platform:enablement:a', {
      data: [
        {
          tenant_id: 'a',
          module_code: 'accounting',
          plugin_id: 'finance',
          title: 'Accounting',
          enabled: true,
          can_toggle: false,
        },
        {
          tenant_id: 'a',
          module_code: 'knowledge_management',
          plugin_id: 'knowledge',
          title: 'Knowledge',
          enabled: true,
          can_toggle: true,
        },
      ],
    });
    render(<ErpPlatformConsole />);
    fireEvent.click(screen.getByText('Alpine'));
    fireEvent.click(screen.getByRole('button', { name: 'View users' }));
    expect(screen.getByText('Maya Chen')).toBeTruthy();
    expect(screen.queryByText('Kai Reed')).toBeNull();
    tab('Logs Console');
    expect(screen.getByText('invoice.sent')).toBeTruthy();
    expect(screen.queryByText('invoice.paid')).toBeNull();
    tab('Tenant Modules');
    expect(screen.getByText('accounting')).toBeTruthy();
    expect(screen.queryByText('inventory')).toBeNull();
    expect(
      screen.getByRole<HTMLButtonElement>('button', { name: 'Disable Knowledge' }).disabled,
    ).toBe(true);
    fireEvent.click(screen.getByRole('button', { name: 'Clear tenant filter' }));
    expect(screen.getByText('inventory')).toBeTruthy();
  });

  it('searches by domain, clears an empty match and selects a different tenant', () => {
    reads.set('platform:tenants', { data: tenants });
    reads.set('platform:users', { data: users });
    render(<ErpPlatformConsole tab="users" />);
    fireEvent.click(screen.getByRole('button', { name: /Filter by tenant/ }));
    const search = screen.getByRole('searchbox', { name: 'Search tenants' });
    fireEvent.change(search, { target: { value: 'missing' } });
    fireEvent.click(screen.getByRole('button', { name: 'Clear search' }));
    expect(document.activeElement).toBe(search);
    fireEvent.change(search, { target: { value: 'beach.example' } });
    const dialog = screen.getByRole('dialog', { name: 'Filter by tenant' });
    expect(within(dialog).queryByText('Alpine')).toBeNull();
    fireEvent.click(within(dialog).getByText('Beach'));
    expect(screen.queryByText('Maya Chen')).toBeNull();
    expect(screen.getByText('Kai Reed')).toBeTruthy();
  });
});

describe('Tenant modules', () => {
  it('reads only the selected tenant catalog and sends canonical plugin IDs for mutable modules', async () => {
    reads.set('platform:tenants', { data: tenants });
    reads.set('platform:enablement', {
      data: [
        { tenant_id: 'a', module_code: 'knowledge_management', enabled: true },
        { tenant_id: 'b', module_code: 'inventory', enabled: false },
      ],
    });
    reads.set('platform:enablement:a', {
      data: [
        {
          tenant_id: 'a',
          module_code: 'knowledge_management',
          plugin_id: 'knowledge',
          title: 'Knowledge',
          enabled: false,
          can_toggle: true,
        },
        {
          tenant_id: 'a',
          module_code: 'accounting',
          plugin_id: 'finance',
          title: 'Accounting',
          enabled: true,
          can_toggle: false,
        },
      ],
    });
    reads.set('platform:enablement:b', { loading: true });
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      new Response(JSON.stringify({ enabled: true }), {
        headers: { 'Content-Type': 'application/json' },
      }),
    );
    render(<ErpPlatformConsole tab="plugins" canManage />);
    const selectTenant = (name: string) => {
      fireEvent.click(screen.getByRole('button', { name: /Filter by tenant/ }));
      fireEvent.click(
        within(screen.getByRole('dialog', { name: 'Filter by tenant' })).getByText(name),
      );
    };

    const overview = screen.getByRole('row', { name: /Alpine.*knowledge_management/ });
    expect(within(overview).getByText('Enabled')).toBeTruthy();
    expect(within(overview).queryByRole('button', { name: /disable/i })).toBeNull();
    fireEvent.click(within(overview).getByRole('button', { name: 'Open Alpine module catalog' }));
    expect(fetchSpy).not.toHaveBeenCalled();
    expect(screen.getByText('Knowledge')).toBeTruthy();
    expect(screen.getByText('knowledge_management')).toBeTruthy();
    expect(screen.queryByText('inventory')).toBeNull();
    expect(screen.queryByRole('button', { name: 'Disable Accounting' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Enable Knowledge' }));
    await waitFor(() => expect(invalidateErpResources).toHaveBeenCalledWith('platform:enablement'));
    expect(fetchSpy).toHaveBeenCalledTimes(1);
    const [url, request] = fetchSpy.mock.calls[0]!;
    expect(url).toContain('/api/v1/plugins/toggle/knowledge');
    expect(JSON.parse(String(request?.body))).toEqual({ enabled: true });
    expect((request?.headers as Headers).get('X-Tenant-ID')).toBe('a');

    selectTenant('Beach');
    expect(screen.queryByText('Knowledge')).toBeNull();
    expect(screen.getByRole('status', { name: 'Loading tenant modules' })).toBeTruthy();
  });

  it('finds disabled overrides beyond 200 rows and drops stale results on error', () => {
    const key = 'platform:enablement';
    const data = Array.from({ length: 201 }, (_, index) => ({
      tenant_id: 'acme',
      module_code: 'domain-' + (index + 1),
      enabled: index !== 200,
    }));
    reads.set(key, { data });
    const view = render(<ErpPlatformConsole tab="plugins" canManage />);
    expect(screen.getByText('1–25 of 201 results')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Disabled' }));
    expect(screen.getByText('domain-201')).toBeTruthy();
    const row = screen.getByRole('row', { name: /domain-201/ });
    expect(within(row).getByText('Disabled')).toBeTruthy();
    expect(within(row).getByRole('button', { name: 'Open acme module catalog' })).toBeTruthy();
    fireEvent.change(screen.getByRole('searchbox', { name: 'Search tenant modules' }), {
      target: { value: 'missing' },
    });
    expect(screen.getByText('No matching tenant modules')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(screen.getByText('domain-1')).toBeTruthy();
    reads.set(key, { data, error: 'Permission denied' });
    view.rerender(<ErpPlatformConsole tab="plugins" canManage />);
    expect(screen.queryByRole('table')).toBeNull();
    expect(screen.queryByText('No tenant modules reported')).toBeNull();
    expect(screen.getByRole('alert').textContent).toContain('Permission denied');
  });
});

describe('Template registries', () => {
  it('keeps an edited configuration record until discarding the draft is confirmed', () => {
    reads.set('platform:wf-templates', { data: [] });
    render(<ErpPlatformConsole tab="templates" canManage />);
    fireEvent.click(screen.getByRole('button', { name: 'New entry' }));
    const editor = () => within(screen.getByRole('dialog', { name: 'New workflow entry' }));
    fireEvent.change(editor().getByRole('textbox', { name: 'Name' }), {
      target: { value: 'Supplier approval' },
    });
    fireEvent.click(editor().getByRole('button', { name: 'Cancel' }));
    const confirm = () => within(screen.getByRole('alertdialog', { name: 'Discard changes?' }));
    fireEvent.click(confirm().getByRole('button', { name: 'Cancel' }));
    expect(editor().getByRole('textbox', { name: 'Name' })).toHaveProperty(
      'value',
      'Supplier approval',
    );
    fireEvent.click(editor().getByRole('button', { name: 'Cancel' }));
    fireEvent.click(confirm().getByRole('button', { name: 'Discard changes' }));
    expect(screen.queryByRole('dialog', { name: 'New workflow entry' })).toBeNull();
  });

  it('formats a valid object without submitting and blocks malformed or non-object payloads', () => {
    reads.set('platform:wf-templates', {
      data: [
        { id: 'draft', name: 'Intake', is_active: false },
        { id: 'other', name: 'Close', is_active: true },
      ],
    });
    const view = render(<ErpPlatformConsole tab="templates" canManage />);
    fireEvent.click(screen.getByRole('button', { name: 'Draft' }));
    expect(screen.queryByText('Close')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Edit' }));
    const dialog = within(screen.getByRole('dialog', { name: 'Edit workflow entry' }));
    const payload = dialog.getByDisplayValue(/"Intake"/);
    const save = dialog.getByRole<HTMLButtonElement>('button', { name: 'Save' });
    for (const invalid of ['{', '[]', 'null']) {
      fireEvent.change(payload, { target: { value: invalid } });
      expect(payload.getAttribute('aria-invalid')).toBe('true');
      expect(dialog.getByRole('alert').textContent).toContain('JSON object');
      expect(save.disabled).toBe(true);
    }
    fireEvent.change(payload, { target: { value: '{"days":5}' } });
    fireEvent.click(dialog.getByRole('button', { name: 'Format JSON' }));
    expect((payload as HTMLTextAreaElement).value).toBe(JSON.stringify({ days: 5 }, null, 2));
    expect(save.disabled).toBe(false);
    reads.set('platform:wf-templates', { error: 'Access denied' });
    view.rerender(<ErpPlatformConsole tab="templates" canManage />);
    expect(screen.queryByRole('dialog')).toBeNull();
  });

  it('searches settings by key without matching private values and allows read-only inspection', () => {
    reads.set('platform:system-settings', {
      data: [
        {
          id: 'setting-1',
          setting_key: 'travel',
          category: 'people',
          setting_value: 'policy-note',
        },
      ],
    });
    render(<ErpPlatformConsole tab="templates" />);
    fireEvent.click(screen.getByRole('button', { name: 'System Settings' }));
    const search = screen.getByRole('searchbox', { name: 'Search settings' });
    fireEvent.change(search, { target: { value: 'policy-note' } });
    expect(screen.getByText('No matching settings')).toBeTruthy();
    fireEvent.change(search, { target: { value: 'travel' } });
    fireEvent.click(screen.getByRole('button', { name: 'View' }));
    const dialog = within(screen.getByRole('dialog', { name: 'View settings entry' }));
    expect(dialog.getByDisplayValue(/policy-note/).closest('fieldset')?.disabled).toBe(true);
    expect(dialog.queryByRole('button', { name: 'Format JSON' })).toBeNull();
  });
});

describe('Feature flag revisions', () => {
  it('guards edits on tenant switch and keeps failed revision reads inaccessible', () => {
    reads.set('platform:tenants', { data: tenants });
    reads.set('platform:feature-flags:default', { data: [] });
    reads.set('platform:feature-flags:a', { data: [], error: 'Revision unavailable' });
    const view = render(<ErpPlatformConsole tab="flags" canManage />);
    fireEvent.click(screen.getByRole('button', { name: 'Loyalty points' }));
    expect(screen.getByText('Changed')).toBeTruthy();
    fireEvent.change(screen.getByLabelText('Target tenant'), { target: { value: 'a' } });
    const confirm = () => within(screen.getByRole('alertdialog', { name: 'Discard changes?' }));
    fireEvent.click(confirm().getByRole('button', { name: 'Cancel' }));
    expect(screen.getByLabelText('Target tenant')).toHaveProperty('value', '');
    expect(screen.getByText('Changed')).toBeTruthy();
    fireEvent.change(screen.getByLabelText('Target tenant'), { target: { value: 'a' } });
    fireEvent.click(confirm().getByRole('button', { name: 'Discard changes' }));
    expect(screen.queryByText('No feature flag revisions recorded yet.')).toBeNull();
    expect(screen.queryByText('Save flags')).toBeNull();
    expect(screen.getByRole('alert').textContent).toContain('Revision unavailable');
    reads.set('platform:feature-flags:a', { data: [] });
    view.rerender(<ErpPlatformConsole tab="flags" canManage />);
    expect(screen.queryByText('Changed')).toBeNull();
    expect(screen.getByRole<HTMLButtonElement>('button', { name: 'Save flags' }).disabled).toBe(
      true,
    );
    fireEvent.change(screen.getByRole('searchbox', { name: 'Filter flags' }), {
      target: { value: 'missing' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Clear search' }));
    expect(screen.getByRole('button', { name: 'Loyalty points' })).toBeTruthy();
  });

  it('guards both section pickers and retains the controlled route contract', () => {
    reads.set('platform:tenants', { data: tenants });
    reads.set('platform:feature-flags:default', { data: [] });
    const changeTab = vi.fn();
    render(<ErpPlatformConsole tab="flags" onTabChange={changeTab} canManage />);
    const navigation = screen.getByRole('navigation', { name: 'Platform admin sections' });
    const settings = within(navigation).getByRole('group', { name: 'Configuration' });
    expect(
      within(settings).getByRole('button', { name: 'Feature Flags' }).getAttribute('aria-current'),
    ).toBe('page');
    fireEvent.click(screen.getByRole('button', { name: 'Loyalty points' }));
    fireEvent.click(within(settings).getByRole('button', { name: 'Tenant Modules' }));
    const confirm = () => within(screen.getByRole('alertdialog', { name: 'Discard changes?' }));
    expect(changeTab).not.toHaveBeenCalled();
    fireEvent.click(confirm().getByRole('button', { name: 'Cancel' }));
    expect(screen.getByText('Changed')).toBeTruthy();

    fireEvent.change(screen.getByRole('combobox', { name: 'Platform admin sections' }), {
      target: { value: 'plugins' },
    });
    fireEvent.click(confirm().getByRole('button', { name: 'Discard changes' }));
    expect(changeTab).toHaveBeenCalledExactlyOnceWith('plugins');
  });

  it('uses published flag values and keeps pending revisions out of the baseline', () => {
    reads.set('platform:feature-flags:default', {
      data: [
        { id: 'pending', status: 'pending_approval', flags: { pos_loyalty_program: false } },
        { id: 'live', status: 'published', flags: { pos_loyalty_program: true } },
      ],
    });
    const view = render(<ErpPlatformConsole tab="flags" canManage />);
    const loyalty = () =>
      screen.getByRole('button', { name: 'Loyalty points' }).getAttribute('aria-pressed');
    expect(loyalty()).toBe('true');

    reads.set('platform:feature-flags:default', {
      data: [{ id: 'pending', status: 'pending_approval', flags: { pos_loyalty_program: true } }],
    });
    view.rerender(<ErpPlatformConsole tab="flags" canManage />);
    expect(loyalty()).toBe('false');
  });
});

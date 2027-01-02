// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { formatDateTime } from '@erp/kit/format';
import { ErpPlatformConsole } from './ErpPlatformConsole';
import {
  assignPlatformTenantAdmin,
  deletePlatformTenant,
  deletePlatformUser,
  resetPlatformUserMfa,
  savePlatformPlan,
  setPlatformTenantActive,
  updatePlatformUser,
} from './api/platformApi';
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

const requestConfirm = vi.hoisted(() => vi.fn(async (_question: unknown) => false));
vi.mock('@/lib/chrome/confirmDialogStore', () => ({ requestConfirm }));
vi.mock('./api/platformApi', async (original) => ({
  ...(await original<typeof import('./api/platformApi')>()),
  assignPlatformTenantAdmin: vi.fn(async () => undefined),
  deletePlatformTenant: vi.fn(async () => undefined),
  deletePlatformUser: vi.fn(async () => undefined),
  resetPlatformUserMfa: vi.fn(async () => ({ reset: true })),
  savePlatformPlan: vi.fn(async () => undefined),
  setPlatformTenantActive: vi.fn(async () => ({ success: true })),
  updatePlatformUser: vi.fn(async () => undefined),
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
  it('offers accessible account actions and removes both the details and totals after access loss', () => {
    reads.set('platform:users', { data: users });
    const view = render(<ErpPlatformConsole tab="users" />);
    fireEvent.click(screen.getByRole('button', { name: 'Inspect Maya Chen' }));
    const sheet = screen.getByRole('dialog', { name: 'Maya Chen' });
    expect(within(sheet).getByText('Alpine')).toBeTruthy();
    expect(
      within(sheet).getByRole<HTMLButtonElement>('button', { name: 'Delete user' }).disabled,
    ).toBe(true);
    expect(
      within(sheet).getByRole<HTMLSelectElement>('combobox', { name: 'Tenant to grant' }).disabled,
    ).toBe(true);
    reads.set('platform:users', { data: users, error: 'Access revoked', errorStatus: 403 });
    view.rerender(<ErpPlatformConsole tab="users" />);
    expect(screen.queryByRole('dialog', { name: 'Maya Chen' })).toBeNull();
    expect(screen.queryByLabelText('Users summary')).toBeNull();
    expect(screen.queryByText('Maya Chen')).toBeNull();
    expect(screen.queryByText(/No users/)).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(reload).toHaveBeenCalledOnce();
  });

  it('pages through the entire directory and resets paging when filters change', () => {
    reads.set('platform:users', {
      data: Array.from({ length: 201 }, (_, index) => ({
        id: String(index),
        full_name: `Member ${index + 1}`,
      })),
    });
    render(<ErpPlatformConsole tab="users" />);
    const next = screen.getByRole('button', { name: 'Next page' });
    for (let n = 0; n < 8; n++) fireEvent.click(next);
    expect(screen.getByText('Member 201')).toBeTruthy();
    const input = screen.getByRole('searchbox', { name: 'Search platform users' });
    fireEvent.change(input, { target: { value: 'nothing matches' } });
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(screen.getByText('Member 1')).toBeTruthy();
    expect(screen.queryByText('Member 201')).toBeNull();
  });

  it('keeps archive, tenant admin grant, and customer workspace links restricted for a manager without ownership', () => {
    reads.set('platform:tenants', { data: tenants });
    const view = render(<ErpPlatformConsole tab="tenants" canManage />);
    fireEvent.click(screen.getByRole('button', { name: 'Inspect Alpine' }));
    expect(screen.getByRole<HTMLButtonElement>('button', { name: 'Archive tenant' }).disabled).toBe(
      true,
    );
    expect(screen.getByRole<HTMLButtonElement>('button', { name: 'Grant' }).disabled).toBe(true);
    expect(screen.queryByRole('link', { name: 'Open workspace' })).toBeNull();
    view.rerender(<ErpPlatformConsole tab="tenants" canManage isOwner />);
    expect(screen.getByRole('link', { name: 'Open workspace' }).getAttribute('href')).toBe(
      '/erp?tenant=a',
    );
  });

  it('archives a workspace only after the owner types its name', async () => {
    reads.set('platform:tenants', { data: tenants });
    render(<ErpPlatformConsole tab="tenants" canManage isOwner />);
    fireEvent.click(screen.getByRole('button', { name: 'Inspect Alpine' }));
    fireEvent.click(screen.getByRole('button', { name: 'Archive tenant' }));
    const dialog = within(screen.getByRole('alertdialog', { name: 'Archive Alpine?' }));
    const confirm = dialog.getByRole<HTMLButtonElement>('button', { name: 'Archive tenant' });
    fireEvent.change(dialog.getByRole('textbox'), { target: { value: 'alpine' } });
    expect(confirm.disabled).toBe(true);
    fireEvent.change(dialog.getByRole('textbox'), { target: { value: ' Alpine ' } });
    fireEvent.click(confirm);
    await waitFor(() => expect(screen.queryByRole('alertdialog')).toBeNull());
    expect(deletePlatformTenant).toHaveBeenCalledExactlyOnceWith('a', 'Alpine');
    expect(screen.queryByRole('dialog')).toBeNull();
  });

  it.each([
    ['empty', ''],
    ['whitespace', '   '],
  ])('never archives a workspace whose name is %s without typing', (_case, name) => {
    reads.set('platform:tenants', { data: [{ ...tenants[0], name }] });
    render(<ErpPlatformConsole tab="tenants" canManage isOwner />);
    fireEvent.click(screen.getByRole('button', { name: /^Inspect/ }));
    fireEvent.click(screen.getByRole('button', { name: 'Archive tenant' }));
    const dialog = within(screen.getByRole('alertdialog', { name: 'Archive this workspace?' }));
    const box = dialog.getByRole<HTMLInputElement>('textbox', { name: 'Type confirm to confirm.' });
    for (const blank of ['', '  ']) {
      fireEvent.change(box, { target: { value: blank } });
      fireEvent.submit(box.form!);
      fireEvent.click(dialog.getByRole('button', { name: 'Archive tenant' }));
    }
    expect(deletePlatformTenant).not.toHaveBeenCalled();
  });

  it('drops the archive question with the workspace it was about', () => {
    reads.set('platform:tenants', { data: tenants });
    const view = render(<ErpPlatformConsole tab="tenants" canManage isOwner />);
    fireEvent.click(screen.getByRole('button', { name: 'Inspect Alpine' }));
    fireEvent.click(screen.getByRole('button', { name: 'Archive tenant' }));
    reads.set('platform:tenants', { data: [tenants[1]] });
    view.rerender(<ErpPlatformConsole tab="tenants" canManage isOwner />);
    expect(screen.queryByRole('alertdialog')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Inspect Beach' }));
    expect(screen.queryByRole('alertdialog')).toBeNull();
    expect(deletePlatformTenant).not.toHaveBeenCalled();
  });

  it('asks before a button in the details panel drops a typed admin', () => {
    reads.set('platform:tenants', { data: tenants });
    reads.set('platform:users', { data: users });
    render(<ErpPlatformConsole canManage />);
    fireEvent.click(screen.getByRole('button', { name: 'Inspect Alpine' }));
    const email = screen.getByRole<HTMLInputElement>('textbox', { name: /email/i });
    fireEvent.change(email, { target: { value: 'maya@example.test' } });
    const view = () => fireEvent.click(screen.getByRole('button', { name: 'View users' }));
    view();
    fireEvent.click(screen.getByRole('button', { name: 'Keep editing' }));
    expect(email.value).toBe('maya@example.test');
    expect(screen.queryByText('Kai Reed')).toBeNull();
    view();
    fireEvent.click(
      within(screen.getByRole('alertdialog')).getByRole('button', { name: /Discard/ }),
    );
    expect(screen.getByText('Maya Chen')).toBeTruthy();
    expect(screen.queryByText('Kai Reed')).toBeNull();
    expect(screen.queryByRole('alertdialog')).toBeNull();
  });

  it('grants tenant admin on a tenant picked by name, and offers a retry when the list fails', async () => {
    reads.set('platform:users', { data: users });
    reads.set('platform:tenants', { error: 'Tenants unavailable' });
    const view = render(<ErpPlatformConsole tab="users" canManage isOwner />);
    fireEvent.click(screen.getByRole('button', { name: 'Inspect Maya Chen' }));
    const sheet = within(screen.getByRole('dialog', { name: 'Maya Chen' }));
    const grant = sheet.getByRole<HTMLButtonElement>('button', { name: 'Grant' });
    expect(grant.disabled).toBe(true);
    fireEvent.click(sheet.getByRole('button', { name: 'Try again' }));
    expect(reload).toHaveBeenCalledOnce();

    reads.set('platform:tenants', { data: tenants });
    view.rerender(<ErpPlatformConsole tab="users" canManage isOwner />);
    const picker = sheet.getByRole('combobox', { name: 'Tenant to grant' });
    expect(within(picker).getByRole('option', { name: 'Beach (beach.example)' })).toBeTruthy();
    fireEvent.change(picker, { target: { value: 'b' } });
    fireEvent.click(grant);
    await waitFor(() =>
      expect(assignPlatformTenantAdmin).toHaveBeenCalledExactlyOnceWith('b', 'maya@example.test'),
    );
  });

  it('tells the host about a picked tenant and leaves the question to it', () => {
    reads.set('platform:users', { data: users });
    reads.set('platform:tenants', { data: tenants });
    const open = vi.fn();
    const onDirtyChange = vi.fn();
    render(
      <ErpPlatformConsole
        tab="users"
        canManage
        onInspectPadAccount={open}
        onDirtyChange={onDirtyChange}
      />,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Inspect Maya Chen' }));
    fireEvent.change(screen.getByRole('combobox', { name: 'Tenant to grant' }), {
      target: { value: 'b' },
    });
    expect(onDirtyChange).toHaveBeenLastCalledWith(true);
    fireEvent.click(screen.getByRole('button', { name: 'Open in Pad Accounts' }));
    expect(screen.queryByRole('alertdialog')).toBeNull();
    expect(open).toHaveBeenCalledExactlyOnceWith('maya@example.test');
  });

  it('deletes a user only after their email is typed', async () => {
    reads.set('platform:users', { data: users });
    render(<ErpPlatformConsole tab="users" canManage />);
    fireEvent.click(screen.getByRole('button', { name: 'Inspect Maya Chen' }));
    fireEvent.click(screen.getByRole('button', { name: 'Delete user' }));
    const dialog = within(screen.getByRole('alertdialog', { name: 'Delete Maya Chen?' }));
    const confirm = dialog.getByRole<HTMLButtonElement>('button', { name: 'Delete user' });
    expect(confirm.disabled).toBe(true);
    fireEvent.change(dialog.getByRole('textbox'), { target: { value: 'maya@example.test' } });
    fireEvent.click(confirm);
    await waitFor(() => expect(deletePlatformUser).toHaveBeenCalledExactlyOnceWith('u1', 'a'));
    await waitFor(() => expect(screen.queryByRole('alertdialog')).toBeNull());
  });

  it.each([
    [
      'Deactivate user',
      'Deactivate Maya Chen?',
      () =>
        expect(updatePlatformUser).toHaveBeenCalledExactlyOnceWith(
          { user_id: 'u1', status: 'suspended' },
          'a',
        ),
      () => expect(updatePlatformUser).not.toHaveBeenCalled(),
    ],
    [
      'Reset MFA',
      'Reset MFA for Maya Chen?',
      () => expect(resetPlatformUserMfa).toHaveBeenCalledExactlyOnceWith('u1', 'a'),
      () => expect(resetPlatformUserMfa).not.toHaveBeenCalled(),
    ],
  ])('%s waits for an answer that names the person', async (action, title, done, untouched) => {
    reads.set('platform:users', { data: users });
    render(<ErpPlatformConsole tab="users" canManage />);
    fireEvent.click(screen.getByRole('button', { name: 'Inspect Maya Chen' }));
    const ask = () => {
      fireEvent.click(screen.getByRole('button', { name: action }));
      return within(screen.getByRole('alertdialog', { name: title }));
    };
    fireEvent.click(ask().getByRole('button', { name: 'Cancel' }));
    untouched();
    fireEvent.click(ask().getByRole('button', { name: action }));
    await waitFor(done);
    await waitFor(() => expect(screen.queryByRole('alertdialog')).toBeNull());
  });

  it('activates a user at once', async () => {
    reads.set('platform:users', { data: [{ ...users[0], is_active: false }] });
    render(<ErpPlatformConsole tab="users" canManage />);
    fireEvent.click(screen.getByRole('button', { name: 'Inspect Maya Chen' }));
    fireEvent.click(screen.getByRole('button', { name: 'Activate user' }));
    await waitFor(() =>
      expect(updatePlatformUser).toHaveBeenCalledExactlyOnceWith(
        { user_id: 'u1', status: 'active' },
        'a',
      ),
    );
    expect(screen.queryByRole('alertdialog')).toBeNull();
  });

  it('suspends a tenant only after an answer, and reactivates one at once', async () => {
    reads.set('platform:tenants', { data: tenants });
    const view = render(<ErpPlatformConsole tab="tenants" canManage />);
    fireEvent.click(screen.getByRole('button', { name: 'Inspect Alpine' }));
    const ask = () => {
      fireEvent.click(screen.getByRole('button', { name: 'Suspend tenant' }));
      return within(screen.getByRole('alertdialog', { name: 'Suspend Alpine?' }));
    };
    fireEvent.click(ask().getByRole('button', { name: 'Cancel' }));
    expect(setPlatformTenantActive).not.toHaveBeenCalled();
    fireEvent.click(ask().getByRole('button', { name: 'Suspend tenant' }));
    await waitFor(() =>
      expect(setPlatformTenantActive).toHaveBeenCalledExactlyOnceWith('a', false),
    );
    await waitFor(() => expect(screen.queryByRole('alertdialog')).toBeNull());
    reads.set('platform:tenants', { data: [{ ...tenants[0], is_active: false }] });
    view.rerender(<ErpPlatformConsole tab="tenants" canManage />);
    fireEvent.click(screen.getByRole('button', { name: 'Reactivate tenant' }));
    await waitFor(() => expect(setPlatformTenantActive).toHaveBeenLastCalledWith('a', true));
    expect(screen.queryByRole('alertdialog')).toBeNull();
  });

  it('follows a tenant from its details into Users, Logs and Modules without switching workspace', () => {
    reads.set('platform:tenants', { data: tenants });
    reads.set('platform:users', { data: users });
    reads.set('platform:logs-console:a:24h', {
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
    tab('Logs');
    expect(screen.getByText('invoice.sent')).toBeTruthy();
    expect(screen.queryByText('invoice.paid')).toBeNull();
    tab('Tenant modules');
    expect(screen.getByText('accounting')).toBeTruthy();
    expect(screen.queryByText('inventory')).toBeNull();
    expect(
      screen.getByRole<HTMLButtonElement>('switch', { name: 'Knowledge enabled' }).disabled,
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

describe('Audit logs', () => {
  const key = 'platform:logs-console::24h';
  const entry = {
    id: 'evt-1',
    action: 'invoice.sent',
    entity_name: 'Invoice',
    entity_id: 'inv-12',
    created_at: '2025-03-11T09:03:00Z',
  };

  it('inspects a specific event, narrows by action and drops the inspector on read failures', () => {
    reads.set(key, { data: [entry, { id: 'evt-2', action: 'invoice.paid' }] });
    const view = render(<ErpPlatformConsole tab="logs" />);
    const inspect = () =>
      fireEvent.click(screen.getByRole('button', { name: 'Inspect invoice.sent evt-1' }));
    inspect();
    const dialog = screen.getByRole('dialog', { name: 'invoice.sent' });
    expect(within(dialog).getByLabelText('Event payload').textContent).toContain('inv-12');
    fireEvent.click(within(dialog).getByRole('button', { name: 'Filter by action' }));
    expect(screen.getByText('1 of 2 loaded events')).toBeTruthy();
    expect(screen.queryByText('invoice.paid')).toBeNull();
    inspect();
    reads.set(key, { data: [entry], error: 'Access denied' });
    view.rerender(<ErpPlatformConsole tab="logs" />);
    expect(screen.queryByRole('dialog')).toBeNull();
    expect(screen.queryByLabelText('Platform events')).toBeNull();
    reads.set(key, { data: [entry] });
    view.rerender(<ErpPlatformConsole tab="logs" />);
    expect(screen.queryByRole('dialog')).toBeNull();
  });

  it('follows the timestamp and ID cursor past an empty filtered page and pauses tailing', () => {
    reads.set(key, {
      data: Array.from({ length: 200 }, (_, i) => ({ ...entry, id: String(i + 1) })),
    });
    const cursor = JSON.stringify({ before: entry.created_at, before_id: '200' });
    reads.set(key + ':' + cursor, { data: [{ id: 'other', action: 'invoice.paid' }] });
    render(<ErpPlatformConsole tab="logs" />);
    fireEvent.click(screen.getByRole('button', { name: 'Auto-tail' }));
    fireEvent.change(screen.getByRole('searchbox', { name: 'Filter log events' }), {
      target: { value: 'paid' },
    });
    expect(screen.getByText('No matching log events')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Older events' }));
    expect(screen.getByText('invoice.paid')).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Auto-tail' }).getAttribute('aria-pressed')).toBe(
      'false',
    );
    fireEvent.click(screen.getByRole('button', { name: 'Newer events' }));
    expect(screen.getByText('0 of 200 loaded events')).toBeTruthy();
  });
});

describe('Platform health', () => {
  const health = 'platform:system-health';
  const down = {
    name: 'nightly-export',
    status: 'running',
    panicked: true,
    critical: true,
    lastError: 'Export queue timed out',
    health: 'unhealthy',
  };

  it('avoids healthy defaults on unavailable checks and handles partial telemetry', () => {
    reads.set(health, { loading: true });
    reads.set('platform:observability', {
      data: { performance: null, queries: [], suggestions: [{ column: 'invoice_id' }] },
    });
    reads.set('platform:log-level', { error: 'Unavailable to viewer' });
    const view = render(<ErpPlatformConsole tab="health" />);
    expect(screen.getByRole('status', { name: 'Loading background jobs' })).toBeTruthy();
    expect(screen.queryByText('No background jobs reported')).toBeNull();
    expect(screen.queryByRole('group', { name: 'Log level' })).toBeNull();
    reads.set(health, {
      data: { database: 'healthy', redis: 'up', jobs: [down] },
      error: 'Connection failed',
    });
    view.rerender(<ErpPlatformConsole tab="health" />);
    const summary = within(screen.getByLabelText('Service health'));
    expect(summary.getAllByText('Unavailable')).toHaveLength(3);
    expect(summary.queryByText('healthy')).toBeNull();
    expect(screen.queryByText(down.name)).toBeNull();
    fireEvent.click(screen.getByText('Query performance'));
    fireEvent.click(screen.getByRole('button', { name: 'Retry telemetry' }));
    expect(reload).toHaveBeenCalledOnce();
    fireEvent.click(screen.getByText('Query insights'));
    expect(screen.getByText('No entries reported')).toBeTruthy();
    expect(screen.getByLabelText('Index suggestions').textContent).toContain('invoice_id');
  });

  it('surfaces critical worker details, filters failures, and keeps logging read-only for viewers', () => {
    reads.set(health, {
      data: { status: 'degraded', jobs: [down, { name: 'search-indexer', status: 'running' }] },
    });
    reads.set('platform:log-level', { data: { level: 'warn' } });
    const view = render(<ErpPlatformConsole tab="health" />);
    const levels = within(screen.getByRole('group', { name: 'Log level' }));
    expect(levels.getByRole('button', { name: 'Warn' }).getAttribute('aria-pressed')).toBe('true');
    expect(
      levels.getAllByRole<HTMLButtonElement>('button').every((button) => button.disabled),
    ).toBe(true);
    fireEvent.click(screen.getByRole('button', { name: 'Needs attention' }));
    expect(screen.queryByText('search-indexer')).toBeNull();
    expect(screen.getByText('Crashed')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Inspect worker nightly-export' }));
    const detail = within(screen.getByRole('dialog', { name: 'nightly-export' }));
    expect(detail.getByText(down.lastError)).toBeTruthy();
    expect(detail.getByText('Yes')).toBeTruthy();
    fireEvent.click(detail.getByRole('button', { name: 'Refresh worker' }));
    expect(reload).toHaveBeenCalledOnce();
    reads.set(health, { data: { jobs: [{ name: 'search-indexer', status: 'running' }] } });
    view.rerender(<ErpPlatformConsole tab="health" />);
    expect(screen.queryByRole('dialog')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(screen.getByText('search-indexer')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Refresh' }));
    expect(reload).toHaveBeenCalledTimes(4);
  });
});

describe('Scheduled jobs', () => {
  const failed = {
    name: 'subscription-renewals',
    status: 'running',
    health: 'recent_failure',
    lastResult: 'failed',
    lastError: 'no exchange rate',
    attempts: 3,
    nextRun: '2026-12-23T00:30:00Z',
    canRun: true,
  };

  it('shows a failed job with its next run and starts it on request', async () => {
    reads.set('platform:system-health', { data: { jobs: [failed, { name: 'outbox-poller' }] } });
    const fetchSpy = vi
      .spyOn(globalThis, 'fetch')
      .mockResolvedValue(new Response(JSON.stringify({ success: true }), { status: 200 }));
    render(<ErpPlatformConsole tab="health" canManage />);
    fireEvent.click(screen.getByRole('button', { name: 'Inspect worker subscription-renewals' }));
    const detail = within(screen.getByRole('dialog', { name: 'subscription-renewals' }));
    expect(detail.getByText('Failed after 3 tries')).toBeTruthy();
    expect(detail.getByText(formatDateTime(failed.nextRun))).toBeTruthy();
    fireEvent.click(detail.getByRole('button', { name: 'Run now' }));
    await waitFor(() => expect(fetchSpy).toHaveBeenCalled());
    const [url, init] = fetchSpy.mock.calls.at(-1)!;
    expect(String(url)).toContain('/api/v1/functions/platformRunJob');
    expect(JSON.parse(String(init?.body))).toEqual({ job: 'subscription-renewals' });
    await waitFor(() =>
      expect(invalidateErpResources).toHaveBeenCalledWith('platform:system-health'),
    );
  });

  it('says that a job on hold waits for somebody to start it', () => {
    const { nextRun: _, ...held } = { ...failed, onHold: true };
    reads.set('platform:system-health', { data: { jobs: [held] } });
    render(<ErpPlatformConsole tab="health" canManage />);
    fireEvent.click(screen.getByRole('button', { name: 'Inspect worker subscription-renewals' }));
    const detail = within(screen.getByRole('dialog', { name: 'subscription-renewals' }));
    expect(detail.getByText('On hold until somebody starts it')).toBeTruthy();
    expect(detail.getByRole<HTMLButtonElement>('button', { name: 'Run now' }).disabled).toBe(false);
  });

  it('offers no run for a worker without a schedule, and none to viewers', () => {
    reads.set('platform:system-health', { data: { jobs: [failed, { name: 'outbox-poller' }] } });
    render(<ErpPlatformConsole tab="health" />);
    fireEvent.click(screen.getByRole('button', { name: 'Inspect worker outbox-poller' }));
    expect(screen.queryByRole('button', { name: 'Run now' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Inspect worker subscription-renewals' }));
    expect(screen.getByRole<HTMLButtonElement>('button', { name: 'Run now' }).disabled).toBe(true);
  });
});

describe('Stopped work', () => {
  const none = { count: 0 };
  const calm = {
    deadLetters: none,
    journalRequests: none,
    failedJobs: none,
    oldestEventSeconds: 2,
    auditRowsLost: 0,
  };

  it('names what waits for a person, and says so when nothing does', () => {
    reads.set('platform:system-health', { data: { operations: calm } });
    const view = render(<ErpPlatformConsole tab="health" />);
    expect(screen.getByText('Nothing is stuck in any workspace.')).toBeTruthy();
    reads.set('platform:system-health', {
      data: {
        operations: {
          ...calm,
          deadLetters: {
            count: 1,
            items: [{ id: 'd1', label: 'sale.completed', since: '2026-12-22T08:00:00Z' }],
          },
          journalRequests: { count: 7, items: [] },
          oldestEventSeconds: 900,
          auditRowsLost: 2,
          unavailable: ['oldest_event'],
        },
      },
    });
    view.rerender(<ErpPlatformConsole tab="health" />);
    expect(screen.getByText('1 follow-up step failed for good')).toBeTruthy();
    expect(screen.getByText(/^sale\.completed · /)).toBeTruthy();
    expect(screen.getByText('7 journals have waited over an hour')).toBeTruthy();
    expect(screen.getByText('Follow-up steps are 15 minutes behind')).toBeTruthy();
    expect(screen.getByText('2 audit entries were lost since this server started')).toBeTruthy();
    expect(screen.getByText('Not checked: oldest event.')).toBeTruthy();
    expect(screen.queryByText(/scheduled job/)).toBeNull();
  });
});

describe('Backup age', () => {
  const operations = {
    deadLetters: { count: 0 },
    journalRequests: { count: 0 },
    failedJobs: { count: 0 },
    oldestEventSeconds: 0,
    auditRowsLost: 0,
  };
  const backup = { readBack: false, sizeBytes: 0, limitHours: 192, late: false };
  const show = (value: object) => {
    reads.set('platform:system-health', {
      data: { operations: { ...operations, backup: { ...backup, ...value } } },
    });
    return render(<ErpPlatformConsole tab="health" />);
  };

  it('says how old the newest good backup is, and warns once it is late', () => {
    const lastGoodAt = new Date(Date.now() - 3 * 86_400_000).toISOString();
    const view = show({ lastGoodAt, readBack: true, location: '/Volumes/USB/nightly-1' });
    expect(screen.getByText(/3 days ago/)).toBeTruthy();
    expect(screen.getByText('Read back after it was made · /Volumes/USB/nightly-1')).toBeTruthy();
    expect(screen.getByText('Nothing is stuck in any workspace.')).toBeTruthy();
    view.unmount();
    show({ lastGoodAt, late: true, limitHours: 36, lastError: 'the disk is full' });
    expect(screen.getByText(/^The newest good backup is from/)).toBeTruthy();
    expect(
      screen.getByText(/less than 36 hours old\. The last try failed: the disk is full/),
    ).toBeTruthy();
  });

  it('does not claim a backup is late when none has ever reported', () => {
    show({});
    expect(screen.getByText('Unknown')).toBeTruthy();
    expect(screen.getByText(/so its age is not known/)).toBeTruthy();
    expect(screen.getByText('Nothing is stuck in any workspace.')).toBeTruthy();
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
    const locked = screen.getByRole<HTMLButtonElement>('switch', { name: 'Accounting enabled' });
    expect(locked.disabled).toBe(true);
    expect(locked.getAttribute('aria-checked')).toBe('true');
    fireEvent.click(locked);
    expect(fetchSpy).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole('switch', { name: 'Knowledge enabled', checked: false }));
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

describe('Platform operations', () => {
  it.each([
    ['dlq', 'queued events', 'Dead-letter queue is empty', { id: 'event', topic: 'private' }],
    [
      'announcements',
      'announcements',
      'No announcements yet.',
      { id: 'post', title: 'private', message: 'secret' },
    ],
    ['demos', 'demo requests', 'No demo requests', { id: 'request', email: 'private' }],
  ] as const)(
    'distinguishes loading, unavailable and empty results in %s',
    (tab, label, empty, entry) => {
      const key = `platform:${tab}`;
      reads.set(key, { loading: true });
      const view = render(<ErpPlatformConsole tab={tab} />);
      expect(screen.getByLabelText(`Loading ${label}`)).toBeTruthy();
      expect(screen.queryByText(empty)).toBeNull();
      reads.set(key, { data: [entry], error: 'Access revoked' });
      view.rerender(<ErpPlatformConsole tab={tab} />);
      expect(screen.queryByText(/private/)).toBeNull();
      expect(screen.queryByText(empty)).toBeNull();
      fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
      expect(reload).toHaveBeenCalledOnce();
      reads.set(key, { data: [] });
      view.rerender(<ErpPlatformConsole tab={tab} />);
      expect(screen.getByText(empty)).toBeTruthy();
    },
  );

  it('searches by tenant and shows attempt counts without exposing queue payloads', () => {
    reads.set('platform:dlq', {
      data: [
        {
          id: 'one',
          topic: 'billing',
          attempts: 3,
          tenant_id: 'tenant-A',
          payload: 'confidential',
        },
        { id: 'two', topic: 'payments', tenant_id: 'tenant-B' },
      ],
    });
    render(<ErpPlatformConsole tab="dlq" />);
    fireEvent.change(screen.getByRole('searchbox', { name: 'Search queued events' }), {
      target: { value: 'tenant-a' },
    });
    expect(screen.getByText(/Attempts · 3/)).toBeTruthy();
    expect(screen.queryByText('payments')).toBeNull();
    expect(screen.queryByText('confidential')).toBeNull();
    expect(screen.getByRole<HTMLButtonElement>('button', { name: 'Replay' }).disabled).toBe(true);
    expect(screen.getByRole<HTMLButtonElement>('button', { name: 'Delete' }).disabled).toBe(true);
  });

  it('keeps demo request status and search filters together for a viewer', () => {
    reads.set('platform:demos', {
      data: [
        { id: '1', name: 'Ali' },
        { id: '2', name: 'Helen', handled: true },
        { id: '3', name: 'Ray', handled: true },
      ],
    });
    render(<ErpPlatformConsole tab="demos" />);
    fireEvent.click(screen.getByRole('button', { name: 'Handled' }));
    expect(screen.queryByText('Ali')).toBeNull();
    fireEvent.change(screen.getByRole('searchbox', { name: 'Search demo requests' }), {
      target: { value: 'Hel' },
    });
    expect(screen.getByText('Helen')).toBeTruthy();
    expect(screen.queryByText('Ray')).toBeNull();
    expect(
      screen.getByRole<HTMLButtonElement>('button', { name: 'Handled (reopen)' }).disabled,
    ).toBe(true);
  });
});

describe('Billing plan access', () => {
  const plan = {
    name: 'Growth',
    code: 'pro',
    currency: 'USD',
    price_monthly_cents: 1200,
    price_yearly_cents: 12000,
    included_modules: ['inventory', 'crm'],
    is_active: true,
  };
  it('shows pricing and accurate subscription counts while keeping manager delegates in view mode', () => {
    reads.set('platform:plans', { data: [plan] });
    reads.set('platform:tenants', {
      data: [{ subscription_plan: ' PRO ' }, { subscription_plan: 'free' }],
    });
    const view = render(<ErpPlatformConsole tab="billing" canManage />);
    expect(screen.getByRole<HTMLButtonElement>('button', { name: 'New plan' }).disabled).toBe(true);
    fireEvent.click(screen.getByRole('button', { name: 'View Growth' }));
    const dialog = within(screen.getByRole('dialog', { name: 'View plan · pro' }));
    const overview = within(dialog.getByLabelText('Plan overview'));
    expect(overview.getByText('1')).toBeTruthy();
    expect(overview.getByText('2')).toBeTruthy();
    expect(dialog.getByDisplayValue('Growth').closest('fieldset')?.disabled).toBe(true);
    expect(dialog.getByRole<HTMLButtonElement>('button', { name: 'Save plan' }).disabled).toBe(
      true,
    );
    reads.set('platform:plans', { data: [plan], error: 'No access' });
    view.rerender(<ErpPlatformConsole tab="billing" canManage />);
    expect(screen.queryByRole('dialog')).toBeNull();
    expect(screen.queryByText('Growth')).toBeNull();
  });

  it('allows owners to preview plan fields even when tenant counts are unavailable', () => {
    reads.set('platform:plans', { data: [plan] });
    reads.set('platform:tenants', { data: [], error: 'Tenant counts unavailable' });
    render(<ErpPlatformConsole tab="billing" canManage isOwner />);
    expect(screen.getByRole('alert').textContent).toContain('Tenant counts unavailable');
    fireEvent.change(screen.getByRole('searchbox', { name: 'Search billing plans' }), {
      target: { value: 'crm' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Edit Growth' }));
    const dialog = within(screen.getByRole('dialog', { name: 'Edit plan · pro' }));
    expect(dialog.getByDisplayValue('Growth').closest('fieldset')?.disabled).toBe(false);
    expect(dialog.getByRole<HTMLButtonElement>('button', { name: 'Save plan' }).disabled).toBe(
      false,
    );
    const overview = within(dialog.getByLabelText('Plan overview'));
    expect(overview.getByText('—')).toBeTruthy();
    fireEvent.click(dialog.getByRole('button', { name: /Next: Pricing/ }));
    fireEvent.change(dialog.getByDisplayValue('USD'), { target: { value: 'E' } });
    expect(overview.getAllByText('—')).toHaveLength(3);
  });

  it('keeps an edited plan until discarding is confirmed, and closes an untouched one at once', () => {
    reads.set('platform:plans', { data: [plan] });
    render(<ErpPlatformConsole tab="billing" canManage isOwner />);
    const open = () => fireEvent.click(screen.getByRole('button', { name: 'Edit Growth' }));
    const editor = () => within(screen.getByRole('dialog', { name: 'Edit plan · pro' }));
    const cancel = () => fireEvent.click(editor().getByRole('button', { name: 'Cancel' }));
    const ask = () => within(screen.getByRole('alertdialog', { name: 'Discard changes?' }));
    open();
    cancel();
    expect(screen.queryByRole('dialog')).toBeNull();

    open();
    fireEvent.click(editor().getByRole('tab', { name: /Modules & Limits/ }));
    fireEvent.click(editor().getByRole('checkbox', { name: 'crm' }));
    cancel();
    fireEvent.click(ask().getByRole('button', { name: 'Keep editing' }));
    fireEvent.click(editor().getByRole('checkbox', { name: 'crm' }));
    fireEvent.click(editor().getByRole('tab', { name: /^Plan/ }));
    fireEvent.change(editor().getByDisplayValue('Growth'), { target: { value: 'Scale' } });
    cancel();
    fireEvent.click(ask().getByRole('button', { name: 'Discard changes' }));
    expect(screen.queryByRole('dialog')).toBeNull();
    open();
    expect(editor().getByDisplayValue('Growth')).toBeTruthy();
  });

  it('edits prices as currency amounts and modules by name, and saves the exact values', async () => {
    reads.set('platform:plans', { data: [plan] });
    reads.set('platform:tenants', { data: tenants });
    reads.set('platform:enablement:a', {
      data: [
        { module_code: 'pos', title: 'Point of sale', can_toggle: true },
        { module_code: 'crm', title: 'Customers', can_toggle: true },
        { module_code: 'core', title: 'Core', can_toggle: false },
      ],
    });
    render(<ErpPlatformConsole tab="billing" canManage isOwner />);
    fireEvent.click(screen.getByRole('button', { name: 'Edit Growth' }));
    const editor = within(screen.getByRole('dialog', { name: 'Edit plan · pro' }));
    fireEvent.click(editor.getByRole('button', { name: /Next: Pricing/ }));
    const monthly = editor.getByRole<HTMLInputElement>('textbox', { name: 'Monthly price' });
    expect(monthly.value).toBe('12.00');
    expect(editor.queryByRole('checkbox', { name: 'Core' })).toBeNull();
    fireEvent.change(monthly, { target: { value: '19.999' } });
    expect(editor.getByRole('alert').textContent).toBe('Enter an amount like 12.00');
    fireEvent.click(editor.getByRole('button', { name: 'Save plan' }));
    expect(savePlatformPlan).not.toHaveBeenCalled();
    fireEvent.change(monthly, { target: { value: '19.99' } });
    fireEvent.click(editor.getByRole('button', { name: /Next: Modules & Limits/ }));
    expect(editor.queryByRole('checkbox', { name: 'Core' })).toBeNull();
    fireEvent.click(editor.getByRole('checkbox', { name: 'Point of sale' }));
    fireEvent.click(editor.getByRole('checkbox', { name: 'Customers' }));
    fireEvent.click(editor.getByRole('button', { name: 'Save plan' }));
    await waitFor(() =>
      expect(savePlatformPlan).toHaveBeenCalledExactlyOnceWith(
        { ...plan, price_monthly_cents: 1999, included_modules: ['inventory', 'pos'] },
        false,
      ),
    );
  });

  it('asks once when a section is opened over an edited plan', () => {
    reads.set('platform:plans', { data: [plan] });
    const changeTab = vi.fn();
    render(<ErpPlatformConsole tab="billing" onTabChange={changeTab} canManage isOwner />);
    const picker = screen.getByRole('combobox', { name: 'Platform admin sections' });
    fireEvent.click(screen.getByRole('button', { name: 'Edit Growth' }));
    fireEvent.change(screen.getByDisplayValue('Growth'), { target: { value: 'Scale' } });
    fireEvent.change(picker, { target: { value: 'users' } });
    expect(screen.getAllByRole('alertdialog')).toHaveLength(1);
    fireEvent.click(screen.getByRole('button', { name: 'Keep editing' }));
    expect(changeTab).not.toHaveBeenCalled();
    expect(screen.getByDisplayValue('Scale')).toBeTruthy();
    fireEvent.change(picker, { target: { value: 'users' } });
    fireEvent.click(screen.getByRole('button', { name: 'Discard changes' }));
    expect(changeTab).toHaveBeenCalledExactlyOnceWith('users');
    expect(screen.queryByRole('alertdialog')).toBeNull();
  });

  it('validates unmounted billing tabs and switches to the failing tab on submit', () => {
    reads.set('platform:plans', { data: [plan] });
    render(<ErpPlatformConsole tab="billing" canManage isOwner />);

    fireEvent.click(screen.getByRole('button', { name: 'New plan' }));
    const editor = within(screen.getByRole('dialog', { name: 'New billing plan' }));

    // Jump straight to Modules & Limits without filling Plan code/name.
    fireEvent.click(editor.getByRole('tab', { name: /Modules & Limits/ }));
    fireEvent.click(editor.getByRole('button', { name: 'Save plan' }));
    expect(savePlatformPlan).not.toHaveBeenCalled();
    expect(editor.getByRole('tab', { name: /^Plan/ }).getAttribute('aria-selected')).toBe('true');

    // Fill Plan tab but leave monthly/yearly prices invalid and submit from Modules & Limits.
    fireEvent.change(editor.getByPlaceholderText('growth'), { target: { value: 'starter' } });
    fireEvent.change(editor.getByRole('textbox', { name: /^Name/ }), {
      target: { value: 'Starter' },
    });
    fireEvent.click(editor.getByRole('tab', { name: /Pricing/ }));
    fireEvent.change(editor.getByLabelText(/Monthly price/), { target: { value: 'bad' } });
    fireEvent.click(editor.getByRole('tab', { name: /Modules & Limits/ }));
    fireEvent.click(editor.getByRole('button', { name: 'Save plan' }));
    expect(savePlatformPlan).not.toHaveBeenCalled();
    expect(editor.getByRole('tab', { name: /Pricing/ }).getAttribute('aria-selected')).toBe('true');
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
    fireEvent.click(confirm().getByRole('button', { name: 'Keep editing' }));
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
    const view = render(<ErpPlatformConsole tab="templates" isOwner />);
    fireEvent.click(screen.getByRole('button', { name: 'System settings' }));
    const search = screen.getByRole('searchbox', { name: 'Search settings' });
    fireEvent.change(search, { target: { value: 'policy-note' } });
    expect(screen.getByText('No matching settings')).toBeTruthy();
    fireEvent.change(search, { target: { value: 'travel' } });
    fireEvent.click(screen.getByRole('button', { name: 'View' }));
    const dialog = within(screen.getByRole('dialog', { name: 'View settings entry' }));
    expect(dialog.getByDisplayValue(/policy-note/).closest('fieldset')?.disabled).toBe(true);
    expect(dialog.queryByRole('button', { name: 'Format JSON' })).toBeNull();
    // Non-owner delegates must not see owner-only System settings tab.
    view.rerender(<ErpPlatformConsole tab="templates" canManage />);
    expect(screen.queryByRole('button', { name: 'System settings' })).toBeNull();
  });
});

describe('Governance', () => {
  it('removes the cross-tenant inspector and export immediately after losing owner access', () => {
    reads.set('platform:entity:Tenant:', {
      data: { items: [{ id: 'private', name: 'Orchid', tenant_id: 'tenant-7' }] },
    });
    const view = render(<ErpPlatformConsole tab="governance" canManage isOwner />);
    fireEvent.click(screen.getByRole('button', { name: 'Cross-tenant records' }));
    expect(screen.getByRole<HTMLButtonElement>('button', { name: 'Export JSON' }).disabled).toBe(
      false,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Orchid' }));
    expect(screen.getByLabelText('Record details').textContent).toContain('tenant-7');
    view.rerender(<ErpPlatformConsole tab="governance" canManage />);
    expect(screen.queryByRole('dialog')).toBeNull();
    expect(screen.queryByText('Orchid')).toBeNull();
    expect(screen.queryByText('Export JSON')).toBeNull();
    expect(screen.queryByText('Cross-tenant records')).toBeNull();
    expect(screen.getByRole('button', { name: 'Audit logs' }).getAttribute('aria-pressed')).toBe(
      'true',
    );
  });

  it('retains only flagged events in the security view and drops details when reads fail', () => {
    const key = 'platform:audit-logs';
    const data = [
      { id: 'evt', action: 'login_failure', actor_email: 'demo@example.test' },
      { id: 'other', action: 'invoice.issued' },
    ];
    reads.set(key, { data });
    const view = render(<ErpPlatformConsole tab="governance" />);
    fireEvent.click(screen.getByRole('button', { name: 'Security alerts' }));
    expect(screen.queryByText('invoice.issued')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Inspect login_failure evt' }));
    expect(screen.getByLabelText('Record details').textContent).toContain('demo@example.test');
    reads.set(key, { data, error: 'Access denied' });
    view.rerender(<ErpPlatformConsole tab="governance" />);
    expect(screen.queryByRole('dialog')).toBeNull();
    expect(screen.queryByText('No flagged security events')).toBeNull();
    expect(screen.getByRole('alert').textContent).toContain('Access denied');
  });
});

describe('Feature flag revisions', () => {
  it('guards edits on tenant switch and keeps failed revision reads inaccessible', () => {
    reads.set('platform:tenants', { data: tenants });
    reads.set('platform:feature-flags:default', { data: [] });
    reads.set('platform:feature-flags:a', { data: [], error: 'Revision unavailable' });
    const view = render(<ErpPlatformConsole tab="flags" canManage />);
    fireEvent.click(screen.getByRole('button', { name: 'Loyalty rules' }));
    expect(screen.getByText('Changed')).toBeTruthy();
    fireEvent.change(screen.getByLabelText('Target tenant'), { target: { value: 'a' } });
    const confirm = () => within(screen.getByRole('alertdialog', { name: 'Discard changes?' }));
    fireEvent.click(confirm().getByRole('button', { name: 'Keep editing' }));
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
    expect(screen.getByRole('button', { name: 'Loyalty rules' })).toBeTruthy();
  });

  it('guards both section pickers and retains the controlled route contract', () => {
    reads.set('platform:tenants', { data: tenants });
    reads.set('platform:feature-flags:default', { data: [] });
    const changeTab = vi.fn();
    render(<ErpPlatformConsole tab="flags" onTabChange={changeTab} canManage />);
    const navigation = screen.getByRole('navigation', { name: 'Platform admin sections' });
    const settings = within(navigation).getByRole('group', { name: 'Configuration' });
    for (const button of within(navigation).getAllByRole('button')) {
      expect(button.querySelector('svg[aria-hidden="true"]')).toBeTruthy();
    }
    const picker = screen.getByRole('combobox', { name: 'Platform admin sections' });
    expect(picker.closest('label')?.querySelector('svg.lucide-flag')).toBeTruthy();
    expect(
      within(settings).getByRole('button', { name: 'Feature flags' }).getAttribute('aria-current'),
    ).toBe('page');
    fireEvent.click(screen.getByRole('button', { name: 'Loyalty rules' }));
    fireEvent.click(within(settings).getByRole('button', { name: 'Tenant modules' }));
    const confirm = () => within(screen.getByRole('alertdialog', { name: 'Discard changes?' }));
    expect(changeTab).not.toHaveBeenCalled();
    fireEvent.click(confirm().getByRole('button', { name: 'Keep editing' }));
    expect(screen.getByText('Changed')).toBeTruthy();

    fireEvent.change(picker, { target: { value: 'plugins' } });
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
      screen.getByRole('button', { name: 'Loyalty rules' }).getAttribute('aria-pressed');
    expect(loyalty()).toBe('true');

    reads.set('platform:feature-flags:default', {
      data: [{ id: 'pending', status: 'pending_approval', flags: { pos_loyalty_program: true } }],
    });
    view.rerender(<ErpPlatformConsole tab="flags" canManage />);
    expect(loyalty()).toBe('false');
  });
});

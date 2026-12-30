/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { connectErpWorkspace, resetErpSessionForTests } from '@erp-platform/api/session';
import * as client from '@erp-platform/api/client';
import { readDeliveries } from '../lib/webhookLogs';

const mocks = vi.hoisted(() => ({
  fixtures: {} as Record<string, unknown>,
  errors: {} as Record<string, string>,
  loaders: new Map<string, (signal: AbortSignal) => unknown>(),
  reload: vi.fn(),
}));

vi.mock('@erp/hooks/useErpSession', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@erp/hooks/useErpSession')>();
  return {
    ...actual,
    useErpBootstrap: () => ({
      data: {
        enabledModules: new Set<string>(),
        companies: [],
        permissions: null,
        role: 'tenant_admin',
        authMode: 'standalone',
      },
      loading: false,
      error: null,
      errorStatus: null,
      reload: vi.fn(),
    }),
    useErpCan: () => () => true,
    useErpRole: () => 'tenant_admin',
  };
});

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null, load: (signal: AbortSignal) => unknown) => {
    if (key) mocks.loaders.set(key, load);
    return {
      data: key === null ? undefined : mocks.fixtures[key],
      loading: false,
      error: key === null ? null : (mocks.errors[key] ?? null),
      errorStatus: null,
      reload: () => mocks.reload(key),
    };
  },
}));

vi.mock('@erp/hooks/useErpWorkspaces', () => ({
  useErpCurrentWorkspace: () => undefined,
}));

import ApiKeysPage from './ApiKeysPage';
import BillingPage from './BillingPage';
import { AssignRoleSheet } from './AssignRoleSheet';
import { EditAssignmentSheet } from './EditAssignmentSheet';
import { PasswordResetSheet } from './PasswordResetSheet';
import { parseRoleSettings } from '../lib/roleRules';
import { RoleDetail } from './RoleDetail';
import SecurityPage from './SecurityPage';
import SsoPage from './SsoPage';
import WebhookDeliveriesPage from './WebhookDeliveriesPage';
import { DeliveryDetail } from './DeliveryDetail';

function renderAt(element: ReactNode, path = '/', route = '/') {
  return render(
    <MemoryRouter initialEntries={[path]}>
      <Routes>
        <Route path={route} element={element} />
      </Routes>
    </MemoryRouter>,
  );
}

function describedText(element: Element): string {
  return (element.getAttribute('aria-describedby') ?? '')
    .split(/\s+/)
    .filter(Boolean)
    .map((id) => document.getElementById(id)?.textContent ?? '')
    .join(' ');
}

beforeEach(() => {
  resetErpSessionForTests();
  connectErpWorkspace({ tenantId: 't-1', companyId: 'c-1' }, 'pad-1');
  mocks.errors = {};
  mocks.fixtures = {
    'access:assignments:pick:all:an': {
      items: [{ id: 'u-1', email: 'ana@acme.io', full_name: 'Ana Lima' }],
    },
    'access:assignments:custom-roles': [],
    'access:security:allowlist:t-1': { allowedCidrs: [], enforceOnWeb: false, enforceOnApi: false },
    'access:sso': {
      enabled: true,
      providerLabel: 'Okta',
      issuer: 'https://acme.okta.test',
      clientId: 'client',
      hasClientSecret: true,
      domainAllowlist: ['acme.io'],
      signInRedirectUri: 'https://app.test/cb',
      trustProviderEmail: false,
    },
  };
});

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  mocks.loaders.clear();
  mocks.reload.mockClear();
  resetErpSessionForTests();
});

describe('Webhook delivery checks', () => {
  const destination = 'https://hooks.example.test/current';
  const delivery = {
    webhook_id: 'w-1',
    id: 'd-1',
    event: 'sale.created',
    url: 'https://hooks.example.test/original',
    status_code: 500,
    dead_letter: true,
    payload_snapshot: { value: 42 },
  };
  const row = readDeliveries({ items: [delivery] }).rows[0]!;
  const show = () =>
    renderAt(
      <DeliveryDetail webhookId="w-1" row={row} retryUrl={destination} onRetried={vi.fn()} />,
    );

  it('reads an exact delivery from a direct link outside the current page and rejects mismatches', async () => {
    const call = vi
      .spyOn(client, 'callErpFunction')
      .mockResolvedValueOnce({ items: [{ ...delivery, webhook_id: 'w-2' }] });
    mocks.fixtures['access:webhook:w-1'] = { id: 'w-1', url: destination, status: 'active' };
    mocks.fixtures['access:webhook-deliveries:w-1:list:::1'] = { rows: [], total: 0 };
    renderAt(<WebhookDeliveriesPage />, '/webhooks/w-1?delivery=d-1', '/webhooks/:webhookId');
    expect(screen.getByRole('dialog', { name: 'Delivery details' })).toBeTruthy();
    const signal = new AbortController().signal;
    const read = mocks.loaders.get('access:webhook-log:d-1')!;
    await expect(read(signal)).rejects.toThrow('could not be verified');
    expect(call).toHaveBeenCalledWith(
      'getWebhookLogs',
      { webhook_id: 'w-1', log_id: 'd-1', page: 1, size: 1 },
      signal,
    );
  });

  it('disables retry until a full delivery is verified and lets the user refresh it', () => {
    show();
    const send = screen.getByRole('button', { name: 'Send again' });
    expect(send.getAttribute('aria-disabled')).toBe('true');
    fireEvent.click(send);
    expect(screen.queryByRole('alertdialog')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Refresh status' }));
    expect(mocks.reload).toHaveBeenCalledWith('access:webhook-log:d-1');
  });

  it('keeps retry focus when the latest delivery check fails', () => {
    mocks.fixtures['access:webhook-log:d-1'] = row;
    const view = show();
    const send = screen.getByRole('button', { name: 'Send again' });
    send.focus();
    mocks.errors['access:webhook-log:d-1'] = 'Network down';
    view.rerender(
      <MemoryRouter>
        <Routes>
          <Route
            path="/"
            element={
              <DeliveryDetail
                webhookId="w-1"
                row={row}
                retryUrl={destination}
                onRetried={vi.fn()}
              />
            }
          />
        </Routes>
      </MemoryRouter>,
    );
    expect(document.activeElement).toBe(send);
    expect(send.getAttribute('aria-disabled')).toBe('true');
    expect(screen.getByText('Could not load what was sent. Network down')).toBeTruthy();
  });

  it('refreshes the webhook and log together and restricts test sends when paused', () => {
    mocks.fixtures['access:webhook:w-1'] = { id: 'w-1', url: destination, status: 'inactive' };
    mocks.fixtures['access:webhook-deliveries:w-1:list:::1'] = { rows: [], total: 0 };
    renderAt(<WebhookDeliveriesPage />, '/webhooks/w-1', '/webhooks/:webhookId');
    expect(
      screen.getByRole<HTMLButtonElement>('button', { name: 'Send test event' }).disabled,
    ).toBe(true);
    fireEvent.click(screen.getByRole('button', { name: 'Refresh' }));
    expect(mocks.reload).toHaveBeenCalledWith('access:webhook:w-1');
    expect(mocks.reload).toHaveBeenCalledWith('access:webhook-deliveries:w-1:list:::1');
    expect(mocks.reload).toHaveBeenCalledWith('access:webhook-deliveries:w-1:counts');
    fireEvent.change(screen.getByLabelText('Sort deliveries'), { target: { value: 'created_at' } });
    expect(mocks.loaders.has('access:webhook-deliveries:w-1:list:::1:created_at')).toBe(true);
  });

  it('checks the destination again before retrying and stops when it changed', async () => {
    mocks.fixtures['access:webhook-log:d-1'] = row;
    const call = vi
      .spyOn(client, 'callErpFunction')
      .mockResolvedValueOnce({ items: [delivery] })
      .mockResolvedValueOnce({
        items: [{ id: 'w-1', status: 'active', url: 'https://hooks.example.test/changed' }],
      });
    show();
    fireEvent.click(screen.getByRole('button', { name: 'Send again' }));
    const dialog = screen.getByRole('alertdialog');
    expect(dialog.textContent).toContain(destination);
    fireEvent.click(within(dialog).getByRole('button', { name: 'Send again' }));
    await waitFor(() => expect(screen.queryByRole('alertdialog')).toBeNull());
    expect(call).toHaveBeenCalledTimes(2);
  });

  it('confirms a verified retry once and prevents duplicate sends after acceptance', async () => {
    mocks.fixtures['access:webhook-log:d-1'] = row;
    const call = vi
      .spyOn(client, 'callErpFunction')
      .mockResolvedValueOnce({ items: [delivery] })
      .mockResolvedValueOnce({ items: [{ id: 'w-1', status: 'active', url: destination }] })
      .mockResolvedValueOnce({ success: true });
    show();
    fireEvent.click(screen.getByRole('button', { name: 'Send again' }));
    const confirm = within(screen.getByRole('alertdialog')).getByRole('button', {
      name: 'Send again',
    });
    fireEvent.click(confirm);
    fireEvent.click(confirm);
    await waitFor(() => expect(screen.getByText('Accepted on retry')).toBeTruthy());
    expect(call).toHaveBeenCalledTimes(3);
    expect(call).toHaveBeenLastCalledWith('retryDeadLetter', { log_id: 'd-1' });
    expect(screen.queryByRole('button', { name: 'Send again' })).toBeNull();
  });
});

describe('Give someone a role', () => {
  it('names the person search by its label alone and keeps the matches outside it', () => {
    render(
      <MemoryRouter>
        <AssignRoleSheet open onClose={vi.fn()} companyId="c-1" />
      </MemoryRouter>,
    );
    const search = screen.getByRole('searchbox', { name: 'Person' });
    fireEvent.change(search, { target: { value: 'an' } });
    expect(screen.getByRole('searchbox', { name: 'Person' })).toBe(search);
    expect(search.getAttribute('aria-required')).toBe('true');
    expect(describedText(search)).toContain('at least two letters');
    const match = screen.getByRole('button', { name: /Ana Lima/ });
    expect(match.closest('label')).toBeNull();
    expect(screen.getByRole('combobox', { name: 'Role' }).getAttribute('aria-required')).toBe(
      'true',
    );
  });
});

describe('Billing renewal', () => {
  it('says a cancelled subscription ended instead of renewing', () => {
    Object.assign(mocks.fixtures, {
      'access:billing:subscription': {
        planCode: 'pro',
        status: 'canceled',
        quantity: 1,
        cancelAtPeriodEnd: false,
        currentPeriodStart: '2026-11-01',
        currentPeriodEnd: '2026-12-31',
        trialEnd: '',
        canceledAt: '2026-11-20T10:00:00Z',
        endedAt: '2026-11-20T10:00:00Z',
      },
      'access:billing:methods': [],
      'access:billing:invoices': [],
      'access:billing:plans': [],
    });
    renderAt(<BillingPage />);
    const glance = screen.getByLabelText('Billing at a glance').textContent ?? '';
    expect(glance).toContain('Ended');
    expect(glance).toContain('Will not renew');
    expect(glance).not.toContain('Renews');
    expect(screen.getByText(/^The subscription ended on .+ and will not renew\.$/)).toBeTruthy();
  });
});

describe('Single sign-on', () => {
  it('describes the redirect address without putting its Copy button in a label', () => {
    renderAt(<SsoPage />);
    const value = screen.getByRole('textbox', { name: 'Redirect address' });
    expect(describedText(value)).toContain('sign-in redirect URI');
    expect(screen.getByRole('button', { name: 'Copy' }).closest('label')).toBeNull();
  });
});

describe('Load failures inside sheets and strips', () => {
  it('shows a compact row when a role’s permissions fail inside its sheet', () => {
    mocks.errors['access:role:r-9'] = 'Nope';
    render(
      <MemoryRouter>
        <RoleDetail
          role={{ id: 'r-9', name: 'Night shift', is_system_role: false }}
          onDeleted={vi.fn()}
          onUpdated={vi.fn()}
        />
      </MemoryRouter>,
    );
    expect(screen.getByRole('alert').textContent).toMatch(/^Could not load its permissions\. Nope/);
    expect(screen.getByRole('button', { name: 'Try again' })).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Edit the role' })).toHaveProperty('disabled', true);
  });

  it('puts a compact row in place of the delivery figures and names a failed webhook lookup', () => {
    mocks.errors['access:webhook-deliveries:w-1:counts'] = 'Counts down';
    mocks.errors['access:webhook:w-1'] = 'Lookup down';
    mocks.fixtures['access:webhook-deliveries:w-1:list:::1'] = { rows: [], total: 0 };
    renderAt(<WebhookDeliveriesPage />, '/webhooks/w-1', '/webhooks/:webhookId');
    const alerts = screen.getAllByRole('alert').map((el) => el.textContent ?? '');
    expect(alerts).toHaveLength(1);
    expect(alerts[0]).toMatch(/^Could not load the delivery counts\. Counts down/);
    expect(
      screen
        .getAllByRole('status')
        .some((el) =>
          (el.textContent ?? '').startsWith(
            'Could not load this webhook’s address and events. Lookup down',
          ),
        ),
    ).toBe(true);
    expect(screen.getByRole('table', { name: 'Deliveries' })).toBeTruthy();
  });

  it('keeps the last delivery figures and notes a failed refresh without taking focus', () => {
    mocks.fixtures['access:webhook-deliveries:w-1:counts'] = {
      all: 10,
      delivered: 9,
      failed: 1,
      dead: 0,
    };
    mocks.errors['access:webhook-deliveries:w-1:counts'] = 'Counts down';
    mocks.fixtures['access:webhook-deliveries:w-1:list:::1'] = { rows: [], total: 0 };
    renderAt(<WebhookDeliveriesPage />, '/webhooks/w-1', '/webhooks/:webhookId');
    expect(screen.getByLabelText('Deliveries at a glance').textContent).toContain('90%');
    const note = screen
      .getAllByRole('status')
      .find((el) =>
        (el.textContent ?? '').startsWith('Could not load the latest delivery counts.'),
      );
    expect(note).toBeTruthy();
    expect(screen.queryAllByRole('alert')).toHaveLength(0);
    expect(document.activeElement).toBe(document.body);
  });

  it('keeps the compact rows quiet when the delivery log already raised the failure', () => {
    mocks.errors['access:webhook-deliveries:w-1:counts'] = 'Counts down';
    mocks.errors['access:webhook:w-1'] = 'Lookup down';
    mocks.errors['access:webhook-deliveries:w-1:list:::1'] = 'Log down';
    renderAt(<WebhookDeliveriesPage />, '/webhooks/w-1', '/webhooks/:webhookId');
    const alerts = screen.getAllByRole('alert');
    expect(alerts).toHaveLength(1);
    expect(alerts[0]!.textContent).toContain('Deliveries could not load');
    const quiet = screen.getAllByRole('status').map((el) => el.textContent ?? '');
    expect(quiet.some((t) => t.startsWith('Could not load the delivery counts.'))).toBe(true);
    expect(quiet.some((t) => t.startsWith('Could not load this webhook’s address'))).toBe(true);
    expect(document.activeElement).toBe(document.body);
  });

  it('keeps a failed security figure in the strip instead of dropping it', () => {
    mocks.errors['access:security:mfa'] = 'Policy down';
    renderAt(<SecurityPage />);
    const strip = screen.getByLabelText('Security at a glance');
    expect(strip.textContent).toContain('Two-step sign-in');
    expect(strip.textContent).toContain('Could not load');
    expect(screen.getByText('The policy could not load')).toBeTruthy();
  });
});

describe('Form errors and unsaved changes', () => {
  it('flags an unnamed API key on its field and asks before dropping a typed one', () => {
    mocks.fixtures['access:api-keys'] = [];
    renderAt(<ApiKeysPage />);
    fireEvent.keyDown(document.body, { key: 'n' });
    const sheet = screen.getByRole('dialog', { name: 'New API key' });
    const name = within(sheet).getByRole('textbox', { name: 'Name' });
    fireEvent.submit(name.closest('form')!);
    expect(name.getAttribute('aria-invalid')).toBe('true');
    expect(describedText(name)).toContain('Name the key after what uses it.');
    fireEvent.change(name, { target: { value: 'Website orders' } });
    expect(name.getAttribute('aria-invalid')).not.toBe('true');
    fireEvent.click(within(sheet).getByRole('button', { name: 'Cancel' }));
    expect(screen.getByRole('alertdialog', { name: 'Discard changes?' })).toBeTruthy();
  });

  it('closes a pristine assignment at once and asks before dropping a changed end day', () => {
    const onClose = vi.fn();
    const row = {
      key: 'a-1',
      ids: ['a-1'],
      userId: 'u-1',
      name: 'Ana Lima',
      email: 'ana@acme.io',
      roleType: 'cashier',
      roleId: '',
      roleName: '',
      companyId: 'c-1',
      companyName: 'Acme',
      status: 'active',
      isActive: true,
      effective: true,
      validFrom: '2026-01-05',
      expiresAt: '',
      note: '',
      warehouseIds: [],
    };
    render(
      <MemoryRouter>
        <EditAssignmentSheet row={row} onClose={onClose} onAsk={vi.fn()} />
      </MemoryRouter>,
    );
    const sheet = screen.getByRole('dialog', { name: 'Ana Lima' });
    fireEvent.click(within(sheet).getByRole('button', { name: 'Cancel' }));
    expect(onClose).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole('alertdialog')).toBeNull();
    fireEvent.change(within(sheet).getByLabelText('Ends on'), { target: { value: '2027-01-31' } });
    fireEvent.click(within(sheet).getByRole('button', { name: 'Cancel' }));
    expect(onClose).toHaveBeenCalledTimes(1);
    const ask = screen.getByRole('alertdialog', { name: 'Discard changes?' });
    fireEvent.click(within(ask).getByRole('button', { name: 'Discard changes' }));
    expect(onClose).toHaveBeenCalledTimes(2);
  });

  it('puts a password mismatch on the confirmation field', () => {
    render(
      <MemoryRouter>
        <PasswordResetSheet open userId="u-2" name="Grace" onClose={vi.fn()} />
      </MemoryRouter>,
    );
    const sheet = screen.getByRole('dialog', { name: 'Reset password for Grace' });
    const [password, confirm] = [...sheet.querySelectorAll('input[type="password"]')];
    fireEvent.change(password!, { target: { value: 'Long-enough-1' } });
    fireEvent.change(confirm!, { target: { value: 'Long-enough-2' } });
    fireEvent.submit(password!.closest('form')!);
    expect(confirm!.getAttribute('aria-invalid')).toBe('true');
    expect(password!.getAttribute('aria-invalid')).not.toBe('true');
    expect(describedText(confirm!)).toContain('Passwords do not match.');
  });

  it('refuses a password the server would reject before sending it', () => {
    render(
      <MemoryRouter>
        <PasswordResetSheet open userId="u-2" name="Grace" onClose={vi.fn()} />
      </MemoryRouter>,
    );
    const sheet = screen.getByRole('dialog', { name: 'Reset password for Grace' });
    const [password, confirm] = [...sheet.querySelectorAll('input[type="password"]')];
    for (const [value, message] of [
      ['Short-1a', 'at least 12 characters'],
      ['long-enough-1', 'an uppercase letter'],
      ['LongEnoughPass1', 'a symbol'],
    ] as const) {
      fireEvent.change(password!, { target: { value } });
      fireEvent.change(confirm!, { target: { value } });
      fireEvent.submit(password!.closest('form')!);
      expect(password!.getAttribute('aria-invalid')).toBe('true');
      expect(describedText(password!)).toContain(message);
    }
  });

  it('reports an edited permission draft, keeps focus in the list, and guards Cancel', async () => {
    mocks.fixtures['access:role:r-9'] = {
      lines: [],
      settings: parseRoleSettings({
        permissions: [
          { resource: 'invoice', action: 'view', granted: true },
          { resource: 'product', action: 'view', granted: true },
        ],
      }),
    };
    const onDirtyChange = vi.fn();
    const guard = vi.fn();
    render(
      <MemoryRouter>
        <RoleDetail
          role={{ id: 'r-9', name: 'Night shift', is_system_role: false }}
          onDeleted={vi.fn()}
          onUpdated={vi.fn()}
          onDirtyChange={onDirtyChange}
          guard={guard}
        />
      </MemoryRouter>,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Edit the role' }));
    expect(onDirtyChange).toHaveBeenLastCalledWith(false);
    const removeInvoices = screen.getByRole('button', { name: 'Remove Invoices' });
    removeInvoices.focus();
    fireEvent.click(removeInvoices);
    expect(onDirtyChange).toHaveBeenLastCalledWith(true);
    await waitFor(() =>
      expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Remove Products' })),
    );
    fireEvent.click(screen.getByRole('button', { name: 'Remove Products' }));
    await waitFor(() =>
      expect(document.activeElement).toBe(screen.getByRole('combobox', { name: 'Area' })),
    );
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(guard).toHaveBeenCalledTimes(1);
  });
});

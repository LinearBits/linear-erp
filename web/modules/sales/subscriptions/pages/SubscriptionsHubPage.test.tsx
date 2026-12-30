// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { addDays, dayShortLabel, localIsoDay } from '@erp/kit/days';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';

const today = localIsoDay();
const sub = (id: string, extra: Record<string, unknown>) => ({
  id,
  customer_name: `Customer ${id}`,
  plan_name: 'Pro',
  amount: 30,
  billing_cycle: 'monthly',
  status: 'active',
  next_billing_date: addDays(today, 3),
  ...extra,
});
const hub = {
  billing: [
    sub('a', {}),
    sub('b', { next_billing_date: addDays(today, 5) }),
    sub('c', { status: 'overdue', next_billing_date: addDays(today, -4) }),
  ],
  billingSampled: false,
  paused: [sub('p', { status: 'paused', billing_cycle: 'quarterly' })],
  cancelled: [],
  counts: { pending: 2, active: 2, paused: 3, overdue: 1, cancelled: 0 },
};

const reload = vi.fn();
const read: { data: unknown; error: string | null; errorStatus?: number | null } = {
  data: hub,
  error: null,
};
const callErpFunction = vi.fn();
const denied = new Set<string>();
const announce = vi.hoisted(() => vi.fn());

vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  announce,
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: () => ({
    ...read,
    loading: false,
    reload,
    updatedAt: read.data ? Date.now() - 120_000 : null,
  }),
}));
vi.mock('@erp-platform/api/client', () => ({
  listEntities: vi.fn(),
  callErpFunction: (...args: unknown[]) => callErpFunction(...args),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (permission: string) => !denied.has(permission),
  useErpCurrency: () => 'USD',
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({
    title,
    actions,
    children,
  }: {
    readonly title: string;
    readonly actions?: ReactNode;
    readonly children: ReactNode;
  }) => (
    <section aria-label={title}>
      <div>{actions}</div>
      {children}
    </section>
  ),
}));

import SubscriptionsHubPage from './SubscriptionsHubPage';

afterEach(() => {
  cleanup();
  reload.mockClear();
  callErpFunction.mockReset();
  denied.clear();
  announce.mockClear();
  read.data = hub;
  read.error = null;
  read.errorStatus = null;
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

const page = () => (
  <MemoryRouter initialEntries={['/erp/subscriptions']}>
    <SubscriptionsHubPage />
  </MemoryRouter>
);

describe('SubscriptionsHubPage', () => {
  it('narrows renewals and their amounts to a selected billing day', () => {
    render(page());
    const day = screen.getByRole('combobox', { name: 'Billing day' });
    fireEvent.change(day, { target: { value: addDays(today, 5) } });
    const list = within(screen.getByRole('list', { name: 'Renewals coming up' }));
    expect(list.getByText('Customer b')).toBeTruthy();
    expect(list.queryByText('Customer a')).toBeNull();
    expect(screen.getByText('$30.00 due')).toBeTruthy();
  });

  it('shows an active past-due renewal without a billing error and isolates follow-ups', () => {
    read.data = {
      ...hub,
      billing: [...hub.billing, sub('old', { next_billing_date: addDays(today, -2) })],
    };
    render(page());
    fireEvent.click(screen.getByRole('switch', { name: 'Needs follow-up' }));
    const list = within(screen.getByRole('list', { name: 'Renewals coming up' }));
    expect(list.getByText('Customer old')).toBeTruthy();
    expect(list.queryByText('Customer a')).toBeNull();
    expect(list.getByText(/Past due/)).toBeTruthy();
  });

  it('links the last invoice only with invoice access', () => {
    read.data = { ...hub, billing: [sub('a', { last_invoice_id: 'inv 1' })] };
    const view = render(page());
    expect(screen.getByRole('link', { name: 'Last invoice' }).getAttribute('href')).toBe(
      '/erp/sales/invoices?record=inv%201',
    );
    denied.add('invoices:view');
    view.rerender(page());
    expect(screen.queryByRole('link', { name: 'Last invoice' })).toBeNull();
  });

  it('pages and searches loaded subscriptions without changing total counts or taking an action', () => {
    read.data = {
      ...hub,
      paused: Array.from({ length: 12 }, (_, i) =>
        sub(String(i + 1), { status: 'paused', subscription_number: `SUB-${i + 1}` }),
      ),
      counts: { ...hub.counts, paused: 14 },
    };
    render(page());
    const paused = within(screen.getByRole('region', { name: /^Paused/ }));
    expect(paused.getByText('Showing 8 of 14 subscriptions')).toBeTruthy();
    expect(paused.getByText('Searching 12 loaded subscriptions')).toBeTruthy();
    fireEvent.click(paused.getByRole('button', { name: 'Next page' }));
    expect(paused.getByText('Customer 12')).toBeTruthy();
    const search = paused.getByRole('searchbox', { name: 'Search paused subscriptions' });
    fireEvent.change(search, { target: { value: 'SUB-2' } });
    expect(paused.getByText('Customer 2')).toBeTruthy();
    expect(paused.queryByText('Customer 12')).toBeNull();
    fireEvent.change(search, { target: { value: 'missing' } });
    fireEvent.click(paused.getByRole('button', { name: 'Clear search' }));
    expect(paused.getByText('Customer 1')).toBeTruthy();
    expect(callErpFunction).not.toHaveBeenCalled();
  });

  it('shows why the dunning rule paused a subscription and that nobody could be told', () => {
    read.data = {
      ...hub,
      paused: [
        sub('p', {
          status: 'paused',
          raw_payload: {
            dunning: {
              status: 'paused',
              reason: 'Unpaid for two weeks',
              problem: 'The customer was not told: there is no email address on their card.',
            },
          },
        }),
      ],
    };
    render(page());
    const list = within(screen.getByRole('list', { name: 'Paused subscriptions' }));
    expect(
      list.getByText(
        'Unpaid for two weeks. The customer was not told: there is no email address on their card.',
      ),
    ).toBeTruthy();
  });

  it('lists a subscription that could not be billed among the renewals, with the reason', () => {
    read.data = {
      ...hub,
      billing: [
        ...hub.billing,
        sub('late', {
          next_billing_date: addDays(today, -2),
          raw_payload: { billing_problem: 'This subscription has no price; enter its amount.' },
        }),
      ],
    };
    render(page());
    const list = within(screen.getByRole('list', { name: 'Renewals coming up' }));
    expect(list.getByText('Customer late')).toBeTruthy();
    expect(
      list.getByText('Not billed. This subscription has no price; enter its amount.'),
    ).toBeTruthy();
  });

  it('names quick actions by their subscription context and drops private rows after access is revoked', () => {
    const view = render(page());
    const list = within(screen.getByRole('list', { name: 'Paused subscriptions' }));
    const cancel = list.getByRole('button', { name: 'Cancel' });
    expect(cancel.getAttribute('aria-describedby')).toBe(
      list.getByRole('link', { name: /Customer p/ }).id,
    );
    fireEvent.click(cancel);
    read.error = 'Access denied';
    read.errorStatus = 403;
    view.rerender(page());
    expect(screen.queryByRole('dialog')).toBeNull();
    expect(screen.queryByText('Customer p')).toBeNull();
    expect(screen.queryByLabelText('Subscription figures')).toBeNull();
    expect(callErpFunction).not.toHaveBeenCalled();
  });

  it('removes stale cancellation details immediately if a paused subscription disappears', () => {
    const view = render(page());
    fireEvent.click(
      within(screen.getByRole('list', { name: 'Paused subscriptions' })).getByRole('button', {
        name: 'Cancel',
      }),
    );
    expect(screen.getByRole('dialog')).toBeTruthy();
    read.data = { ...hub, paused: [] };
    view.rerender(page());
    expect(screen.queryByRole('dialog')).toBeNull();
    expect(callErpFunction).not.toHaveBeenCalled();
  });

  it('lists renewals with their billing day and says how much of a list it shows', () => {
    render(page());
    const renewals = screen.getByRole('list', { name: 'Renewals coming up' });
    expect(
      within(renewals)
        .getAllByRole('link')
        .map((link) => link.textContent),
    ).toEqual(['Customer aPro', 'Customer bPro']);
    const due = renewals.querySelector('time');
    expect(due?.getAttribute('dateTime')).toBe(addDays(today, 3));
    expect(due?.textContent).toBe(dayShortLabel(addDays(today, 3)));
    const paused = screen.getByRole('region', { name: /^Paused/ });
    expect(within(paused).getByText('Quarterly')).toBeTruthy();
    expect(within(paused).getByText('Showing 1 of 3 subscriptions')).toBeTruthy();
    expect(screen.getByText(/^Updated/)).toBeTruthy();
    expect(
      screen.getByRole('link', { name: 'New subscription' }).getAttribute('aria-keyshortcuts'),
    ).toBe('n');
  });

  it('moves focus to the next row when a step takes the focused row out of its list', () => {
    const { rerender } = render(page());
    const renewals = screen.getByRole('list', { name: 'Renewals coming up' });
    const pause = within(renewals).getAllByRole('button', { name: 'Pause' })[0];
    if (!pause) throw new Error('no pause button');
    pause.focus();
    read.data = { ...hub, billing: hub.billing.slice(1) };
    pause.blur();
    rerender(page());
    expect(document.activeElement?.textContent).toBe('Customer bPro');
  });

  it('keeps focus in a list whose last row a step takes away', () => {
    const { rerender } = render(page());
    const paused = screen.getByRole('list', { name: 'Paused subscriptions' });
    const resume = within(paused).getByRole('button', { name: 'Resume' });
    resume.focus();
    read.data = { ...hub, paused: [] };
    resume.blur();
    rerender(page());
    const section = screen.getByRole('region', { name: /^Paused/ });
    expect(within(section).getByText('No paused subscriptions')).toBeTruthy();
    expect(section.contains(document.activeElement)).toBe(true);
    expect(document.activeElement?.textContent).toContain('No paused subscriptions');
    expect(document.activeElement?.hasAttribute('data-erp-landing')).toBe(true);
  });

  it('keeps focus on a quick step while it runs and after it fails', async () => {
    let refuse: (reason: Error) => void = () => undefined;
    callErpFunction.mockReturnValue(new Promise((_, reject) => (refuse = reject)));
    render(page());
    const renewals = screen.getByRole('list', { name: 'Renewals coming up' });
    const [pause, other] = within(renewals).getAllByRole('button', {
      name: 'Pause',
    });
    if (!pause || !other) throw new Error('no pause buttons');
    pause.focus();
    fireEvent.click(pause);
    expect(callErpFunction).toHaveBeenCalledWith('pauseSubscription', {
      id: 'a',
    });
    expect(pause.hasAttribute('disabled')).toBe(false);
    expect(pause.getAttribute('aria-busy')).toBe('true');
    expect(other.hasAttribute('disabled')).toBe(true);
    fireEvent.click(pause);
    expect(callErpFunction).toHaveBeenCalledTimes(1);
    refuse(new Error('Billing is locked.'));
    await waitFor(() => expect(pause.getAttribute('aria-busy')).not.toBe('true'));
    expect(document.activeElement).toBe(pause);
    expect(other.hasAttribute('disabled')).toBe(false);
  });

  it('reads a midnight-UTC billing date as its calendar day', () => {
    read.data = {
      ...hub,
      billing: [sub('a', { next_billing_date: `${addDays(today, 3)}T00:00:00Z` })],
    };
    render(page());
    const renewals = screen.getByRole('list', { name: 'Renewals coming up' });
    expect(renewals.querySelector('time')?.getAttribute('dateTime')).toBe(addDays(today, 3));
  });

  it('keeps the figures and says so quietly when a refresh fails', () => {
    read.error = 'The server is away.';
    render(page());
    expect(screen.queryByRole('alert')).toBeNull();
    const status = screen
      .getAllByRole('status')
      .find((node) => node.textContent?.includes('Could not load subscriptions.'));
    if (!status) throw new Error('no refresh failure');
    expect(screen.getByLabelText('Subscription figures')).toBeTruthy();
    expect(announce).toHaveBeenCalledWith(
      'Could not load subscriptions. The server is away.',
      'polite',
      { merge: true },
    );
    fireEvent.click(within(status).getByRole('button', { name: 'Try again' }));
    expect(reload).toHaveBeenCalled();
  });

  it('offers a retry instead of empty panels when nothing could be read', () => {
    read.data = undefined;
    read.error = 'The server is away.';
    render(page());
    const alert = screen.getByRole('alert');
    expect(alert.textContent).toContain('Could not load subscriptions.');
    expect(screen.queryByText('Nobody is behind on payment')).toBeNull();
    fireEvent.click(within(alert).getByRole('button', { name: 'Try again' }));
    expect(reload).toHaveBeenCalled();
  });
});

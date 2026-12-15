// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import type { CollectionAccount, CollectionsWorklist } from '../lib/collections';

const account = (patch: Partial<CollectionAccount>): CollectionAccount => ({
  party_id: 'big',
  name: 'Cairo Bakery',
  email: 'ap@bakery.example',
  phone: '',
  over_credit_limit: true,
  outstanding: 7000,
  overdue: 5000,
  not_yet_due: 2000,
  credits: 0,
  oldest_due: '2026-11-11',
  days_overdue: 20,
  overdue_docs: 1,
  open_docs: 2,
  stage: 'second_notice',
  weight: 100000,
  invoices: [{ id: 'i1', number: 'INV-1', due: '2026-11-11', days_overdue: 20, amount: 5000 }],
  ...patch,
});

const worklist: CollectionsWorklist = {
  as_of: '2026-12-01',
  policy: { reminder_days: 1, second_notice_days: 15, final_notice_days: 45, escalate_days: 90 },
  truncated: false,
  summary: {
    outstanding: 8180,
    overdue: 5380,
    overdue_share: 65.8,
    accounts: 4,
    overdue_accounts: 3,
    average_days_overdue: 25.4,
    stages: [
      { stage: 'current', accounts: 1, overdue: 0 },
      { stage: 'reminder', accounts: 1, overdue: 80 },
      { stage: 'second_notice', accounts: 1, overdue: 5000 },
      { stage: 'final_notice', accounts: 0, overdue: 0 },
      { stage: 'escalate', accounts: 1, overdue: 300 },
    ],
  },
  accounts: [
    account({}),
    account({
      party_id: 'old',
      name: 'Nile Cafe',
      email: '',
      phone: '+201000000003',
      over_credit_limit: false,
      outstanding: 300,
      overdue: 300,
      not_yet_due: 0,
      credits: 120,
      oldest_due: '2026-08-03',
      days_overdue: 120,
      overdue_docs: 12,
      stage: 'escalate',
      invoices: [{ id: 'i3', number: 'INV-3', due: '2026-08-03', days_overdue: 120, amount: 300 }],
    }),
    account({
      party_id: 'gone',
      name: '',
      email: '',
      over_credit_limit: false,
      outstanding: 80,
      overdue: 80,
      not_yet_due: 0,
      days_overdue: 1,
      stage: 'reminder',
      invoices: [],
    }),
  ],
};

const state = vi.hoisted(() => ({ worklist: null as unknown, error: null as string | null }));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: () => ({
    data: state.worklist,
    loading: false,
    error: state.error,
    reload: vi.fn(),
  }),
}));
vi.mock('@erp-platform/api/client', () => ({ callErpFunction: vi.fn() }));
vi.mock('@erp/hooks/useErpSession', () => ({ useErpCurrency: () => 'USD' }));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ title, children }: { readonly title: string; readonly children: ReactNode }) => (
    <section aria-label={title}>{children}</section>
  ),
  ErpPanel: ({ title, children }: { readonly title?: string; readonly children: ReactNode }) => (
    <section aria-label={title}>{children}</section>
  ),
}));

import CollectionsPage from './CollectionsPage';

const show = () =>
  render(
    <MemoryRouter>
      <CollectionsPage />
    </MemoryRouter>,
  );

beforeEach(() => {
  state.worklist = worklist;
  state.error = null;
});

afterEach(() => {
  cleanup();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

describe('CollectionsPage', () => {
  it('sums up what is overdue and how far along the accounts are', () => {
    show();
    expect(screen.getByText('$5,380.00')).toBeTruthy();
    expect(screen.getByText('66% of the $8,180.00 owed to you')).toBeTruthy();
    expect(screen.getByText('Of 4 who owe something')).toBeTruthy();
    expect(screen.getByText('25 days')).toBeTruthy();
    expect(screen.getByText('1 reminder · 1 second notice · 1 escalate')).toBeTruthy();
    expect(screen.getByText(/Reminder from day 1 past due/)).toBeTruthy();
    expect(screen.getByText(/Nothing is sent from here\./)).toBeTruthy();
  });

  it('lists the accounts in the order given, with their stage and oldest invoice', () => {
    show();
    const table = screen.getByRole('table', { name: 'Customers with invoices past due' });
    const rows = within(table).getAllByRole('row');
    expect(rows).toHaveLength(4);
    const first = rows[1] as HTMLElement;
    expect(within(first).getByText('Cairo Bakery')).toBeTruthy();
    expect(within(first).getByText('Second notice')).toBeTruthy();
    expect(within(first).getByText('Over credit limit')).toBeTruthy();
    expect(within(first).getByText('20 days overdue')).toBeTruthy();
    expect(within(first).getByText('$7,000.00')).toBeTruthy();
    expect(within(rows[2] as HTMLElement).getByText('Escalate')).toBeTruthy();
    expect(within(rows[3] as HTMLElement).getByText('Unnamed customer')).toBeTruthy();
    expect(within(rows[3] as HTMLElement).getByText('1 day overdue')).toBeTruthy();
  });

  it('opens an account with what to do and a payment link per invoice', () => {
    show();
    fireEvent.click(screen.getByText('Cairo Bakery'));
    const sheet = screen.getByRole('dialog');
    expect(within(sheet).getByText('Call, and send a firmer notice.')).toBeTruthy();
    expect(
      within(sheet).getByText('This customer owes more than their credit limit.'),
    ).toBeTruthy();
    expect(
      within(sheet).getByText(
        /\$5,000\.00 overdue of \$7,000\.00 owed; \$2,000\.00 is not due yet\./,
      ),
    ).toBeTruthy();
    const pay =
      within(sheet).getByRole('link', { name: 'Record payment' }).getAttribute('href') ?? '';
    expect(pay.startsWith('/erp/finance/record-payment?')).toBe(true);
    expect(Object.fromEntries(new URLSearchParams(pay.split('?')[1]))).toEqual({
      kind: 'receipt',
      party: 'big',
      invoice: 'i1',
    });
    expect(
      within(sheet).getByRole('link', { name: 'Open the customer' }).getAttribute('href'),
    ).toBe('/erp/customers/profile?id=big');
  });

  it('says when credit was applied and when only the oldest invoices are shown', () => {
    show();
    fireEvent.click(screen.getByText('Nile Cafe'));
    const sheet = screen.getByRole('dialog');
    expect(
      within(sheet).getByText(/\$120\.00 of credit was taken off the oldest invoices/),
    ).toBeTruthy();
    expect(within(sheet).getByText('Showing the 1 oldest of 12.')).toBeTruthy();
    expect(within(sheet).queryByText(/more than their credit limit/)).toBeNull();
  });

  it('reads calmly with nobody to chase, and offers a retry on failure', () => {
    state.worklist = {
      ...worklist,
      accounts: [],
      summary: {
        ...worklist.summary,
        overdue: 0,
        overdue_share: 0,
        overdue_accounts: 0,
        average_days_overdue: 0,
        stages: [{ stage: 'current', accounts: 4, overdue: 0 }],
      },
    };
    const first = show();
    expect(screen.getByText('$8,180.00 owed, none of it late')).toBeTruthy();
    expect(screen.getByText('No account is past due')).toBeTruthy();
    expect(screen.getByText('Nobody to chase')).toBeTruthy();
    first.unmount();

    state.worklist = null;
    state.error = 'financial statements are not available to roles limited to their own records';
    show();
    expect(screen.getByText('Could not load the collections worklist')).toBeTruthy();
  });
});

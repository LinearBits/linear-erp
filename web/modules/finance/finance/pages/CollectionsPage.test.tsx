// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { resetTemplateLibrariesForTests } from '@/lib/templates';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import type {
  CollectionAccount,
  CollectionHistory,
  CollectionsWorklist,
  NoticeDraft,
} from '../lib/collections';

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
  automatic: false,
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
    account({
      last_notice: { stage: 'reminder', automatic: false, at: '2026-11-20T10:00:00Z' },
      last_contact: {
        customer_id: 'big',
        channel: 'call',
        outcome: 'promised',
        promised_date: '2026-12-03',
        at: '2026-11-28T10:00:00Z',
      },
    }),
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

const draft: NoticeDraft = {
  customer_id: 'big',
  customer_name: 'Cairo Bakery',
  stage: 'second_notice',
  days_overdue: 20,
  to: 'ap@bakery.example',
  subject: 'Second notice: payment due',
  message: 'Hello Cairo Bakery',
  totals: [
    {
      currency: 'EUR',
      overdue: 90,
      credits: 0,
      invoices: [{ id: 'i1', number: 'INV-1', due: '2026-11-11', days_overdue: 20, amount: 90 }],
    },
  ],
  email_ready: true,
};

const history: CollectionHistory = {
  notices: [
    {
      id: 'n1',
      stage: 'reminder',
      to_email: 'ap@bakery.example',
      message: '',
      automatic: true,
      status: 'failed',
      created_at: '2026-11-20T10:00:00Z',
    },
  ],
  contacts: [
    {
      customer_id: 'big',
      channel: 'call',
      outcome: 'disputed',
      note: 'Wrong quantity',
      at: '2026-11-28T10:00:00Z',
    },
  ],
};

const state = vi.hoisted(() => ({
  worklist: null as unknown,
  error: null as string | null,
  draft: null as unknown,
  history: null as unknown,
  permissions: new Set<string>(),
}));
const call = vi.hoisted(() => vi.fn());
const toast = vi.hoisted(() =>
  vi.fn<
    (message: string, tone?: string, action?: { label: string; onClick: () => void }) => void
  >(),
);
vi.mock('@linearbits/sdk/ui', async (original) => ({
  ...(await original<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: toast }),
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string) => ({
    data: key.startsWith('fn:previewCollectionNotice:')
      ? state.draft
      : key.startsWith('fn:getCollectionHistory:')
        ? state.history
        : state.worklist,
    loading: false,
    error: state.error,
    reload: vi.fn(),
  }),
}));
vi.mock('@erp-platform/api/client', () => ({ callErpFunction: call }));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCurrency: () => 'USD',
  useErpCompany: () => ({ id: 'co-1', name: 'Nile Home Store', currency: 'USD' }),
  useErpCan: () => (permission: string) => state.permissions.has(permission),
}));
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
  state.draft = draft;
  state.history = history;
  state.permissions = new Set(['invoice:view', 'invoice:edit']);
  call.mockReset().mockResolvedValue({});
});

afterEach(() => {
  cleanup();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

describe('CollectionsPage', () => {
  it('filters by invoice and follow-up without changing the company totals', () => {
    show();
    fireEvent.change(screen.getByRole('searchbox', { name: 'Search collections' }), {
      target: { value: 'INV-3' },
    });
    expect(screen.getByText('Nile Cafe')).toBeTruthy();
    expect(screen.queryByText('Cairo Bakery')).toBeNull();
    expect(screen.getByText('$5,380.00')).toBeTruthy();
    fireEvent.change(screen.getByLabelText('Follow-up needed'), { target: { value: 'limit' } });
    expect(screen.getByText('No matching accounts')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    fireEvent.change(screen.getByLabelText('Collection stage'), {
      target: { value: 'second_notice' },
    });
    expect(screen.getByText('Cairo Bakery')).toBeTruthy();
    expect(screen.queryByText('Nile Cafe')).toBeNull();
    expect(screen.queryByRole('button', { name: /Download worklist/ })).toBeNull();
  });

  it('sums up what is overdue and how far along the accounts are', () => {
    show();
    expect(screen.getByText('$5,380.00')).toBeTruthy();
    expect(screen.getByText('66% of the $8,180.00 owed to you')).toBeTruthy();
    expect(screen.getByText('Of 4 who owe something')).toBeTruthy();
    expect(screen.getByText('25 days')).toBeTruthy();
    expect(screen.getByText('1 reminder · 1 second notice · 1 escalate')).toBeTruthy();
    expect(screen.getByText(/Reminder from day 1 past due/)).toBeTruthy();
    expect(screen.getByText(/Reminders are sent only when you send them\./)).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Change this' }).getAttribute('href')).toBe(
      '/erp/settings/configure/collections',
    );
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
    expect(within(first).getByText(/^Promised to pay by /)).toBeTruthy();
    expect(within(rows[2] as HTMLElement).getByText('None yet')).toBeTruthy();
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

  it('shows what was sent and said, failures included', () => {
    show();
    fireEvent.click(screen.getByText('Cairo Bakery'));
    const log = screen.getByRole('region', { name: 'Reminders and contacts' });
    const lines = within(log).getAllByRole('listitem');
    expect(lines[0]?.textContent).toContain('Says the invoice is wrong');
    expect(lines[0]?.textContent).toContain('Wrong quantity');
    expect(lines[1]?.textContent).toContain('Reminder was not delivered');
    expect(lines[1]?.textContent).toContain('Sent automatically');
  });

  it('sends the reminder as changed, once it has an address', async () => {
    state.draft = { ...draft, to: '' };
    show();
    fireEvent.click(screen.getByText('Cairo Bakery'));
    fireEvent.click(screen.getByRole('button', { name: 'Send reminder' }));
    expect(
      within(
        screen.getByRole('radiogroup', { name: 'Kind of reminder' }),
      ).getByRole<HTMLInputElement>('radio', { name: 'Second notice' }).checked,
    ).toBe(true);
    expect(screen.getByRole('region', { name: 'Invoices in EUR' }).textContent).toContain('90.00');
    fireEvent.click(screen.getByRole('button', { name: 'Send email' }));
    expect(screen.getByText('Enter an email address.')).toBeTruthy();
    expect(call).not.toHaveBeenCalled();
    fireEvent.change(screen.getByLabelText(/^To/), { target: { value: 'boss@bakery.example' } });
    fireEvent.change(screen.getByLabelText(/^Message/), { target: { value: 'Please pay.' } });
    fireEvent.click(screen.getByRole('button', { name: 'Send email' }));
    await waitFor(() =>
      expect(call).toHaveBeenCalledWith('sendCollectionNotice', {
        customer_id: 'big',
        stage: 'second_notice',
        to: 'boss@bakery.example',
        subject: 'Second notice: payment due',
        message: 'Please pay.',
      }),
    );
    await waitFor(() => expect(screen.queryByRole('button', { name: 'Send email' })).toBeNull());
  });

  it('sends the tone you choose', async () => {
    show();
    fireEvent.click(screen.getByText('Cairo Bakery'));
    fireEvent.click(screen.getByRole('button', { name: 'Send reminder' }));
    const message = () => screen.getByLabelText<HTMLTextAreaElement>(/^Message/).value;
    expect(message()).toBe('Hello Cairo Bakery');
    fireEvent.click(screen.getByRole('button', { name: 'Formal' }));
    expect(message()).toMatch(/^Dear Cairo Bakery,/);
    expect(message()).toContain('€90.00 remains unpaid, and the oldest invoice is 20 days overdue');
    expect(message()).toMatch(/Nile Home Store$/);
    fireEvent.click(screen.getByRole('button', { name: 'Send email' }));
    await waitFor(() => expect(call).toHaveBeenCalled());
    const [name, sent] = call.mock.calls.at(-1) as [string, Record<string, string>];
    expect(name).toBe('sendCollectionNotice');
    expect(sent).toMatchObject({ stage: 'second_notice', to: 'ap@bakery.example' });
    expect(`${sent['subject']}${sent['message']}`).not.toMatch(/\{\{|\[\[/);
  });

  it('writes what was paid in the currency of the invoices, and Undo gives the tone back', () => {
    resetTemplateLibrariesForTests();
    show();
    fireEvent.click(screen.getByText('Cairo Bakery'));
    fireEvent.click(screen.getByRole('button', { name: 'Send reminder' }));
    const message = () => screen.getByLabelText<HTMLTextAreaElement>(/^Message/).value;
    fireEvent.change(screen.getByLabelText(/^Subject/), { target: { value: 'About your bill' } });
    fireEvent.click(screen.getByRole('button', { name: 'More wordings' }));
    fireEvent.click(screen.getByRole('button', { name: 'Part of it was paid' }));
    fireEvent.change(screen.getByLabelText('What they paid'), { target: { value: '5000' } });
    fireEvent.click(screen.getByRole('button', { name: /^Replace/ }));
    expect(message()).toContain('Thank you for the €5,000');
    expect(message()).not.toContain('$');

    act(() => toast.mock.lastCall?.[2]?.onClick());
    expect(screen.getByLabelText<HTMLInputElement>(/^Subject/).value).toBe('About your bill');
    expect(message()).toBe('Hello Cairo Bakery');
    fireEvent.click(screen.getByRole('button', { name: 'Formal' }));
    expect(message()).toMatch(/^Dear Cairo Bakery,/);
  });

  it('keeps the reminder on screen when it is refused, and does not send without email', async () => {
    call.mockRejectedValue(new Error('this was already sent to the customer today'));
    show();
    fireEvent.click(screen.getByText('Cairo Bakery'));
    fireEvent.click(screen.getByRole('button', { name: 'Send reminder' }));
    fireEvent.click(screen.getByRole('button', { name: 'Send email' }));
    expect(await screen.findByText('this was already sent to the customer today')).toBeTruthy();
    cleanup();
    state.draft = { ...draft, email_ready: false };
    show();
    fireEvent.click(screen.getByText('Cairo Bakery'));
    fireEvent.click(screen.getByRole('button', { name: 'Send reminder' }));
    expect(screen.getByText(/Email is not set up on this server/)).toBeTruthy();
    expect(screen.getByRole<HTMLButtonElement>('button', { name: 'Send email' }).disabled).toBe(
      true,
    );
  });

  it('logs a promise with its day', async () => {
    show();
    fireEvent.click(screen.getByText('Cairo Bakery'));
    fireEvent.click(screen.getByRole('button', { name: 'Log a call or promise' }));
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(screen.getByText('Enter the day they promised.')).toBeTruthy();
    expect(call).not.toHaveBeenCalled();
    fireEvent.change(screen.getByLabelText(/^Pays by/), { target: { value: '2030-01-05' } });
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() =>
      expect(call).toHaveBeenCalledWith('logCollectionContact', {
        customer_id: 'big',
        channel: 'call',
        outcome: 'promised',
        note: '',
        promised_date: '2030-01-05',
      }),
    );
  });

  it('only reads for a role that cannot write to customers', () => {
    state.permissions = new Set(['invoice:view']);
    show();
    fireEvent.click(screen.getByText('Cairo Bakery'));
    expect(screen.queryByRole('button', { name: 'Send reminder' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Log a call or promise' })).toBeNull();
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

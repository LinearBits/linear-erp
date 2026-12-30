// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';

const mocks = vi.hoisted(() => {
  const answers: Record<string, unknown> = {};
  const failing = new Set<string>();
  const resource = (key: string | null) => {
    const name =
      key === null
        ? undefined
        : Object.keys(answers)
            .filter((prefix) => key.startsWith(prefix))
            .sort((a, b) => b.length - a.length)[0];
    const failed = name !== undefined && failing.has(name);
    return {
      data: name && !failed ? answers[name] : undefined,
      error: failed ? 'Offline' : null,
      errorStatus: null,
      loading: false,
      reload: () => undefined,
      updatedAt: name && !failed ? Date.now() - 60_000 : null,
    };
  };
  return {
    answers,
    failing,
    resource,
    call: vi.fn(async (_fn: string, _payload?: unknown): Promise<unknown> => ({})),
    toast: vi.fn(),
  };
});

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: () => undefined,
  useErpResource: (key: string | null) => mocks.resource(key),
}));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: mocks.toast }),
}));
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: mocks.call,
  listEntities: async () => ({ items: [], total: 0, hasMore: false }),
  getEntity: async () => ({}),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => () => true,
  useErpCurrency: () => 'USD',
  useErpCompany: () => ({ timezone: 'UTC' }),
  useErpBootstrap: () => ({ data: undefined }),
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

import ApAgingPage from './ApAgingPage';
import ArAgingPage from './ArAgingPage';
import PayablesPage from './PayablesPage';
import ReceivablesPage from './ReceivablesPage';
import { openItemsCsv } from '../components/openItemsColumns';

const ITEMS = [
  {
    kind: 'invoice',
    id: 'i1',
    type: 'sales',
    number: 'INV-1',
    party_id: 'c1',
    party_name: 'Acme',
    date: '2026-10-01',
    due_date: '2026-10-15',
    amount: 100,
    currency: 'USD',
    foreign_amount: 0,
  },
  {
    kind: 'invoice',
    id: 'i2',
    type: 'sales',
    number: 'INV-2',
    party_id: 'c2',
    party_name: 'Globex',
    date: '2026-11-20',
    due_date: '2099-12-20',
    amount: 250,
    currency: 'USD',
    foreign_amount: 0,
  },
];
const AGING = {
  bucket_order: ['current', '1-30', '31-60', '61-90', '90+'],
  buckets: { current: 250, '1-30': 0, '31-60': 100, '61-90': 0, '90+': 0 },
  total_outstanding: 350,
};

function seed() {
  mocks.answers['fn:getOpenItems:'] = { as_of: '2026-11-30', items: ITEMS, total: 350 };
  mocks.answers['fn:getARAgingReport:'] = AGING;
  mocks.answers['fn:getAPAgingReport:'] = AGING;
}

function Where() {
  const location = useLocation();
  return <output aria-label="Location">{location.search}</output>;
}

function renderAt(
  page: ReactNode,
  url = '/',
  items: readonly unknown[] = ITEMS,
  total = items === ITEMS ? 350 : undefined,
) {
  seed();
  mocks.answers['fn:getOpenItems:'] = { as_of: '2026-11-30', items, total };
  render(
    <MemoryRouter initialEntries={[url]}>
      {page}
      <Where />
    </MemoryRouter>,
  );
}

it('opens the due-bills drill-through with only dated bills in the next seven days', () => {
  const items = [
    ...ITEMS,
    { ...ITEMS[0], id: 'due', type: 'purchase', number: 'DUE', due_date: '2026-12-02' },
    {
      ...ITEMS[0],
      id: 'undated',
      type: 'purchase',
      number: 'NO-DATE',
      date: '2026-11-30',
      due_date: '0001-01-01',
    },
  ];
  renderAt(<PayablesPage />, '/erp/finance/payables?view=items&due=soon&sort=due', items);
  expect(screen.getByText('Bill DUE')).toBeTruthy();
  expect(screen.queryByText('Bill NO-DATE')).toBeNull();
  expect(screen.queryByText('Invoice INV-2')).toBeNull();
  fireEvent.click(screen.getByRole('button', { name: 'Any due date' }));
  expect(screen.getByText('Bill NO-DATE')).toBeTruthy();
});

afterEach(() => {
  cleanup();
  for (const key of Object.keys(mocks.answers)) delete mocks.answers[key];
  mocks.failing.clear();
  mocks.call.mockClear();
  mocks.toast.mockClear();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

describe('Accounts receivable and payable', () => {
  it('allows CSV export with a balance greater than the number of open items', () => {
    renderAt(<ReceivablesPage />);
    expect(
      screen.getByRole('button', { name: /Download .* as CSV/ }).hasAttribute('disabled'),
    ).toBe(false);
  });

  it('blocks payments and exports when the listed amounts do not match the balance', () => {
    renderAt(<ReceivablesPage />, '/?view=items', [ITEMS[0]], 350);
    expect(screen.getByText(/Open items do not match the reported balance/)).toBeTruthy();
    expect(
      screen.getByRole('button', { name: /Download .* as CSV/ }).hasAttribute('disabled'),
    ).toBe(true);
    expect(screen.queryByRole('link', { name: 'Record payment' })).toBeNull();
  });

  it('filters credits and payments independently and shows the matching balance', () => {
    const credit = { ...ITEMS[0], id: 'cn', type: 'credit_note', number: 'CN-1', amount: -20 };
    const payment = {
      ...credit,
      id: 'p',
      kind: 'payment',
      type: 'receipt',
      number: 'P-1',
      amount: -15,
    };
    renderAt(<ReceivablesPage />, '/?view=items&party=c1&sort=due', [...ITEMS, credit, payment]);
    fireEvent.click(screen.getByRole('button', { name: 'Credit notes' }));
    expect(screen.getByText('Credit note CN-1')).toBeTruthy();
    expect(screen.queryByText('Unapplied payment P-1')).toBeNull();
    expect(screen.getByText(/Net balance -\$20\.00/)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Unapplied payments' }));
    expect(screen.getByText('Unapplied payment P-1')).toBeTruthy();
    expect(screen.queryByText('Credit note CN-1')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(screen.getByText('Invoice INV-2')).toBeTruthy();
    expect(screen.getByRole('status', { name: 'Location' }).textContent).toBe(
      '?view=items&sort=due',
    );
  });

  it('finds bills missing due dates and leaves their due date and lateness out of the export', () => {
    const bill = {
      ...ITEMS[0],
      id: 'bill',
      type: 'purchase',
      number: 'B-1',
      due_date: '0001-01-01',
    };
    const credit = {
      ...bill,
      id: 'credit',
      type: 'purchase_credit_note',
      number: 'CN-1',
      amount: -5,
    };
    const items = [bill, credit, ...ITEMS];
    renderAt(<PayablesPage />, '/?view=items&sort=due', items);
    const table = screen.getByRole('table', { name: 'Accounts payable open items' });
    expect(within(table).getAllByRole('row')[1]?.textContent).toContain('Invoice INV-1');
    fireEvent.click(screen.getByRole('button', { name: 'No due date' }));
    expect(within(table).getByText('Bill B-1')).toBeTruthy();
    expect(within(table).getByText('No due date')).toBeTruthy();
    expect(within(table).getAllByRole('row')).toHaveLength(2);
    const csv = openItemsCsv({
      view: 'items',
      party: 'Supplier',
      labels: [],
      parties: [],
      items,
      asOf: '2026-11-30',
    });
    expect(csv.rows().map((row) => row.slice(4, 6))).toEqual([
      ['', 0],
      ['', 0],
      ['2026-10-15', 46],
      ['2099-12-20', 0],
    ]);
  });

  it('says what stays on account of a foreign payment in its own currency', async () => {
    const payment = {
      ...ITEMS[0],
      kind: 'payment',
      id: 'p1',
      type: 'receipt',
      number: 'PAY-1',
      amount: -110,
      currency: 'EUR',
      foreign_amount: -100,
    };
    mocks.call.mockImplementation(async (fn: string) =>
      fn === 'applyPaymentToOpenInvoices' ? { allocations: [], unapplied: 100 } : {},
    );
    renderAt(<ReceivablesPage />, '/erp/finance/receivables?view=items', [payment]);
    fireEvent.click(screen.getByRole('button', { name: 'Apply to open' }));
    await waitFor(() => expect(mocks.toast).toHaveBeenCalled());
    const [text] = mocks.toast.mock.calls[0] as [string];
    expect(text).toMatch(/€100\.00 stays on account/);
    expect(text).not.toMatch(/\$/);
  });

  it('shows each customer with what they owe and when it was read', () => {
    renderAt(<ReceivablesPage />);
    const table = screen.getByRole('table', { name: 'Accounts receivable by customer' });
    expect(within(table).getByText('Acme')).toBeTruthy();
    expect(within(table).getByText('Globex')).toBeTruthy();
    expect(screen.getByText(/Updated/)).toBeTruthy();
  });

  it('sorts by total from the column header, kept in the URL', () => {
    renderAt(<ReceivablesPage />);
    const table = screen.getByRole('table', { name: 'Accounts receivable by customer' });
    fireEvent.click(within(table).getByRole('button', { name: /Total/ }));
    const rows = within(table).getAllByRole('row').slice(1);
    expect(rows[0]?.textContent).toContain('Acme');
    expect(screen.getByRole('status', { name: 'Location' }).textContent).toContain('sort=total');
  });

  it('says a search hides everything and clears it', async () => {
    renderAt(<PayablesPage />, '/?q=nobody');
    expect(await screen.findByText('No party matches “nobody”')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    const table = await screen.findByRole('table', { name: 'Accounts payable by supplier' });
    expect(within(table).getByText('Acme')).toBeTruthy();
    expect(screen.getByRole('status', { name: 'Location' }).textContent).toBe('');
  });

  it('clears the search, aging column, and party in one step and keeps the sort', () => {
    renderAt(<PayablesPage />, '/?q=nobody&bucket=2&party=c1&sort=total');
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(screen.getByRole('status', { name: 'Location' }).textContent).toBe('?sort=total');
  });

  it('prints the filters as report parameters, naming the party once', () => {
    renderAt(<ReceivablesPage />, '/?q=acme&party=c1&bucket=2');
    const params = screen.getByRole('group', { name: 'Accounts receivable filters' });
    expect(params.getAttribute('data-print')).toBe('params');
    expect(params.querySelector('[data-print-text]')?.getAttribute('data-print-text')).toBe(
      'Search: “acme”',
    );
    expect(screen.queryByText(/Filtered:/)).toBeNull();
    expect(screen.getAllByText(/Showing Acme/)).toHaveLength(1);
  });

  it('opens a party with Enter after moving to it with j', () => {
    renderAt(<ReceivablesPage />);
    fireEvent.keyDown(document.body, { key: 'j' });
    fireEvent.keyDown(document.body, { key: 'Enter' });
    expect(screen.getByRole('status', { name: 'Location' }).textContent).toContain('party=');
  });

  it('shows the page failure with a retry', () => {
    seed();
    mocks.failing.add('fn:getOpenItems:');
    render(
      <MemoryRouter>
        <ReceivablesPage />
      </MemoryRouter>,
    );
    expect(screen.getByRole('alert').textContent).toContain('Could not load accounts receivable');
  });
});

describe('Aging reports', () => {
  it('exports real monetary totals and blocks incomplete reports', () => {
    renderAt(<ArAgingPage />);
    const download = () => screen.getByRole('button', { name: /Download .* as CSV/ });
    expect(download().hasAttribute('disabled')).toBe(false);
    mocks.answers['fn:getARAgingReport:'] = { ...AGING, incomplete: true };
    fireEvent.change(screen.getByLabelText('Find customers'), { target: { value: 'acme' } });
    expect(download().hasAttribute('disabled')).toBe(true);
    expect(screen.getByText(/The report is incomplete/)).toBeTruthy();
  });

  it('shows an overdue party with a zero net balance and an offset in the current bucket', () => {
    renderAt(
      <ArAgingPage />,
      '/?as_of=2026-11-30',
      [ITEMS[0], { ...ITEMS[0], id: 'p1', kind: 'payment', date: '2026-11-30', amount: -100 }],
      0,
    );
    fireEvent.click(screen.getByRole('switch', { name: /with something past due/ }));
    const table = screen.getByRole('table', { name: 'Receivables aging by customer' });
    expect(within(table).getByText('Acme')).toBeTruthy();
    expect(
      screen.getByRole('button', { name: /Download .* as CSV/ }).hasAttribute('disabled'),
    ).toBe(false);
  });

  it('filters the party table by name and credit balance and keeps the report date on links', () => {
    renderAt(<ArAgingPage />, '/?as_of=2026-11-30', [
      ...ITEMS,
      { ...ITEMS[1], id: 'c3', party_id: 'c3', party_name: 'Delta', amount: -50 },
    ]);
    fireEvent.change(screen.getByLabelText('Balance type'), { target: { value: 'credit' } });
    const table = screen.getByRole('table', { name: 'Receivables aging by customer' });
    expect(within(table).getByText('Delta')).toBeTruthy();
    expect(within(table).queryByText('Acme')).toBeNull();
    expect(within(table).getByRole('rowheader', { name: 'Filtered total' })).toBeTruthy();
    fireEvent.change(screen.getByLabelText('Find customers'), { target: { value: 'acme' } });
    expect(screen.getByText('No matching balances')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(within(table).getByText('Acme')).toBeTruthy();
    expect(
      screen.getByRole('link', { name: 'Accounts receivable' }).getAttribute('href'),
    ).toContain('as_of=2026-11-30');
  });

  it('keeps historical open items read-only and offers a return to current balances', () => {
    renderAt(<ReceivablesPage />, '/?view=items&as_of=2026-11-30', [
      { ...ITEMS[0], kind: 'payment', amount: -50 },
    ]);
    expect(screen.queryByRole('button', { name: 'Apply to open' })).toBeNull();
    expect(screen.queryByRole('link', { name: 'Record payment' })).toBeNull();
    expect(screen.getByRole('link', { name: 'Aging report' }).getAttribute('href')).toContain(
      'as_of=2026-11-30',
    );
    fireEvent.click(screen.getByRole('button', { name: 'Show current balances' }));
    expect(screen.getByRole('button', { name: 'Apply to open' })).toBeTruthy();
  });

  it('splits each customer by days past due with a total row', () => {
    renderAt(<ArAgingPage />);
    const table = screen.getByRole('table', { name: 'Receivables aging by customer' });
    expect(within(table).getByText('Acme')).toBeTruthy();
    expect(within(table).getByRole('rowheader', { name: 'Total' })).toBeTruthy();
  });

  it('says quietly that part of the report failed while the rest stays', () => {
    seed();
    mocks.failing.add('fn:getARAgingReport:');
    render(
      <MemoryRouter>
        <ArAgingPage />
      </MemoryRouter>,
    );
    expect(screen.queryByRole('alert')).toBeNull();
    const notice = screen
      .getAllByRole('status')
      .find((el) => el.textContent?.includes('Could not load part of the report. Offline'));
    expect(notice).toBeTruthy();
    expect(
      within(screen.getByRole('table', { name: 'Receivables aging by customer' })).getByText(
        'Acme',
      ),
    ).toBeTruthy();
  });

  it('offers every balance back when the past-due filter hides all', () => {
    renderAt(<ApAgingPage />);
    mocks.answers['fn:getOpenItems:'] = { as_of: '2026-11-30', items: [{ ...ITEMS[1] }] };
    fireEvent.click(screen.getByRole('switch', { name: /with something past due/ }));
    expect(screen.getByText('Nothing is past due')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Show every balance' }));
    expect(screen.queryByText('Nothing is past due')).toBeNull();
  });
});

it('finds suppliers with a credit balance and carries the report date into payables', () => {
  renderAt(<ApAgingPage />, '/?as_of=2026-11-30', [
    ...ITEMS,
    { ...ITEMS[1], id: 'v3', party_id: 'v3', party_name: 'West Supply', amount: -30 },
  ]);
  fireEvent.change(screen.getByLabelText('Balance type'), { target: { value: 'credit' } });
  const table = screen.getByRole('table', { name: 'Payables aging by supplier' });
  fireEvent.change(screen.getByLabelText('Find suppliers'), { target: { value: 'west' } });
  expect(within(table).getByText('West Supply')).toBeTruthy();
  expect(within(table).queryByText('Acme')).toBeNull();
  fireEvent.click(within(table).getByText('West Supply'));
  const target = new URLSearchParams(screen.getByLabelText('Location').textContent ?? '');
  expect(target.get('party')).toBe('v3');
  expect(target.get('view')).toBe('items');
  expect(target.get('as_of')).toBe('2026-11-30');
});

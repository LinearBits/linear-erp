// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import CommissionsHubPage from './CommissionsHubPage';

interface Resource {
  data: unknown;
  error: string | null;
  loading: boolean;
  updatedAt?: number | null;
}

const IDLE: Resource = { data: undefined, error: null, loading: false };

const state = vi.hoisted(() => ({
  entries: { data: undefined, error: null, loading: false } as Resource,
  owed: { data: undefined, error: null, loading: false } as Resource,
  reloadEntries: vi.fn(),
  reloadOwed: vi.fn(),
  toast: vi.fn(),
  loaders: new Map<string, (signal: AbortSignal) => unknown>(),
  denied: new Set<string>(),
  tills: [] as Record<string, unknown>[],
  tillAppOn: false,
}));

const payoutMock = vi.hoisted(() => ({
  data: { with_payroll: false } as { with_payroll: boolean } | undefined,
  error: null as string | null,
  loading: false,
  reload: vi.fn(),
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null, loader: (signal: AbortSignal) => unknown) => {
    if (key) state.loaders.set(key, loader);
    return key?.startsWith('entity:CommissionEntry:hub:')
      ? { ...state.entries, errorStatus: null, reload: state.reloadEntries }
      : key === 'entity:CommissionEntry:hub-owed'
        ? { ...state.owed, errorStatus: null, reload: state.reloadOwed }
        : key === 'entity:CashierSession:open-tills'
          ? { ...IDLE, data: { items: state.tills }, errorStatus: null, reload: vi.fn() }
          : key === 'fn:getCommissionPayout:'
            ? { ...payoutMock, errorStatus: null }
            : { data: undefined, error: null, errorStatus: null, loading: false, reload: vi.fn() };
  },
}));
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: vi.fn(),
  fetchEntitiesById: vi.fn(async () => []),
  listEntities: vi.fn(),
}));
vi.mock('@erp/hooks/useRefLabels', () => ({
  useRefLabels: () =>
    new Map([
      ['emp-1', 'Ana Ruiz'],
      ['emp-2', 'Bo Chen'],
    ]),
}));
vi.mock('@erp/hooks/useErpSession', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/hooks/useErpSession')>()),
  useErpCan: () => (permission: string) => !state.denied.has(permission),
  useErpCurrency: () => 'USD',
}));
vi.mock('@erp/components/ErpRegistry', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/components/ErpRegistry')>()),
  useBackendModuleOn: () => (code: string) => code !== 'pos' || state.tillAppOn,
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ children, actions }: { children: ReactNode; actions?: ReactNode }) => (
    <main>
      <div data-testid="page-actions">{actions}</div>
      {children}
    </main>
  ),
}));
vi.mock('@erp/components/RefPicker', () => ({
  RefPicker: ({
    label,
    value,
    onChange,
    required,
    'aria-required': ariaRequired,
  }: {
    label: string;
    value: string;
    onChange: (id: string) => void;
    required?: boolean;
    'aria-required'?: boolean;
  }) => (
    <input
      aria-label={label}
      aria-required={ariaRequired}
      required={required}
      value={value}
      onChange={(e) => onChange(e.target.value)}
    />
  ),
}));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: state.toast }),
}));

const ENTRIES = [
  {
    id: 'e-1',
    employee_id: 'emp-1',
    entry_type: 'sale',
    commission_amount: 40,
    commission_base: 400,
    status: 'paid',
  },
  {
    id: 'e-2',
    employee_id: 'emp-2',
    entry_type: 'sale',
    commission_amount: 30,
    commission_base: 600,
    status: 'pending',
  },
  {
    id: 'e-3',
    employee_id: 'emp-1',
    entry_type: 'return_clawback',
    commission_amount: -5,
    status: 'approved',
  },
];

function loaded(rows = ENTRIES) {
  state.entries = {
    data: { rows, capped: false, total: rows.length },
    error: null,
    loading: false,
    updatedAt: Date.now() - 60_000,
  };
  state.owed = {
    data: {
      items: [{ id: 'e-9', employee_id: 'emp-1', commission_amount: 20, status: 'approved' }],
      total: 1,
    },
    error: null,
    loading: false,
    updatedAt: Date.now(),
  };
}

const page = () => (
  <MemoryRouter initialEntries={['/erp/commissions']}>
    <CommissionsHubPage />
  </MemoryRouter>
);

afterEach(() => {
  cleanup();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
  state.entries = IDLE;
  state.owed = IDLE;
  payoutMock.data = { with_payroll: false };
  payoutMock.error = null;
  payoutMock.loading = false;
  payoutMock.reload.mockReset();
  state.reloadEntries.mockReset();
  state.reloadOwed.mockReset();
  state.toast.mockReset();
  vi.mocked(callErpFunction).mockReset();
  vi.mocked(listEntities).mockReset();
});

const bodyRows = (table: HTMLElement) =>
  within(table)
    .getAllByRole('row')
    .filter((row) => row.closest('tbody') !== null);

describe('CommissionsHubPage', () => {
  it('filters employees by name and entry status, then opens their entries', () => {
    loaded();
    render(page());
    const board = () => within(screen.getByRole('list', { name: 'Employees by net commission' }));
    const employee = screen.getByRole('searchbox', { name: 'Find an employee' });
    fireEvent.change(employee, { target: { value: 'ruiz' } });
    expect(board().queryByText('Bo Chen')).toBeNull();
    expect(
      board().getByRole('link', { name: 'Commission entries for Ana Ruiz' }).getAttribute('href'),
    ).toBe('/erp/commissions/entries?f.employee_id=emp-1&status=all');
    fireEvent.change(screen.getByRole('combobox', { name: 'Employees with entries' }), {
      target: { value: 'pending' },
    });
    expect(screen.getByText('No matching employees')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(board().getAllByRole('listitem')).toHaveLength(2);
  });

  it('withholds payout amounts and actions when approved entries were cut short', () => {
    loaded();
    state.owed.data = {
      items: [{ id: 'e-9', employee_id: 'emp-1', commission_amount: 20, status: 'approved' }],
      total: 1001,
    };
    render(page());
    expect(screen.getByText(/Only part of the approved history/)).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Pay out Ana Ruiz' })).toBeNull();
    expect(screen.queryByRole('link', { name: 'Approved, not paid: $20.00' })).toBeNull();
  });

  it('withholds payout action and shows payout-setting retry when payout settings fail to load', () => {
    loaded();
    state.owed.data = {
      items: [{ id: 'e-9', employee_id: 'emp-1', commission_amount: 20, status: 'approved' }],
      total: 1,
    };
    payoutMock.data = undefined;
    payoutMock.error = 'Service unavailable';
    render(page());
    expect(screen.queryByRole('button', { name: 'Pay out Ana Ruiz' })).toBeNull();
    expect(screen.getByText(/Could not load payout settings\. Service unavailable/)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(payoutMock.reload).toHaveBeenCalledOnce();
  });

  it('withholds payout action while payout settings are still loading', () => {
    loaded();
    state.owed.data = {
      items: [{ id: 'e-9', employee_id: 'emp-1', commission_amount: 20, status: 'approved' }],
      total: 1,
    };
    payoutMock.data = undefined;
    payoutMock.loading = true;
    render(page());
    expect(screen.queryByRole('button', { name: 'Pay out Ana Ruiz' })).toBeNull();
  });

  it('ranks the employees and shows what is owed once loaded', () => {
    loaded();
    render(page());
    const ranked = screen.getByRole('list', { name: 'Employees by net commission' });
    const people = within(ranked).getAllByRole('listitem');
    expect(people[0]?.textContent).toContain('Ana Ruiz');
    expect(people[1]?.textContent).toContain('Bo Chen');
    const owed = screen.getByRole('list', { name: 'Approved commission by employee' });
    expect(within(owed).getByText('$20.00')).toBeTruthy();
    expect(screen.getByTestId('page-actions').textContent).toContain('Updated');
  });

  it('pays out what each employee is owed, not one employee less another one’s negative balance', () => {
    loaded();
    state.owed = {
      ...state.owed,
      data: {
        items: [
          { id: 'e-9', employee_id: 'emp-1', commission_amount: 20, status: 'approved' },
          {
            id: 'e-10',
            employee_id: 'emp-2',
            entry_type: 'manual',
            commission_amount: -15,
            status: 'approved',
          },
        ],
        total: 2,
      },
    };
    render(page());
    const owed = screen.getByRole('list', { name: 'Approved commission by employee' });
    expect(within(owed).getByText('$15.00 off next payout')).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Approved, not paid: $20.00' })).toBeTruthy();
  });

  it("reads the window's entries from the viewer's midnight on its first day", async () => {
    vi.mocked(listEntities).mockResolvedValue({
      items: [],
      total: 0,
      page: 1,
      size: 200,
      hasMore: false,
    });
    render(page());
    const [key, load] =
      [...state.loaders].find(([name]) => name.startsWith('entity:CommissionEntry:hub:')) ?? [];
    const [year = 0, month = 0, day = 0] = (key?.match(/\d{4}-\d{2}-\d{2}/)?.[0] ?? '')
      .split('-')
      .map(Number);
    expect(load).toBeDefined();
    await load?.(new AbortController().signal);
    expect(vi.mocked(listEntities).mock.lastCall?.[1]?.filter).toEqual({
      created_at: { $gte: new Date(year, month - 1, day).toISOString() },
    });
  });

  it('reads every page of approved entries, not only the first', async () => {
    const batch = (count: number, pageNo: number) => ({
      items: Array.from({ length: count }, (_, i) => ({
        id: `o-${pageNo}-${i}`,
        employee_id: 'emp-1',
        commission_amount: 10,
        status: 'approved',
      })),
      total: 250,
      page: pageNo,
      size: 200,
      hasMore: pageNo === 1,
    });
    vi.mocked(listEntities).mockImplementation(async (_entity, params) =>
      params?.page === 2 ? batch(50, 2) : batch(200, 1),
    );
    render(page());
    const owed = (await state.loaders.get('entity:CommissionEntry:hub-owed')?.(
      new AbortController().signal,
    )) as { items: readonly unknown[]; total: number };
    expect(owed.items).toHaveLength(250);
    expect(owed.total).toBe(250);
  });

  it('totals the breakdown table and sorts it by a column', () => {
    loaded();
    render(page());
    fireEvent.click(screen.getByRole('button', { name: 'Breakdown table' }));
    const table = screen.getByRole('table', { name: 'Commission by employee' });
    expect(bodyRows(table).map((row) => row.textContent?.includes('Ana Ruiz'))).toEqual([
      true,
      false,
    ]);
    const total = within(table).getByRole('rowheader', { name: 'Total' }).closest('tr');
    expect(total?.textContent).toContain('$70.00');
    expect(total?.textContent).toContain('$65.00');
    expect(total?.textContent).toContain('7%');

    fireEvent.click(within(table).getByRole('button', { name: 'Net' }));
    expect(bodyRows(table)[0]?.textContent).toContain('Bo Chen');
    expect(within(table).getByRole('columnheader', { name: 'Net' }).getAttribute('aria-sort')).toBe(
      'ascending',
    );
  });

  it('goes back to net order when the payout column it was sorted by is hidden', () => {
    loaded();
    render(page());
    fireEvent.click(screen.getByRole('button', { name: 'Breakdown table' }));
    const table = () => screen.getByRole('table', { name: 'Commission by employee' });
    fireEvent.click(within(table()).getByRole('button', { name: 'Pending' }));
    expect(bodyRows(table())[0]?.textContent).toContain('Ana Ruiz');
    fireEvent.click(within(table()).getByRole('button', { name: 'Pending' }));
    expect(bodyRows(table())[0]?.textContent).toContain('Bo Chen');
    fireEvent.click(screen.getByRole('switch', { name: 'Payout status' }));
    expect(within(table()).queryByRole('columnheader', { name: 'Pending' })).toBeNull();
    expect(bodyRows(table())[0]?.textContent).toContain('Ana Ruiz');
    expect(
      within(table()).getByRole('columnheader', { name: 'Net' }).getAttribute('aria-sort'),
    ).toBe('descending');
  });

  it('shows the leaderboard failure card with a retry when the entries never loaded', () => {
    state.entries = { data: undefined, error: 'Network down', loading: false };
    render(page());
    const card = screen
      .getAllByRole('alert')
      .find((alert) => alert.textContent?.includes('Could not load commission entries.'));
    expect(card).toBeTruthy();
    fireEvent.click(within(card!).getByRole('button', { name: 'Try again' }));
    expect(state.reloadEntries).toHaveBeenCalledOnce();
  });

  it('keeps the figures under a quiet notice when only a refresh of the entries failed', () => {
    loaded();
    state.entries = { ...state.entries, error: 'Network down' };
    render(page());
    expect(
      screen
        .queryAllByRole('alert')
        .some((alert) => alert.textContent?.includes('Could not load commission entries.')),
    ).toBe(false);
    const notice = screen
      .getAllByRole('status')
      .find((status) => status.textContent?.includes('Could not load commission entries.'));
    expect(notice?.textContent).toContain('Network down');
    fireEvent.click(within(notice!).getByRole('button', { name: 'Try again' }));
    expect(state.reloadEntries).toHaveBeenCalledOnce();
    expect(screen.getByRole('list', { name: 'Employees by net commission' })).toBeTruthy();
  });

  it('prints the window it shows with the leaderboard', () => {
    loaded();
    render(page());
    expect(
      screen.getByRole('group', { name: 'Commission window' }).getAttribute('data-print'),
    ).toBe('params');
  });

  it('looks back 12 months from an empty window and keeps focus on the leaderboard', () => {
    loaded([]);
    render(page());
    expect(screen.getByText('No commission in this window')).toBeTruthy();
    expect(
      screen.getByText(
        'Till sales by staff with a commission rule earn at checkout, and invoices when their rule says so.',
      ),
    ).toBeTruthy();
    const back = screen.getByRole('button', { name: 'Look back 12 months' });
    back.focus();
    fireEvent.click(back);
    expect(screen.getByRole('button', { name: '12 months' }).getAttribute('aria-pressed')).toBe(
      'true',
    );
    expect(screen.queryByRole('button', { name: 'Look back 12 months' })).toBeNull();
    expect(screen.getByRole('link', { name: 'Commission rules' })).toBeTruthy();
    expect(document.activeElement?.closest('h2')?.textContent).toContain('Leaderboard');
  });

  it('asks before approving with a primary, not a destructive, confirm button', () => {
    loaded();
    render(page());
    fireEvent.click(screen.getByRole('button', { name: /Approve pending/ }));
    const dialog = screen.getByRole('alertdialog', { name: 'Approve pending commission?' });
    const confirm = within(dialog).getByRole('button', { name: 'Approve' });
    expect(confirm.classList.contains('ui-button--primary')).toBe(true);
    expect(confirm.classList.contains('ui-button--danger')).toBe(false);
    expect(within(dialog).getByRole('button', { name: 'Cancel' })).toBeTruthy();
  });

  it('approves the pending entries and moves focus to the leaderboard once the button goes', async () => {
    loaded();
    vi.mocked(callErpFunction).mockResolvedValue({ results: [{ ok: true }] });
    const view = render(page());
    const approve = screen.getByRole('button', { name: /Approve pending/ });
    approve.focus();
    fireEvent.click(approve);
    const dialog = screen.getByRole('alertdialog', { name: 'Approve pending commission?' });
    await act(async () => {
      fireEvent.click(within(dialog).getByRole('button', { name: 'Approve' }));
    });
    expect(callErpFunction).toHaveBeenCalledWith('approveCommissionEntries', { ids: ['e-2'] });
    expect(state.toast).toHaveBeenCalledWith('Approved 1 pending commission entry.', 'success');
    expect(state.reloadEntries).toHaveBeenCalled();

    loaded(
      ENTRIES.map((entry) => ({
        ...entry,
        status: entry.id === 'e-2' ? 'approved' : entry.status,
      })),
    );
    view.rerender(page());
    expect(screen.queryByRole('button', { name: /Approve pending/ })).toBeNull();
    expect(document.activeElement?.closest('h2')?.textContent).toContain('Leaderboard');
  });

  it('approves more pending entries than one call takes in batches of 200', async () => {
    const pending = Array.from({ length: 250 }, (_, i) => ({
      id: `p-${i}`,
      employee_id: 'emp-1',
      entry_type: 'sale',
      commission_amount: 1,
      commission_base: 10,
      status: 'pending',
    }));
    loaded(pending);
    vi.mocked(callErpFunction).mockImplementation(async (_fn, payload) => ({
      results: ((payload as { ids: string[] }).ids ?? []).map(() => ({ ok: true })),
      failed: 0,
    }));
    render(page());
    fireEvent.click(screen.getByRole('button', { name: /Approve pending/ }));
    const dialog = screen.getByRole('alertdialog', { name: 'Approve pending commission?' });
    await act(async () => {
      fireEvent.click(within(dialog).getByRole('button', { name: 'Approve' }));
    });
    const calls = vi
      .mocked(callErpFunction)
      .mock.calls.filter(([fn]) => fn === 'approveCommissionEntries');
    expect(calls.map(([, payload]) => (payload as { ids: string[] }).ids.length)).toEqual([
      200, 50,
    ]);
    expect(state.toast).toHaveBeenCalledWith('Approved 250 pending commission entries.', 'success');
  });

  it('offers the simulator only to someone who may calculate commission', () => {
    loaded();
    state.denied.add('commission_entries:create');
    try {
      render(page());
      expect(screen.queryByRole('button', { name: 'Simulate' })).toBeNull();
    } finally {
      state.denied.clear();
    }
  });

  it('moves focus to the leaderboard when the button goes after the server refused the entries', async () => {
    loaded();
    vi.mocked(callErpFunction).mockResolvedValue({
      results: [{ ok: false, error: 'Already approved.' }],
    });
    const view = render(page());
    const approve = screen.getByRole('button', { name: /Approve pending/ });
    approve.focus();
    fireEvent.click(approve);
    const dialog = screen.getByRole('alertdialog', { name: 'Approve pending commission?' });
    await act(async () => {
      fireEvent.click(within(dialog).getByRole('button', { name: 'Approve' }));
    });
    expect(state.toast).toHaveBeenCalledWith(
      'Could not approve 1 pending entry. Already approved.',
      'error',
    );

    loaded(ENTRIES.filter((entry) => entry.id !== 'e-2'));
    view.rerender(page());
    expect(screen.queryByRole('button', { name: /Approve pending/ })).toBeNull();
    expect(document.activeElement?.closest('h2')?.textContent).toContain('Leaderboard');
  });

  it('previews a commission from the simulator form', async () => {
    loaded();
    vi.mocked(callErpFunction).mockResolvedValue({ commission_amount: 50, rule_name: 'Floor' });
    render(page());
    fireEvent.click(screen.getByRole('button', { name: 'Simulate' }));
    const preview = screen.getByRole('button', { name: 'Preview payout' }) as HTMLButtonElement;
    expect(preview.disabled).toBe(true);
    fireEvent.change(screen.getByLabelText('Employee'), { target: { value: 'emp-1' } });
    expect(preview.disabled).toBe(false);
    expect(preview.form).not.toBeNull();
    await act(async () => {
      fireEvent.submit(preview.form!);
    });
    expect(callErpFunction).toHaveBeenCalledWith('calculateCommission', {
      employee_id: 'emp-1',
      sale_total: 1000,
      sales_channel: 'pos',
    });
    expect(screen.getByText('$50.00')).toBeTruthy();

    // A preview of another sale total is not this one's.
    fireEvent.change(screen.getByLabelText(/^Pre-tax sale total/), { target: { value: '5000' } });
    expect(screen.queryByText('$50.00')).toBeNull();
  });

  it('simulates an invoice, and says when it earns', async () => {
    loaded();
    vi.mocked(callErpFunction).mockResolvedValue({
      commission_amount: 50,
      rule_name: 'Reps',
      earn_on: 'paid',
    });
    render(page());
    fireEvent.click(screen.getByRole('button', { name: 'Simulate' }));
    fireEvent.click(screen.getByRole('button', { name: 'Invoice' }));
    expect(screen.getByLabelText(/^Invoice total before tax/)).toBeTruthy();
    fireEvent.change(screen.getByLabelText('Employee'), { target: { value: 'emp-1' } });
    const preview = screen.getByRole('button', { name: 'Preview payout' }) as HTMLButtonElement;
    await act(async () => {
      fireEvent.submit(preview.form!);
    });
    expect(vi.mocked(callErpFunction).mock.calls[0]?.[1]).toMatchObject({
      sales_channel: 'invoice',
    });
    expect(screen.getByText('Reps · earned when it is paid in full')).toBeTruthy();
  });

  it('keeps the simulator Employee clearable while marking it required for assistive tech', () => {
    loaded();
    render(page());
    fireEvent.click(screen.getByRole('button', { name: 'Simulate' }));
    const employee = screen.getByLabelText('Employee') as HTMLInputElement;
    expect(employee.getAttribute('aria-required')).toBe('true');
    expect(employee.required).toBe(false);
  });

  it('previews a sale total with more decimals than cents, as a three-decimal currency has', async () => {
    loaded();
    vi.mocked(callErpFunction).mockResolvedValue({ commission_amount: 1.235 });
    render(page());
    fireEvent.click(screen.getByRole('button', { name: 'Simulate' }));
    fireEvent.change(screen.getByLabelText('Employee'), { target: { value: 'emp-1' } });
    fireEvent.change(screen.getByLabelText(/^Pre-tax sale total/), { target: { value: '12.345' } });
    const preview = screen.getByRole('button', { name: 'Preview payout' }) as HTMLButtonElement;
    await act(async () => {
      preview.form!.requestSubmit(preview);
    });
    expect(callErpFunction).toHaveBeenCalledWith('calculateCommission', {
      employee_id: 'emp-1',
      sale_total: 12.345,
      sales_channel: 'pos',
    });
  });

  describe('paying an employee out', () => {
    const owe = (...items: Record<string, unknown>[]) => {
      loaded();
      state.owed = {
        ...state.owed,
        data: {
          items: items.map((item) => ({ status: 'approved', employee_id: 'emp-1', ...item })),
          total: items.length,
        },
      };
    };
    const openPayOut = () => {
      fireEvent.click(screen.getByRole('button', { name: 'Pay out Ana Ruiz' }));
      return screen.getByRole('dialog', { name: 'Pay out Ana Ruiz' });
    };

    it('sends what they earned and the adjustment that comes off it in one request', async () => {
      owe(
        { id: 'sale', entry_type: 'sale', commission_amount: 20 },
        { id: 'less', entry_type: 'manual', commission_amount: -5 },
        { id: 'on-payslip', entry_type: 'sale', commission_amount: 7, payroll_item_id: 'p1' },
        { id: 'bo', entry_type: 'sale', commission_amount: 9, employee_id: 'emp-2' },
      );
      vi.mocked(callErpFunction).mockResolvedValue({ results: [{ ok: true }, { ok: true }] });
      render(page());
      expect(screen.getByRole('link', { name: 'Approved, not paid: $24.00' })).toBeTruthy();
      const sheet = openPayOut();
      expect(within(sheet).getByText('$15.00')).toBeTruthy();
      fireEvent.click(within(sheet).getByRole('button', { name: 'Bank' }));
      await act(async () => {
        fireEvent.click(within(sheet).getByRole('button', { name: 'Record $15.00 as paid' }));
      });
      const calls = vi
        .mocked(callErpFunction)
        .mock.calls.filter(([fn]) => fn === 'markCommissionEntriesPaid');
      expect(calls.map(([, payload]) => payload)).toEqual([
        { ids: ['less', 'sale'], payment_method: 'bank' },
      ]);
      expect(state.toast).toHaveBeenCalledWith('Paid Ana Ruiz $15.00.', 'success');
      expect(state.reloadOwed).toHaveBeenCalled();
      expect(screen.queryByRole('dialog', { name: 'Pay out Ana Ruiz' })).toBeNull();
    });

    describe('from a till', () => {
      const TILL = { id: 'shift-1', register_id: 'reg-1', register_name: 'Till 1' };
      const paid = () =>
        vi
          .mocked(callErpFunction)
          .mock.calls.filter(([fn]) => fn === 'markCommissionEntriesPaid')
          .map(([, payload]) => payload);
      beforeEach(() => {
        state.tillAppOn = true;
        vi.mocked(callErpFunction)
          .mockReset()
          .mockResolvedValue({ results: [{ ok: true }] });
        owe({ id: 'sale', entry_type: 'sale', commission_amount: 20 });
      });
      afterEach(() => {
        state.tillAppOn = false;
        state.tills = [];
        state.denied.clear();
      });

      it('takes the cash out of the only open one', async () => {
        state.tills = [TILL];
        render(page());
        const sheet = openPayOut();
        await act(async () => {
          fireEvent.click(within(sheet).getByRole('button', { name: 'Record $20.00 as paid' }));
        });
        expect(paid()).toEqual([
          {
            ids: ['sale'],
            payment_method: 'cash',
            register_id: 'reg-1',
            session_id: 'shift-1',
          },
        ]);
        expect(invalidateErpResources).toHaveBeenCalledWith('entity:CashierSession:');
        expect(invalidateErpResources).toHaveBeenCalledWith('entity:CashMovement:');
      });

      it('asks which one, and pays nothing until it is chosen', async () => {
        state.tills = [
          TILL,
          { ...TILL, id: 'shift-2', register_id: 'reg-2', register_name: 'Bar' },
        ];
        render(page());
        const sheet = openPayOut();
        const record = within(sheet).getByRole('button', { name: 'Record $20.00 as paid' });
        await act(async () => {
          fireEvent.click(record);
        });
        expect(within(sheet).getByText('Choose the till the cash comes out of.')).toBeTruthy();
        expect(paid()).toEqual([]);
        fireEvent.change(within(sheet).getByRole('combobox', { name: /Till/ }), {
          target: { value: 'shift-2' },
        });
        await act(async () => {
          fireEvent.click(record);
        });
        expect(paid()).toMatchObject([{ register_id: 'reg-2', session_id: 'shift-2' }]);
      });

      it('keeps saying that no till is open', async () => {
        render(page());
        const sheet = openPayOut();
        await act(async () => {
          fireEvent.click(within(sheet).getByRole('button', { name: 'Record $20.00 as paid' }));
        });
        expect(
          within(sheet).getByText(/^No till is open\..* choose other cash or bank\.$/),
        ).toBeTruthy();
        expect(paid()).toEqual([]);
      });

      it('leaves the tills alone for other cash', async () => {
        state.tills = [TILL];
        render(page());
        const sheet = openPayOut();
        fireEvent.click(within(sheet).getByRole('button', { name: 'Other cash' }));
        await act(async () => {
          fireEvent.click(within(sheet).getByRole('button', { name: 'Record $20.00 as paid' }));
        });
        expect(paid()).toEqual([{ ids: ['sale'], payment_method: 'cash' }]);
      });

      it('is not offered to somebody who may not see tills', () => {
        state.denied.add('cashier_sessions:view');
        render(page());
        const sheet = openPayOut();
        expect(within(sheet).queryByRole('button', { name: 'Cash from a till' })).toBeNull();
        expect(within(sheet).getByRole('button', { name: 'Cash' })).toBeTruthy();
      });
    });

    it('stays open and says why when the server refuses an entry', async () => {
      owe({ id: 'sale', entry_type: 'sale', commission_amount: 20 });
      vi.mocked(callErpFunction).mockResolvedValue({
        results: [{ ok: false, error: 'The period is closed.' }],
        failed: 1,
      });
      render(page());
      const sheet = openPayOut();
      await act(async () => {
        fireEvent.click(within(sheet).getByRole('button', { name: 'Record $20.00 as paid' }));
      });
      expect(within(sheet).getByRole('alert').textContent).toContain('The period is closed.');
      expect(state.toast).not.toHaveBeenCalled();
      expect(state.reloadOwed).toHaveBeenCalled();
    });

    it('is not offered for somebody who owes commission back, nor to someone who may not pay', () => {
      owe(
        { id: 'sale', entry_type: 'sale', commission_amount: 5 },
        { id: 'less', entry_type: 'manual', commission_amount: -20 },
      );
      const view = render(page());
      expect(screen.queryByRole('button', { name: /Pay out/ })).toBeNull();
      view.unmount();
      owe({ id: 'sale', entry_type: 'sale', commission_amount: 5 });
      state.denied.add('commission_entries:edit');
      try {
        render(page());
        expect(screen.queryByRole('button', { name: /Pay out/ })).toBeNull();
      } finally {
        state.denied.clear();
      }
    });
  });
});

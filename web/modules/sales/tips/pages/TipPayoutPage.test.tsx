// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import type { ReactNode, Ref } from 'react';
import { MemoryRouter, useLocation, useNavigationType } from 'react-router-dom';
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest';
import { callErpFunction } from '@erp-platform/api/client';
import TipPayoutPage from './TipPayoutPage';

interface Resource {
  data: unknown;
  error: string | null;
  errorStatus: null;
  loading: boolean;
  updatedAt?: number | null;
  reload: () => void;
}

const state = vi.hoisted(() => ({
  unpaid: { data: undefined, error: null, errorStatus: null, loading: false } as {
    data: unknown;
    error: string | null;
    errorStatus: null;
    loading: boolean;
    updatedAt?: number | null;
  },
  reload: { fn: () => undefined },
  tills: undefined as unknown,
  tillsError: null as string | null,
  timezone: undefined as string | undefined,
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null): Resource =>
    key === 'entity:TipEntry:tips-unpaid'
      ? { ...state.unpaid, reload: state.reload.fn }
      : key === 'entity:CashierSession:tips-open'
        ? {
            data: state.tills,
            error: state.tillsError,
            errorStatus: null,
            loading: false,
            reload: vi.fn(),
          }
        : { data: undefined, error: null, errorStatus: null, loading: false, reload: vi.fn() },
}));
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: vi.fn(),
  fetchEntitiesById: vi.fn(async () => []),
  fetchErpBootstrap: vi.fn(async () => null),
  listEntities: vi.fn(),
}));
vi.mock('@erp/hooks/useRefLabels', () => ({
  useRefLabels: () =>
    new Map([
      ['emp-1', 'Zoe'],
      ['emp-2', 'Ada'],
    ]),
}));
vi.mock('@erp/hooks/useErpSession', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/hooks/useErpSession')>()),
  useErpCan: () => () => true,
  useErpCompany: () => ({ id: 'co-1', name: 'Co', timezone: state.timezone, isDefault: true }),
  useErpCurrency: () => 'USD',
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ children, actions }: { children: ReactNode; actions?: ReactNode }) => (
    <main>
      {actions}
      {children}
    </main>
  ),
}));
vi.mock('@erp/components/RefPicker', () => ({
  RefPicker: ({
    label,
    value,
    onChange,
    inputRef,
    required,
    'aria-required': ariaRequired,
  }: {
    label: string;
    value: string;
    onChange: (id: string) => void;
    inputRef?: Ref<HTMLInputElement>;
    required?: boolean;
    'aria-required'?: boolean;
  }) => (
    <input
      ref={inputRef}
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
  useToast: () => ({ push: vi.fn() }),
}));

beforeAll(() => {
  window.matchMedia ??= ((query: string) => ({
    matches: false,
    media: query,
    onchange: null,
    addEventListener: () => undefined,
    removeEventListener: () => undefined,
    addListener: () => undefined,
    removeListener: () => undefined,
    dispatchEvent: () => false,
  })) as typeof window.matchMedia;
});

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  vi.useRealTimers();
  state.unpaid = { data: undefined, error: null, errorStatus: null, loading: false };
  state.tills = undefined;
  state.tillsError = null;
  state.timezone = undefined;
  vi.mocked(callErpFunction).mockReset();
});

function Where() {
  const location = useLocation();
  const how = useNavigationType();
  return (
    <output data-testid="where" data-how={how}>
      {location.search}
    </output>
  );
}

const tree = (url: string) => (
  <MemoryRouter initialEntries={[url]}>
    <TipPayoutPage />
    <Where />
  </MemoryRouter>
);

function open(url = '/erp/tips') {
  return render(tree(url));
}

const TIPS = [
  { id: 't-1', employee_id: 'emp-1', amount: 30, tip_date: '2026-11-25', status: 'unpaid' },
  { id: 't-2', employee_id: 'emp-2', amount: 12, tip_date: '2026-11-26', status: 'unpaid' },
];

function withTips(updatedAt: number | null = null) {
  state.unpaid = {
    data: { rows: TIPS, capped: false },
    error: null,
    errorStatus: null,
    loading: false,
    updatedAt,
  };
}

const viewerDecimal = (mark: string) =>
  vi.spyOn(Intl.NumberFormat.prototype, 'formatToParts').mockReturnValue([
    { type: 'integer', value: '1' },
    { type: 'decimal', value: mark },
    { type: 'fraction', value: '5' },
  ]);

const people = () =>
  within(screen.getByRole('list', { name: 'People owed tips' })).getAllByRole('button');

describe('TipPayoutPage', () => {
  it('searches and orders the payout list while keeping the whole team total', () => {
    withTips();
    open();
    fireEvent.change(screen.getByRole('combobox', { name: 'Order employees' }), {
      target: { value: 'name' },
    });
    expect(people()[0]?.textContent).toContain('Ada');
    fireEvent.change(screen.getByRole('searchbox', { name: 'Search employees' }), {
      target: { value: 'Zoe' },
    });
    expect(people()).toHaveLength(1);
    expect(people()[0]?.textContent).toContain('Zoe');
    expect(screen.getByLabelText('Tip figures').textContent).toContain('$42.00');
    fireEvent.click(screen.getByRole('button', { name: 'Clear search' }));
    expect(people()).toHaveLength(2);
  });

  it('links the selected employee’s unpaid tips', () => {
    withTips();
    open('/erp/tips?employee=emp-1');
    expect(screen.getByRole('link', { name: 'Review unpaid tips' }).getAttribute('href')).toBe(
      '/erp/tips/entries?status=unpaid&f.employee_id=emp-1',
    );
  });

  it('waits for the employee-specific count when the overall read is capped', () => {
    withTips();
    state.unpaid.data = { rows: TIPS, capped: true };
    open('/erp/tips?employee=emp-1');
    expect(
      screen.getByRole('button', { name: 'Check unpaid tips first' }).hasAttribute('disabled'),
    ).toBe(true);
    expect(callErpFunction).not.toHaveBeenCalled();
  });

  it('uses the company day when the link has a malformed date', () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date('2026-12-02T12:00:00Z'));
    withTips();
    open('/erp/tips?upto=2026-02-31');
    expect(screen.getByLabelText<HTMLInputElement>(/^Tips up to/).value).toBe('2026-12-02');
  });

  it('pays tips up to the UTC day, the day checkout dates them, when the company has no zone', () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    state.unpaid = {
      data: { rows: [], capped: false },
      error: null,
      errorStatus: null,
      loading: false,
    };
    for (const instant of ['2026-12-02T00:30:00Z', '2026-12-02T23:30:00Z']) {
      vi.setSystemTime(new Date(instant));
      const view = open();
      const upTo = screen.getByLabelText(/^Tips up to/);
      expect((upTo as HTMLInputElement).value).toBe('2026-12-02');
      view.unmount();
    }
  });

  it('pays tips up to the company’s own day, the day checkout dates each tip', () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date('2026-12-02T10:30:00Z'));
    state.timezone = 'Pacific/Kiritimati';
    state.unpaid = {
      data: { rows: [], capped: false },
      error: null,
      errorStatus: null,
      loading: false,
    };
    open();
    expect((screen.getByLabelText(/^Tips up to/) as HTMLInputElement).value).toBe('2026-12-03');
  });

  it('keeps a day chosen in the link', () => {
    state.unpaid = {
      data: { rows: [], capped: false },
      error: null,
      errorStatus: null,
      loading: false,
    };
    open('/erp/tips?upto=2026-11-30');
    expect((screen.getByLabelText(/^Tips up to/) as HTMLInputElement).value).toBe('2026-11-30');
  });

  it('keeps a day the viewer picks in the link, even today', () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date('2026-12-02T12:00:00Z'));
    withTips();
    open('/erp/tips?upto=2026-11-30');
    fireEvent.change(screen.getByLabelText(/^Tips up to/), { target: { value: '2026-12-02' } });
    expect(screen.getByTestId('where').textContent).toBe('?upto=2026-12-02');
  });

  it('shows the page failure card when the unpaid tips never loaded', () => {
    const reload = vi.fn();
    state.reload.fn = reload;
    state.unpaid = { data: undefined, error: 'Network down', errorStatus: null, loading: false };
    open();
    const alert = screen.getByRole('alert');
    expect(within(alert).getByText('Could not load tips.')).toBeTruthy();
    within(alert).getByRole('button', { name: 'Try again' }).click();
    expect(reload).toHaveBeenCalledOnce();
    expect(screen.queryByRole('region', { name: 'Who is owed' })).toBeNull();
  });

  it('says no matches when the chosen day hides every tip, and clears back to today', () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date('2026-12-02T12:00:00Z'));
    withTips();
    open('/erp/tips?upto=2026-11-20');
    expect(screen.queryByText('Nobody is owed tips')).toBeNull();
    expect(screen.getByText('No matches')).toBeTruthy();
    expect(screen.getByText('Every unpaid tip is dated after Nov 20, 2026.')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Show tips up to today' }));
    expect(screen.getByTestId('where').textContent).toBe('');
    expect((screen.getByLabelText(/^Tips up to/) as HTMLInputElement).value).toBe('2026-12-02');
    expect(people()).toHaveLength(2);
    expect(document.activeElement).toBe(people()[0]);
  });

  it('keeps the figures under a quiet notice when only a refresh failed', () => {
    withTips();
    state.unpaid = { ...state.unpaid, error: 'Network down' };
    open();
    const notice = screen
      .getAllByRole('status')
      .find((status) => status.textContent?.includes('Could not load tips.'));
    expect(notice?.textContent).toContain('Network down');
    expect(screen.queryByRole('alert')).toBeNull();
    expect(people()).toHaveLength(2);
  });

  it('keeps the first-run empty state when nobody is owed at all', () => {
    state.unpaid = {
      data: { rows: [], capped: false },
      error: null,
      errorStatus: null,
      loading: false,
    };
    open('/erp/tips?upto=2026-11-20');
    expect(screen.getByText('Nobody is owed tips')).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Show tips up to today' })).toBeNull();
  });

  it('moves a cursor through the people with j and k and picks one with Enter', () => {
    withTips(Date.now() - 60_000);
    open();
    expect(screen.getByRole('main').textContent).toContain('Updated');
    fireEvent.keyDown(document.body, { key: 'j' });
    fireEvent.keyDown(document.body, { key: 'j' });
    fireEvent.keyDown(document.body, { key: 'k' });
    expect(people()[0]?.getAttribute('data-active')).toBe('true');
    expect(people()[1]?.getAttribute('data-active')).toBeNull();
    fireEvent.keyDown(document.body, { key: 'Enter' });
    expect(screen.getByTestId('where').textContent).toBe('?employee=emp-1');
    expect(people()[0]?.getAttribute('aria-pressed')).toBe('true');
  });

  it('opens the pool calculator as a new history step and keeps it in the link', () => {
    withTips();
    open();
    fireEvent.click(screen.getByRole('button', { name: 'Pool calculator' }));
    const where = screen.getByTestId('where');
    expect(where.textContent).toBe('?view=pool');
    expect(where.getAttribute('data-how')).toBe('PUSH');
    expect(screen.getByRole('table', { name: 'Pool shares' })).toBeTruthy();
  });

  it('totals the pool and keeps focus in the table when a person is taken out', async () => {
    withTips();
    open('/erp/tips?view=pool');
    const table = screen.getByRole('table', { name: 'Pool shares' });
    const total = within(table).getByRole('rowheader', { name: 'Total' }).closest('tr');
    expect(total?.textContent).toContain('$42.00');
    const removeButtons = within(table).getAllByRole('button', { name: /out of the pool$/ });
    expect(removeButtons).toHaveLength(2);
    removeButtons[0]?.focus();
    await act(async () => {
      removeButtons[0]?.click();
    });
    const left = within(table).getAllByRole('button', { name: /out of the pool$/ });
    expect(left).toHaveLength(1);
    expect(document.activeElement).toBe(left[0]);
  });

  it('takes the last person out of the pool and lands on the picker', async () => {
    withTips();
    open('/erp/tips?view=pool');
    const table = screen.getByRole('table', { name: 'Pool shares' });
    const first = within(table).getAllByRole('button', { name: /out of the pool$/ })[0]!;
    first.focus();
    await act(async () => {
      first.click();
    });
    const last = within(table).getByRole('button', { name: /out of the pool$/ });
    expect(document.activeElement).toBe(last);
    await act(async () => {
      last.click();
    });
    expect(screen.getByText('Nobody is in the pool')).toBeTruthy();
    expect(document.activeElement).toBe(screen.getByLabelText('Add to the pool'));
  });

  it('reads a comma decimal in the hours where the viewer writes decimals with a comma', () => {
    viewerDecimal(',');
    withTips();
    open('/erp/tips?view=pool');
    const table = screen.getByRole('table', { name: 'Pool shares' });
    const [first, second] = within(table).getAllByRole('textbox', { name: /^Hours for/ });
    fireEvent.change(first!, { target: { value: '7,5' } });
    fireEvent.change(second!, { target: { value: '7.5' } });
    const shares = within(table)
      .getAllByRole('row')
      .filter((row) => row.closest('tbody') !== null)
      .map((row) => row.textContent?.includes('$21.00'));
    expect(shares).toEqual([true, true]);
  });

  it('reads a comma in the pool amount as thousands where the viewer writes decimals with a dot', () => {
    viewerDecimal('.');
    withTips();
    open('/erp/tips?view=pool');
    const table = screen.getByRole('table', { name: 'Pool shares' });
    for (const hours of within(table).getAllByRole('textbox', { name: /^Hours for/ })) {
      fireEvent.change(hours, { target: { value: '1' } });
    }
    fireEvent.change(screen.getByLabelText('Pool'), { target: { value: '1,000' } });
    const total = within(table).getByRole('rowheader', { name: 'Total' }).closest('tr');
    expect(total?.textContent).toContain('$1,000.00');
  });

  it('puts focus on the hours of a person added to the pool', () => {
    withTips();
    open('/erp/tips?view=pool');
    fireEvent.change(screen.getByLabelText('Add to the pool'), { target: { value: 'emp-3' } });
    fireEvent.click(screen.getByRole('button', { name: 'Add' }));
    const hours = within(screen.getByRole('table', { name: 'Pool shares' })).getAllByRole(
      'textbox',
      { name: /^Hours for/ },
    );
    expect(hours).toHaveLength(3);
    expect(document.activeElement).toBe(hours[2]);
  });

  it('moves focus from the spent pay button to the next person once the payout lands', async () => {
    withTips();
    vi.mocked(callErpFunction).mockResolvedValue({ total: 30 });
    const view = open('/erp/tips?employee=emp-1');
    const pay = screen.getByRole('button', { name: /^Pay \$30/ }) as HTMLButtonElement;
    pay.focus();
    await act(async () => {
      fireEvent.click(pay);
    });
    expect(callErpFunction).toHaveBeenCalledWith(
      'payoutTips',
      expect.objectContaining({ employee_id: 'emp-1', method: 'bank' }),
    );
    expect(document.activeElement).toBe(pay);

    state.unpaid = { ...state.unpaid, data: { rows: [TIPS[1]], capped: false } };
    view.rerender(tree('/erp/tips?employee=emp-1'));
    expect(pay.disabled).toBe(true);
    expect(pay.textContent).toContain('Nothing owed');
    expect(people()).toHaveLength(1);
    expect(document.activeElement).toBe(people()[0]);
  });

  it('moves focus to the list heading once the last person owed is paid', async () => {
    state.unpaid = {
      data: { rows: [TIPS[0]], capped: false },
      error: null,
      errorStatus: null,
      loading: false,
    };
    vi.mocked(callErpFunction).mockResolvedValue({ total: 30 });
    const view = open('/erp/tips?employee=emp-1');
    const pay = screen.getByRole('button', { name: /^Pay \$30/ });
    pay.focus();
    await act(async () => {
      fireEvent.click(pay);
    });
    state.unpaid = { ...state.unpaid, data: { rows: [], capped: false } };
    view.rerender(tree('/erp/tips?employee=emp-1'));
    expect(screen.getByText('Nobody is owed tips')).toBeTruthy();
    expect(document.activeElement?.closest('h2')?.textContent).toContain('Who is owed');
  });

  it('keeps focus on a busy pay button whose person left mid-payout, then moves it on', async () => {
    withTips();
    let settle: (value: unknown) => void = () => undefined;
    vi.mocked(callErpFunction).mockReturnValue(
      new Promise((resolve) => {
        settle = resolve;
      }),
    );
    const view = open('/erp/tips?employee=emp-1');
    const pay = screen.getByRole('button', { name: /^Pay \$30/ }) as HTMLButtonElement;
    pay.focus();
    await act(async () => {
      fireEvent.click(pay);
    });
    state.unpaid = { ...state.unpaid, data: { rows: [TIPS[1]], capped: false } };
    view.rerender(tree('/erp/tips?employee=emp-1'));
    expect(pay.disabled).toBe(false);
    expect(pay.getAttribute('aria-disabled')).toBe('true');
    expect(document.activeElement).toBe(pay);
    await act(async () => {
      settle({ total: 30 });
    });
    expect(pay.disabled).toBe(true);
    view.rerender(tree('/erp/tips?employee=emp-1'));
    expect(document.activeElement).toBe(people()[0]);
  });

  it('leaves focus where the viewer moved it after a payout', async () => {
    withTips();
    vi.mocked(callErpFunction).mockResolvedValue({ total: 30 });
    const view = open('/erp/tips?employee=emp-1');
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: /^Pay \$30/ }));
    });
    const notes = screen.getByLabelText('Notes');
    notes.focus();
    state.unpaid = { ...state.unpaid, data: { rows: [TIPS[1]], capped: false } };
    view.rerender(tree('/erp/tips?employee=emp-1'));
    expect(document.activeElement).toBe(notes);
  });

  it('marks the Employee picker required for assistive tech only, so it keeps its clear button', () => {
    withTips();
    open('/erp/tips?employee=emp-1');
    const employee = screen.getByLabelText('Employee') as HTMLInputElement;
    expect(employee.getAttribute('aria-required')).toBe('true');
    expect(employee.required).toBe(false);
  });

  it('puts a till problem on the till field and focuses it', async () => {
    withTips();
    state.tills = { items: [{ id: 'ses-1', session_number: 'S-1', register_name: 'Front' }] };
    open('/erp/tips?employee=emp-1');
    fireEvent.click(screen.getByRole('button', { name: 'Cash from a till' }));
    const till = screen.getByLabelText(/^Open till/) as HTMLSelectElement;
    fireEvent.change(till, { target: { value: 'ses-1' } });
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: /^Pay \$30/ }));
    });
    expect(till.getAttribute('aria-invalid')).toBe('true');
    expect(screen.getByRole('alert').textContent).toBe(
      'Choose the open till the cash comes out of.',
    );
    expect(document.activeElement).toBe(till);
  });

  it('says at the top of the form why cash cannot go out when the open tills never loaded', async () => {
    withTips();
    state.tillsError = 'Network down';
    open('/erp/tips?employee=emp-1');
    fireEvent.click(screen.getByRole('button', { name: 'Cash from a till' }));
    expect(screen.queryByLabelText(/^Open till/)).toBeNull();
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: /^Pay \$30/ }));
    });
    const message = screen
      .getAllByRole('alert')
      .find((alert) => alert.textContent === 'Choose the open till the cash comes out of.');
    expect(message).toBeTruthy();
    expect(document.activeElement).toBe(message);
  });

  it('clears a previously picked till when it is no longer open after reload', () => {
    withTips();
    state.tills = {
      items: [
        { id: 'ses-1', session_number: 'S-1', register_id: 'reg-1', register_name: 'Front' },
        { id: 'ses-2', session_number: 'S-2', register_id: 'reg-2', register_name: 'Back' },
      ],
    };
    const view = open('/erp/tips?employee=emp-1');
    fireEvent.click(screen.getByRole('button', { name: 'Cash from a till' }));
    const till = screen.getByLabelText(/^Open till/) as HTMLSelectElement;
    fireEvent.change(till, { target: { value: 'ses-1' } });
    expect(till.value).toBe('ses-1');

    state.tills = {
      items: [{ id: 'ses-2', session_number: 'S-2', register_id: 'reg-2', register_name: 'Back' }],
    };
    view.rerender(tree('/erp/tips?employee=emp-1'));
    expect((screen.getByLabelText(/^Open till/) as HTMLSelectElement).value).toBe('');
  });
});

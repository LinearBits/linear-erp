// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import { erpRequest, listEntities } from '@erp-platform/api/client';
import CustomerDisplayPage from './CustomerDisplayPage';
import DevicesPage from './DevicesPage';
import EndOfDayPage from './EndOfDayPage';
import LiveTillsPage from './LiveTillsPage';
import ReceiptPreviewPage from './ReceiptPreviewPage';
import ReconciliationPage from './ReconciliationPage';
import SalesLedgerPage from './SalesLedgerPage';
import SellPage from './SellPage';
import TillApprovalsPage from './TillApprovalsPage';
import TillsPage from './TillsPage';
import TipsReportPage from './TipsReportPage';

interface Read {
  readonly data?: unknown;
  readonly error?: string | null;
  readonly lastError?: string | null;
  readonly loading?: boolean;
  readonly updatedAt?: number | null;
}

const state = vi.hoisted(() => ({
  denied: new Set<string>(),
  reads: new Map<string, Read>(),
  loaders: new Map<string, (signal: AbortSignal) => Promise<unknown>>(),
  reload: vi.fn(),
  call: vi.fn((): Promise<unknown> => Promise.resolve(null)),
  announce: vi.fn(),
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null, load: (signal: AbortSignal) => Promise<unknown>) => {
    if (
      key?.startsWith('entity:Sale:ledger') ||
      key?.startsWith('entity:TipEntry:report:') ||
      key === 'entity:CashierSession:live' ||
      key === 'entity:ApprovalWorkflow:pos-till-approvals'
    )
      state.loaders.set(key, load);
    const hit =
      key === null
        ? undefined
        : [...state.reads.entries()].find(([prefix]) => key.startsWith(prefix))?.[1];
    return {
      data: hit?.data,
      error: hit?.error ?? null,
      errorStatus: null,
      lastError: hit?.lastError ?? hit?.error ?? null,
      loading: hit?.loading ?? false,
      reload: state.reload,
      updatedAt: hit?.updatedAt ?? null,
    };
  },
}));
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: state.call,
  erpRequest: vi.fn(async () => null),
  fetchEntitiesById: vi.fn(async () => []),
  fetchErpBootstrap: vi.fn(async () => null),
  getEntity: vi.fn(),
  listEntities: vi.fn(async () => ({ items: [], total: 0 })),
}));
vi.mock('@erp/hooks/useErpSession', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/hooks/useErpSession')>()),
  useErpCan: () => (permission: string) => !state.denied.has(permission),
  useErpCurrency: () => 'USD',
  useErpCompany: () => ({ name: 'Corner shop', timezone: 'UTC' }),
  useErpRole: () => 'manager',
}));
vi.mock('@erp/hooks/useRefLabels', () => ({
  useRefLabels: () =>
    new Map([
      ['emp-1', 'Ana Ruiz'],
      ['reg-1', 'Front till'],
    ]),
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({
    title,
    children,
    actions,
  }: {
    title: string;
    children: ReactNode;
    actions?: ReactNode;
  }) => (
    <main>
      <h1>{title}</h1>
      <div data-testid="page-actions">{actions}</div>
      {children}
    </main>
  ),
}));
vi.mock('@erp/components/RefPicker', () => ({
  RefPicker: ({
    label,
    name,
    value,
    onChange,
  }: {
    label?: string;
    name: string;
    value: string;
    onChange: (id: string) => void;
  }) => (
    <input
      aria-label={label ?? name}
      value={value}
      onChange={(event) => onChange(event.target.value)}
    />
  ),
}));
vi.mock('@/platform/session/authContext', () => ({
  useAuth: () => ({ userId: 'manager-1', profile: { display_name: 'Mona' } }),
}));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: vi.fn() }),
  announce: state.announce,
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
  state.reads.clear();
  state.denied.clear();
  state.loaders.clear();
  vi.mocked(listEntities).mockClear();
  state.reload.mockClear();
  state.call.mockClear();
  state.announce.mockClear();
});

const NOW = Date.now();
const SESSION = {
  id: 'sess-1',
  session_number: 'S-001',
  register_id: 'reg-1',
  register_name: 'Front till',
  cashier_name: 'Omar',
  opened_at: '2026-11-18T08:00:00Z',
  opening_balance: 100,
  total_sales: 250,
  total_transactions: 4,
  status: 'open',
};

function Where() {
  const location = useLocation();
  return <output data-testid="where">{location.search}</output>;
}

function show(page: ReactNode, url = '/') {
  return render(
    <MemoryRouter initialEntries={[url]}>
      {page}
      <Where />
    </MemoryRouter>,
  );
}

const search = () => screen.getByTestId('where').textContent ?? '';

describe('Open tills', () => {
  it('searches by session, register and cashier, sorting and totaling the visible shifts', () => {
    const after = {
      ...SESSION,
      id: 'sess-2',
      session_number: 'S-002',
      register_name: 'Back till',
      cashier_name: 'Leila',
      total_transactions: 9,
      total_sales: 375,
    };
    state.reads.set('entity:CashierSession:pos-open', {
      data: { items: [SESSION, after], total: 2 },
    });
    show(<TillsPage />, '/?sort=-total_transactions');
    const table = screen.getByRole('table', { name: 'Open tills' });
    expect(within(table).getAllByRole('row')[1]?.textContent).toContain('Leila');
    const field = screen.getByRole('searchbox', { name: 'Search open tills' });
    for (const value of ['s-002', 'BACK', 'leila']) {
      fireEvent.change(field, { target: { value } });
      expect(within(table).queryByText('Omar')).toBeNull();
      expect(within(table).getByText('1 open till shown')).toBeTruthy();
      expect(within(table).getAllByText('$375.00')).toHaveLength(2);
    }
    fireEvent.change(field, { target: { value: 'missing' } });
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(within(table).getByText('Omar')).toBeTruthy();
    expect(search()).toContain('sort=-total_transactions');
  });

  it('limits the actionable view to tills the employee can run or close', () => {
    state.denied.add('pos:manage');
    state.denied.add('pos:approve');
    state.reads.set('pos:users', { data: [{ id: 'emp-1', is_you: true }] });
    const mine = { ...SESSION, cashier_id: 'emp-1' };
    const other = { ...SESSION, cashier_id: 'emp-2', id: 'sess-2', cashier_name: 'Leila' };
    state.reads.set('entity:CashierSession:pos-open', { data: { items: [mine, other], total: 2 } });
    show(<TillsPage />);
    const table = screen.getByRole('table', { name: 'Open tills' });
    fireEvent.click(screen.getByRole('switch', { name: 'Can move cash or close' }));
    expect(within(table).getByText('Omar')).toBeTruthy();
    expect(within(table).queryByText('Leila')).toBeNull();
    expect(within(table).getByRole('button', { name: 'Pay in' })).toBeTruthy();
  });

  it('keeps blind sales hidden in the table and totals, while retaining recorded zeroes', () => {
    const blind = { ...SESSION, id: 'sess-2', total_sales: undefined, total_transactions: null };
    const zero = { ...SESSION, total_sales: 0, total_transactions: 0 };
    state.reads.set('entity:CashierSession:pos-open', { data: { items: [blind, zero], total: 2 } });
    show(<TillsPage />, '/?sort=total_sales');
    const table = screen.getByRole('table', { name: 'Open tills' });
    const rows = within(table).getAllByRole('row');
    expect(rows[1]?.textContent).toContain('$0.00');
    expect(rows[2]?.textContent).toContain('Hidden');
    expect(rows[3]?.textContent).toContain('Hidden');
    expect(screen.getByText('Transaction count hidden')).toBeTruthy();
    expect(screen.getAllByText('$0.00')).toHaveLength(1);
  });

  it('identifies partial shift totals even if the server count is unavailable', () => {
    state.reads.set('entity:CashierSession:pos-open', {
      data: { items: [SESSION], total: 1, capped: true },
    });
    show(<TillsPage />);
    expect(screen.getByText(/Totals cover loaded tills only/)).toBeTruthy();
    expect(screen.getByText('At least 1')).toBeTruthy();
  });

  it('lists the open tills with their totals and when they were read', () => {
    state.reads.set('entity:CashierSession:pos-open', {
      data: {
        items: [SESSION, { ...SESSION, id: 'sess-2', session_number: 'S-002' }],
        total: 2,
      },
      updatedAt: NOW - 60_000,
    });
    show(<TillsPage />);
    const table = screen.getByRole('table', { name: 'Open tills' });
    expect(within(table).getByText('S-002')).toBeTruthy();
    expect(within(table).getByText('2 open tills')).toBeTruthy();
    expect(within(table).getByText('$500.00')).toBeTruthy();
    expect(screen.getByTestId('page-actions').textContent).toMatch(/Updated/);
  });

  it('shows a failure card with a retry when the tills cannot be read', () => {
    state.reads.set('entity:CashierSession:pos-open', {
      error: 'Network down',
    });
    show(<TillsPage />);
    expect(screen.getByText('Could not load the open tills.')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(state.reload).toHaveBeenCalled();
  });

  it('opens a till with n', () => {
    state.reads.set('entity:CashierSession:pos-open', {
      data: { items: [], total: 0 },
    });
    show(<TillsPage />);
    const open = screen.getAllByRole('button', { name: 'Open a till' })[0];
    expect(open?.getAttribute('aria-keyshortcuts')).toBe('n');
    fireEvent.keyDown(document.body, { key: 'n' });
    expect(screen.getByRole('dialog', { name: 'Open a till' })).toBeTruthy();
  });
});

describe('Live tills', () => {
  it('reads open shifts beyond the first 100', async () => {
    show(<LiveTillsPage />);
    const first = Array.from({ length: 100 }, (_, i) => ({ id: String(i), register_id: `r-${i}` }));
    vi.mocked(listEntities)
      .mockResolvedValueOnce({ items: first, total: 101 })
      .mockResolvedValueOnce({ items: [SESSION], total: 101 });
    const load = state.loaders.get('entity:CashierSession:live');
    expect(await load?.(new AbortController().signal)).toEqual({
      items: [...first, SESSION],
      total: 101,
    });
    expect(listEntities).toHaveBeenLastCalledWith(
      'CashierSession',
      expect.objectContaining({
        filter: { status: 'open' },
        size: 100,
        page: 2,
      }),
    );
  });

  it('keeps unmatched registers visible as unknown when the session list is incomplete', () => {
    state.reads.set('entity:Register:live', {
      data: {
        items: [
          { id: 'reg-1', name: 'Front till' },
          { id: 'reg-2', name: 'Back till', current_balance: 5 },
        ],
        total: 2,
      },
    });
    state.reads.set('entity:CashierSession:live', { data: { items: [SESSION], total: 1001 } });
    show(<LiveTillsPage />);
    const board = screen.getByRole('list', { name: 'Registers' });
    expect(within(board).getByText('Unknown')).toBeTruthy();
    expect(within(board).queryByText('Closed')).toBeNull();
    expect(within(board).queryByText(/Drawer left with/)).toBeNull();
    expect(screen.getByText('At least 1')).toBeTruthy();
    fireEvent.click(screen.getByRole('switch', { name: 'Closed registers' }));
    expect(within(board).getByText('Back till')).toBeTruthy();
    fireEvent.click(screen.getByRole('switch', { name: 'Closed registers' }));
  });

  it('finds quiet terminals and sorts open shifts by sales', () => {
    state.reads.set('entity:Register:live', {
      data: {
        items: [
          { id: 'reg-1', name: 'Front till' },
          { id: 'reg-2', name: 'Back till' },
        ],
        total: 2,
      },
    });
    state.reads.set('entity:CashierSession:live', {
      data: {
        items: [
          { ...SESSION, last_heartbeat: new Date(NOW - 10 * 60_000).toISOString() },
          { ...SESSION, id: 'sess-2', register_id: 'reg-2', cashier_name: 'Mira', total_sales: 80 },
        ],
        total: 2,
      },
    });
    show(<LiveTillsPage />);
    const registers = screen.getByRole('list', { name: 'Registers' });
    fireEvent.change(screen.getByRole('combobox', { name: 'Register order' }), {
      target: { value: '-total' },
    });
    expect(registers.firstElementChild?.textContent).toContain('Front till');
    fireEvent.click(screen.getByRole('switch', { name: /Quiet or silent terminals/ }));
    expect(within(registers).queryByText('Mira')).toBeNull();
    fireEvent.change(screen.getByRole('searchbox', { name: 'Search registers' }), {
      target: { value: 'Mira' },
    });
    expect(screen.getByText('No matches for “Mira”')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(screen.getByText('Mira')).toBeTruthy();
  });

  it('keeps takings in separate currencies and reveals all cashiers', () => {
    const rows = Array.from({ length: 7 }, (_, i) => ({
      status: 'completed',
      total: 10,
      currency: 'USD',
      cashier_id: `emp-${i}`,
      cashier_name: `Cashier ${i}`,
    }));
    state.reads.set('entity:Sale:live:', {
      data: {
        rows: [...rows, { status: 'completed', total: 75, currency: 'EGP', cashier_name: 'Ahmed' }],
        total: 8,
        capped: false,
      },
    });
    show(<LiveTillsPage />);
    expect(screen.getByText('$70.00')).toBeTruthy();
    const cashiers = screen.getByRole('list', { name: 'Takings by cashier' });
    expect(cashiers.children).toHaveLength(6);
    fireEvent.click(screen.getByRole('button', { name: 'Show all cashiers' }));
    expect(cashiers.children).toHaveLength(7);
    fireEvent.change(screen.getByRole('combobox', { name: 'Takings currency' }), {
      target: { value: 'EGP' },
    });
    expect(cashiers.textContent).toContain('Ahmed');
    expect(screen.queryByText('$70.00')).toBeNull();
  });

  it('shows each register and when the board was read', () => {
    state.reads.set('entity:Register:live', {
      data: {
        items: [{ id: 'reg-1', name: 'Front till', status: 'open' }],
        total: 1,
      },
      updatedAt: NOW - 120_000,
    });
    state.reads.set('entity:CashierSession:live', {
      data: { items: [SESSION], total: 1 },
      updatedAt: NOW - 60_000,
    });
    state.reads.set('entity:Sale:live:', {
      data: { rows: [], capped: false, total: 0 },
      updatedAt: NOW,
    });
    show(<LiveTillsPage />);
    expect(screen.getByRole('list', { name: 'Registers' }).textContent).toMatch(/Front till/);
    expect(screen.getByText('1 of 1')).toBeTruthy();
    expect(screen.getByTestId('page-actions').textContent).toMatch(/Updated 2 min/);
  });

  it('names the read that failed under Registers, with its own error, and retries', () => {
    state.reads.set('entity:Register:live', {
      data: {
        items: [{ id: 'reg-1', name: 'Front till', status: 'open' }],
        total: 1,
      },
      error: 'Registers refresh failed',
    });
    state.reads.set('entity:CashierSession:live', { error: 'Shifts are down' });
    state.reads.set('entity:Sale:live:', {
      data: { rows: [], capped: false, total: 0 },
    });
    show(<LiveTillsPage />);
    const registers = screen.getByRole('region', { name: /^Registers/ });
    expect(within(registers).getByText('Could not load the open shifts.')).toBeTruthy();
    expect(within(registers).getByText('Shifts are down')).toBeTruthy();
    expect(within(registers).queryByText('Registers refresh failed')).toBeNull();
    expect(screen.getByTestId('page-actions').textContent).toMatch(
      /Could not refresh \(Registers refresh failed\)/,
    );
    fireEvent.click(within(registers).getByRole('button', { name: 'Try again' }));
    expect(state.reload).toHaveBeenCalled();
  });

  it('offers one retry for a failed sales read, under Takings by hour', () => {
    state.reads.set('entity:Register:live', {
      data: {
        items: [{ id: 'reg-1', name: 'Front till', status: 'open' }],
        total: 1,
      },
    });
    state.reads.set('entity:CashierSession:live', {
      data: { items: [SESSION], total: 1 },
    });
    state.reads.set('entity:Sale:live:', { error: 'Sales are down' });
    show(<LiveTillsPage />);
    const hourly = screen.getByText('Takings by hour').closest('section') as HTMLElement;
    const cashiers = screen.getByText('Cashiers today').closest('section') as HTMLElement;
    expect(within(hourly).getByText('Sales are down')).toBeTruthy();
    expect(within(hourly).getAllByRole('button', { name: 'Try again' })).toHaveLength(1);
    expect(within(cashiers).queryByRole('button', { name: 'Try again' })).toBeNull();
    expect(within(cashiers).getByText(/Try again under Takings by hour/)).toBeTruthy();
    expect(screen.getAllByRole('button', { name: 'Try again' })).toHaveLength(1);
  });
});

describe('Till approvals', () => {
  it('shows the discount depth and prevents a manager deciding their own request', () => {
    state.reads.set('entity:ApprovalWorkflow:pos-till-approvals', {
      data: {
        items: [
          {
            id: 'approval-1',
            created_at: new Date().toISOString(),
            raw_payload: {
              binding: { action: 'apply_discount', resource_id: 'till-1', amount: 20 },
              metadata: { requested_by: 'manager-1', discount_pct: 25 },
            },
          },
        ],
        total: 1,
      },
    });
    show(<TillApprovalsPage />);
    expect(screen.getByText(/Discount 25/)).toBeTruthy();
    expect(screen.getByText(/Another manager must decide/)).toBeTruthy();
    expect(screen.queryByRole('button', { name: /Approve|Turn down/ })).toBeNull();
  });

  it('requires a reason to turn down cash out even with Enter', async () => {
    state.reads.set('entity:ApprovalWorkflow:pos-till-approvals', {
      data: {
        items: [
          {
            id: 'approval-1',
            created_at: new Date().toISOString(),
            raw_payload: {
              binding: { action: 'cash_out', resource_id: 'till-1', amount: 20 },
              metadata: { requested_by: 'cashier-1' },
            },
          },
        ],
        total: 1,
      },
    });
    show(<TillApprovalsPage />);
    fireEvent.click(screen.getByRole('button', { name: 'Turn down…' }));
    const reason = screen.getByRole('textbox');
    fireEvent.change(reason, { target: { value: '  ' } });
    fireEvent.keyDown(reason, { key: 'Enter' });
    expect(state.call).not.toHaveBeenCalled();
    expect(screen.getByRole('button', { name: 'Turn down' })).toHaveProperty('disabled', true);
    fireEvent.change(reason, { target: { value: ' Missing receipt ' } });
    await act(async () => fireEvent.keyDown(reason, { key: 'Enter' }));
    expect(state.call).toHaveBeenCalledWith(
      'decidePosRemoteApproval',
      expect.objectContaining({
        id: 'approval-1',
        decision: 'reject',
        reason: 'Missing receipt',
        approval_amount: 20,
      }),
    );
  });

  it('finds expiring requests on later pages and clears the urgency filter', async () => {
    const rows = [1, 9, 11].map((minutes) => ({
      id: `apr-${minutes}`,
      created_at: new Date(Date.now() - minutes * 60_000).toISOString(),
      raw_payload: {
        binding: { action: 'cash_out', resource_id: `till-${minutes}`, amount: 5 },
        metadata: { cashier_name: `Cashier ${minutes}` },
      },
    }));
    const key = 'entity:ApprovalWorkflow:pos-till-approvals';
    state.reads.set(key, { data: { items: rows, total: rows.length } });
    show(<TillApprovalsPage />);
    const list = screen.getByRole('list', { name: 'Till requests' });
    fireEvent.click(screen.getByRole('switch', { name: /Expiring in 2 minutes/ }));
    expect(within(list).getAllByRole('button')).toHaveLength(1);
    expect(within(list).getByRole('button', { name: /Cashier 9/ })).toBeTruthy();
    expect(search()).toContain('urgent=1');
    fireEvent.change(screen.getByRole('searchbox', { name: 'Search requests' }), {
      target: { value: 'missing' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(search()).not.toContain('urgent=1');
    expect(
      within(screen.getByRole('list', { name: 'Till requests' })).getByRole('button', {
        name: /Cashier 1\b/,
      }),
    ).toBeTruthy();
    vi.mocked(listEntities)
      .mockResolvedValueOnce({
        items: Array.from({ length: 100 }, (_, i) => ({ ...rows[0], id: `later-${i}` })),
        total: 101,
      })
      .mockResolvedValueOnce({ items: [rows[1]!], total: 101 });
    const data = await state.loaders.get(key)?.(new AbortController().signal);
    expect(data).toMatchObject({ total: 101, capped: false });
    expect(listEntities).toHaveBeenLastCalledWith(
      'ApprovalWorkflow',
      expect.objectContaining({
        page: 2,
        filter: { entity_type: 'POSApproval', status: 'pending' },
      }),
    );
  });

  it('keeps requests readable without offering a decision to a viewer', () => {
    state.denied.add('pos:approve');
    state.reads.set('entity:ApprovalWorkflow:pos-till-approvals', {
      data: {
        items: [
          {
            id: 'apr-1',
            created_at: new Date(NOW).toISOString(),
            raw_payload: {
              binding: { action: 'apply_discount', resource_id: 'till-1', amount: 5 },
            },
          },
        ],
        total: 1,
      },
    });
    show(<TillApprovalsPage />);
    expect(screen.getByText(/Your role can see these/)).toBeTruthy();
    expect(screen.queryByRole('button', { name: /Approve|Turn down/ })).toBeNull();
  });

  it('finds a request by register and type, prioritizes amount and keeps selection in the URL', () => {
    state.reads.set('entity:ApprovalWorkflow:pos-till-approvals', {
      data: {
        items: ['Omar', 'Mira'].map((cashier, i) => ({
          id: `apr-${i}`,
          created_at: new Date(NOW - (2 - i) * 60_000).toISOString(),
          raw_payload: {
            binding: {
              action: i ? 'cash_out' : 'apply_discount',
              resource_id: `till-${i}`,
              amount: i + 5,
            },
            metadata: { cashier_name: cashier, register_name: `Register ${i}` },
          },
        })),
        total: 2,
      },
    });
    show(<TillApprovalsPage />);
    const requests = screen.getByRole('list', { name: 'Till requests' });
    fireEvent.change(screen.getByRole('combobox', { name: 'Request priority' }), {
      target: { value: 'amount' },
    });
    expect(within(requests).getAllByRole('button')[0]?.textContent).toContain('Mira');
    fireEvent.click(within(requests).getByRole('button', { name: /Omar/ }));
    expect(search()).toContain('record=apr-0');
    fireEvent.change(screen.getByRole('searchbox', { name: 'Search requests' }), {
      target: { value: 'Register 1' },
    });
    expect(within(requests).queryByText('Omar')).toBeNull();
    fireEvent.change(screen.getByRole('combobox', { name: 'Request type' }), {
      target: { value: 'apply_discount' },
    });
    expect(screen.getByText('No matches for “Register 1”')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(screen.getByRole('button', { name: 'Approve' })).toBeTruthy();
  });

  it('does not allow another decision while a saved request remains in the snapshot', async () => {
    state.reads.set('entity:ApprovalWorkflow:pos-till-approvals', {
      data: {
        items: [
          {
            id: 'apr-1',
            created_at: new Date(NOW).toISOString(),
            raw_payload: {
              binding: { action: 'apply_discount', resource_id: 'till-1', amount: 5 },
            },
          },
        ],
        total: 1,
      },
    });
    show(<TillApprovalsPage />);
    await act(async () => fireEvent.click(screen.getByRole('button', { name: 'Approve' })));
    expect(screen.queryByRole('button', { name: 'Approve' })).toBeNull();
    expect(screen.getByText(/Decision saved/)).toBeTruthy();
    expect(state.call).toHaveBeenCalledTimes(1);
  });

  it('keeps each till’s draft and approval amount tied to its selected request', async () => {
    state.reads.set('entity:ApprovalWorkflow:pos-till-approvals', {
      data: {
        items: ['Omar', 'Mira'].map((cashier, i) => ({
          id: `apr-${i}`,
          status: 'pending',
          created_at: new Date(NOW - (i === 0 ? 2 : 1) * 60_000).toISOString(),
          raw_payload: {
            binding: { action: 'apply_discount', resource_id: `till-${i}`, amount: i + 5 },
            metadata: { cashier_name: cashier, register_name: `Register ${i}` },
          },
        })),
        total: 2,
      },
      updatedAt: NOW,
    });
    show(<TillApprovalsPage />);
    const requests = screen.getByRole('list', { name: 'Till requests' });
    fireEvent.click(screen.getByRole('button', { name: 'Turn down…' }));
    fireEvent.change(screen.getByRole('textbox'), { target: { value: 'Check the line items' } });
    fireEvent.click(within(requests).getByRole('button', { name: /Mira/ }));
    expect(screen.queryByRole('textbox')).toBeNull();
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Approve' }));
    });
    expect(state.call).toHaveBeenCalledWith(
      'decidePosRemoteApproval',
      expect.objectContaining({
        id: 'apr-1',
        decision: 'approve',
        approval_resource_id: 'till-1',
        approval_amount: 6,
      }),
    );
    fireEvent.click(within(requests).getByRole('button', { name: /Omar/ }));
    expect(screen.getByDisplayValue('Check the line items')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Cards' }));
    expect(screen.getByDisplayValue('Check the line items')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Review' }));
  });

  it('lists a waiting request with how long it has waited', () => {
    state.reads.set('entity:ApprovalWorkflow:pos-till-approvals', {
      data: {
        items: [
          {
            id: 'apr-1',
            status: 'pending',
            created_at: new Date(NOW - 3 * 60_000).toISOString(),
            raw_payload: {
              binding: {
                action: 'apply_discount',
                resource_id: 'sess-1',
                amount: 12.5,
              },
              metadata: {
                cashier_name: 'Omar',
                register_name: 'Front till',
                rule_title: 'Discounts by hand',
              },
            },
          },
        ],
        total: 1,
      },
      updatedAt: NOW,
    });
    show(<TillApprovalsPage />);
    expect(screen.getByText('A discount needs a manager', { selector: 'p' })).toBeTruthy();
    expect(screen.getByText('Your rule asks for this: Discounts by hand')).toBeTruthy();
    expect(screen.getByText(/1 waiting · the oldest for 3 minutes/)).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Approve' })).toBeTruthy();
  });

  it('keeps focus on Approve while it saves, then lands it, ringed, on the waiting count', async () => {
    state.reads.set('entity:ApprovalWorkflow:pos-till-approvals', {
      data: {
        items: [
          {
            id: 'apr-1',
            status: 'pending',
            created_at: new Date(NOW - 60_000).toISOString(),
            raw_payload: {
              binding: {
                action: 'apply_discount',
                resource_id: 'sess-1',
                amount: 12.5,
              },
              metadata: { cashier_name: 'Omar', register_name: 'Front till' },
            },
          },
        ],
        total: 1,
      },
      updatedAt: NOW,
    });
    let finish: () => void = () => undefined;
    state.call.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          finish = () => resolve(null);
        }),
    );
    show(<TillApprovalsPage />);
    const approve = screen.getByRole('button', { name: 'Approve' });
    approve.focus();
    fireEvent.click(approve);
    expect(state.call).toHaveBeenCalledTimes(1);
    expect(document.activeElement).toBe(approve);
    expect(approve.textContent).toMatch(/Approving/);
    expect(approve.hasAttribute('disabled')).toBe(false);
    expect(approve.getAttribute('aria-disabled')).toBe('true');
    fireEvent.click(approve);
    expect(state.call).toHaveBeenCalledTimes(1);

    await act(async () => {
      finish();
      await Promise.resolve();
    });
    const landed = document.activeElement as HTMLElement;
    expect(landed.textContent).toMatch(/1 waiting/);
    expect(landed.hasAttribute('data-erp-landing')).toBe(true);
  });
});

describe('Customer display', () => {
  beforeEach(() => {
    state.reads.set('entity:Register:pos-active', {
      data: { items: [{ id: 'reg-1', name: 'Front till' }], total: 1 },
    });
  });
  const pick = () => fireEvent.click(screen.getByRole('button', { name: 'Front till' }));

  it('opens the screen for the chosen register in a window of its own', () => {
    const opened = vi.spyOn(window, 'open').mockReturnValue(window);
    show(<CustomerDisplayPage />);
    pick();
    expect(opened.mock.calls[0]?.slice(0, 2)).toEqual([
      '/erp/pos/customer-screen?register=reg-1',
      'customer-display-reg-1',
    ]);
    expect(screen.queryByText('The browser blocked the new window')).toBeNull();
    opened.mockRestore();
  });

  it('says so when the browser blocks the window', () => {
    const opened = vi.spyOn(window, 'open').mockReturnValue(null);
    show(<CustomerDisplayPage />);
    pick();
    expect(screen.getByText('The browser blocked the new window')).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Open in this tab' }).getAttribute('href')).toBe(
      '/erp/pos/customer-screen?register=reg-1',
    );
    opened.mockRestore();
  });

  it('finds a register by its number before opening its display', () => {
    state.reads.set('entity:Register:pos-active', {
      data: {
        items: [
          { id: 'r1', name: 'Front till', register_number: 'A-1' },
          { id: 'r2', name: 'Back till', register_number: 'B-2' },
        ],
        total: 2,
      },
    });
    show(<CustomerDisplayPage />);
    fireEvent.change(screen.getByRole('searchbox', { name: 'Search registers' }), {
      target: { value: 'b-2' },
    });
    expect(screen.queryByRole('button', { name: 'Front till' })).toBeNull();
    expect(screen.getByRole('button', { name: 'Back till' })).toBeTruthy();
  });
});

describe('Sales', () => {
  const SALES = [
    {
      id: 'sale-1',
      sale_number: 'POS-1',
      sale_date: '2026-11-18T10:05:00Z',
      customer_name: 'Lina',
      payment_method: 'cash',
      total: 40,
      status: 'completed',
    },
    {
      id: 'sale-2',
      sale_number: 'POS-2',
      sale_date: '2026-11-18T11:00:00Z',
      payment_method: 'card',
      total: 12,
      status: 'completed',
    },
  ];

  it('applies register and cashier to takings and list, keeping search and status on the list', async () => {
    show(
      <SalesLedgerPage />,
      '/?period=custom&from=2026-11-02&to=2026-11-05&register=reg-1&cashier=emp-1&q=mug&status=refunded&page=2',
    );
    const signal = new AbortController().signal;
    for (const load of state.loaders.values()) await load(signal);
    const scope = {
      sale_date: { $gte: '2026-11-02T00:00:00.000Z', $lt: '2026-11-06T00:00:00.000Z' },
      register_id: 'reg-1',
      cashier_id: 'emp-1',
    };
    expect(listEntities).toHaveBeenCalledWith(
      'Sale',
      expect.objectContaining({
        filter: { ...scope, status: { $in: ['completed', 'partially_refunded'] } },
        page: 1,
      }),
    );
    expect(listEntities).toHaveBeenCalledWith(
      'Sale',
      expect.objectContaining({
        filter: { ...scope, status: 'voided' },
      }),
    );
    expect(listEntities).toHaveBeenCalledWith(
      'Sale',
      expect.objectContaining({
        filter: { ...scope, status: 'refunded' },
        q: 'mug',
        page: 3,
      }),
    );
    expect(vi.mocked(listEntities).mock.calls.filter(([, params]) => params?.q)).toHaveLength(1);
  });

  it('resets paging on staff and date edits and clears staff without losing the date range', () => {
    state.reads.set('entity:Sale:ledger:', { data: { items: SALES, total: 60 } });
    show(<SalesLedgerPage />, '/?period=7d&page=2&status=completed');
    fireEvent.change(screen.getByLabelText('Register'), { target: { value: 'reg-1' } });
    expect(search()).toBe('?period=7d&status=completed&register=reg-1');
    fireEvent.change(screen.getByLabelText('Cashier'), { target: { value: 'emp-1' } });
    fireEvent.click(screen.getByRole('button', { name: 'Custom dates' }));
    fireEvent.change(screen.getByLabelText('From'), { target: { value: '2026-11-02' } });
    fireEvent.change(screen.getByLabelText('Through'), { target: { value: '2026-11-05' } });
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(search()).toBe('?period=custom&from=2026-11-02&to=2026-11-05');
    fireEvent.click(screen.getByRole('button', { name: 'Today' }));
    expect(search()).toBe('?period=today');
  });

  it('prevents invalid ranges from fetching all sales and restores a valid date range', () => {
    show(<SalesLedgerPage />, '/?period=custom&from=2026-11-05&to=2026-11-02&page=3');
    expect(state.loaders.size).toBe(0);
    expect(screen.getByRole('alert').textContent).toContain('Choose two dates');
    fireEvent.change(screen.getByLabelText('Through'), { target: { value: '2026-11-05' } });
    expect(state.loaders.size).toBe(2);
    expect(search()).toBe('?period=custom&from=2026-11-05&to=2026-11-05');
    expect(screen.queryByRole('alert')).toBeNull();
  });

  it('resets a stale empty page and keeps scoped dates and cashiers on the voids link', () => {
    state.reads.set('entity:Sale:ledger:', { data: { items: [], total: 0 } });
    state.reads.set('entity:Sale:ledger-figures:', {
      data: {
        summary: { takings: 0, sales: 0, average: 0, tenders: [] },
        capped: false,
        voided: 1,
      },
    });
    show(<SalesLedgerPage />, '/?period=custom&from=2026-11-05&to=2026-11-05&cashier=emp-1&page=4');
    expect(search()).toBe('?period=custom&from=2026-11-05&to=2026-11-05&cashier=emp-1');
    expect(screen.getByRole('link', { name: /Voided/ }).getAttribute('href')).toBe(
      '/erp/pos/sales?period=custom&from=2026-11-05&to=2026-11-05&cashier=emp-1&status=voided',
    );
  });

  it('lists the sales and opens one from the keyboard', () => {
    state.reads.set('entity:Sale:ledger:', {
      data: { items: SALES, total: 60 },
    });
    show(<SalesLedgerPage />, '/?period=7d');
    expect(screen.getByText('Showing 2 of 60 sales')).toBeTruthy();
    expect(screen.getByText('POS-2')).toBeTruthy();
    fireEvent.keyDown(document.body, { key: 'j' });
    fireEvent.keyDown(document.body, { key: 'Enter' });
    expect(search()).toContain('record=sale-1');
  });

  it('says no matches under a search and clears the search and status', () => {
    state.reads.set('entity:Sale:ledger:', { data: { items: [], total: 0 } });
    show(<SalesLedgerPage />, '/?period=7d&q=zzz&status=voided');
    expect(screen.getByText('No matches for “zzz”')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(search()).toBe('?period=7d');
  });

  it('keeps a takings failure quiet, beside the list', () => {
    state.reads.set('entity:Sale:ledger-figures:', {
      error: 'Figures are down',
    });
    state.reads.set('entity:Sale:ledger:', {
      data: { items: SALES, total: 2 },
    });
    show(<SalesLedgerPage />, '/?period=7d');
    const failure = screen.getByText(/Could not load the takings\. Figures are down/);
    expect(failure.closest('[role="status"]')).toBeTruthy();
    expect(failure.closest('[role="alert"]')).toBeNull();
    expect(screen.getByText('POS-2')).toBeTruthy();
    const spoken = state.announce.mock.calls.filter(
      ([text]) => text === 'Could not load the takings. Figures are down',
    );
    expect(spoken).toEqual([
      ['Could not load the takings. Figures are down', 'polite', { merge: true }],
    ]);
    expect(document.activeElement).toBe(document.body);
  });

  it('keeps the page until a typed search lands, then starts on page one', async () => {
    state.reads.set('entity:Sale:ledger:', {
      data: { items: SALES, total: 60 },
    });
    show(<SalesLedgerPage />, '/?period=7d&page=2');
    fireEvent.change(screen.getByRole('searchbox', { name: 'Search sales' }), {
      target: { value: 'mug' },
    });
    expect(search()).toBe('?period=7d&page=2');
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 350));
    });
    expect(search()).toBe('?period=7d&q=mug');
  });

  it('prints the search term with the filters', () => {
    state.reads.set('entity:Sale:ledger:', {
      data: { items: SALES, total: 2 },
    });
    show(<SalesLedgerPage />, '/?period=7d&q=mug');
    const box = screen.getByRole('searchbox', { name: 'Search sales' });
    expect(box.closest('[data-print="params"]')).toBeTruthy();
    expect(box.closest('[data-print-text]')?.getAttribute('data-print-text')).toBe('Search: “mug”');
  });

  it('keeps the first-run message without filters', () => {
    state.reads.set('entity:Sale:ledger:', { data: { items: [], total: 0 } });
    show(<SalesLedgerPage />);
    expect(screen.getByText('No sales yet today')).toBeTruthy();
  });

  it('shows today’s sales at the time on the company clock, and a dash without one', () => {
    state.reads.set('entity:Sale:ledger:', {
      data: {
        items: [...SALES, { id: 'sale-3', sale_number: 'POS-3', total: 5 }],
        total: 3,
      },
    });
    show(<SalesLedgerPage />);
    const table = screen.getByRole('table', { name: 'Till sales' });
    expect(within(table).getByRole('columnheader', { name: /Time/ })).toBeTruthy();
    expect(within(table).getByText(/10.05/).closest('time')?.getAttribute('dateTime')).toBe(
      '2026-11-18T10:05:00.000Z',
    );
    const undated = within(table).getByText('POS-3').closest('tr');
    expect(undated?.querySelector('time')).toBeNull();
    expect(undated?.textContent).toMatch(/—/);
  });
});

describe('End of day', () => {
  it('filters closed tills by session and steps to the previous company day', () => {
    state.reads.set('entity:CashierSession:pos-eod:', {
      data: {
        rows: [SESSION, { ...SESSION, id: 'sess-2', session_number: 'S-002' }],
        capped: false,
      },
    });
    show(<EndOfDayPage />, '/?day=2026-11-18&q=S-002');
    const table = screen.getByRole('table', { name: 'Tills closed that day' });
    expect(within(table).queryByText('S-001')).toBeNull();
    expect(within(table).getByText('S-002')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Previous day' }));
    expect(search()).toContain('day=2026-11-17');
  });

  it('sums the day’s closed tills', () => {
    state.reads.set('entity:Register:pos-active', {
      data: { items: [], total: 0 },
    });
    state.reads.set('entity:CashierSession:pos-eod:', {
      data: {
        rows: [
          {
            ...SESSION,
            status: 'closed',
            closed_at: '2026-11-18T18:05:00Z',
            total_cash: 200,
            total_card: 50,
            expected_balance: 300,
            closing_balance: 295,
            variance: -5,
          },
          {
            ...SESSION,
            id: 'sess-2',
            session_number: 'S-002',
            status: 'closed',
            closed_at: '2026-11-18T19:00:00Z',
            total_sales: 50,
            expected_balance: 150,
            closing_balance: 150,
            variance: 0,
          },
        ],
        capped: false,
      },
      updatedAt: NOW,
    });
    show(<EndOfDayPage />, '/?day=2026-11-18');
    const table = screen.getByRole('table', { name: 'Tills closed that day' });
    expect(within(table).getByText('S-001')).toBeTruthy();
    const total = within(table).getByRole('rowheader', { name: '2 tills' }).closest('tr');
    expect(total?.textContent).toMatch(/\$300\.00.*\$450\.00.*\$445\.00.*-\$5\.00/);
    expect(
      within(table)
        .getByText(/(6|18).05/)
        .closest('time')
        ?.getAttribute('dateTime'),
    ).toBe('2026-11-18T18:05:00.000Z');
  });

  it('keeps the sales mix when refreshing it fails, with one retry', () => {
    state.reads.set('entity:CashierSession:pos-eod:', {
      data: { rows: [{ id: 's1', session_number: 'S-001' }], capped: false },
    });
    state.reads.set('entity:Sale:pos-eod', {
      data: {
        rows: [{ id: 'sale-1', status: 'completed', payment_method: 'cash', total: 30 }],
        capped: false,
      },
      error: 'Offline',
    });
    show(<EndOfDayPage />, '/?day=2026-11-18');
    expect(screen.getByRole('list', { name: 'Sales by payment method' })).toBeTruthy();
    expect(screen.getByText(/Could not load the latest sales\. Offline/)).toBeTruthy();
    expect(screen.getAllByRole('button', { name: 'Try again' })).toHaveLength(1);
  });

  it('says when a day with no closed till was read', () => {
    state.reads.set('entity:Register:pos-active', {
      data: { items: [], total: 0 },
    });
    state.reads.set('entity:CashierSession:pos-eod:', {
      data: { rows: [], capped: false },
      updatedAt: NOW,
    });
    show(<EndOfDayPage />, '/?day=2026-11-18');
    expect(screen.getByText('No till was closed that day')).toBeTruthy();
    expect(screen.getByTestId('page-actions').textContent).toMatch(/Updated/);
  });
});

describe('Reconciliation history', () => {
  const snapshot = (id: string, variance: number | null, sales: number) => ({
    id,
    snapshot_date: '2026-11-18',
    session_id: `sess-${id}`,
    register_id: 'reg-1',
    total_sales: sales,
    raw_payload:
      variance === null
        ? { session_number: `S-${id}`, drawer_uncounted: true }
        : {
            session_number: `S-${id}`,
            expected_cash: 100,
            closing_balance: 100 + variance,
            variance,
          },
  });

  it('reads an unknown window as 30 days', () => {
    state.reads.set('entity:EndOfDaySnapshot:recon:', {
      data: { rows: [], capped: false, total: 0 },
    });
    show(<ReconciliationPage />, '/?span=14');
    expect(screen.getByRole('button', { name: '30 days' }).getAttribute('aria-pressed')).toBe(
      'true',
    );
  });

  it('searches by session and links to that register’s end of day', () => {
    state.reads.set('entity:EndOfDaySnapshot:recon:', {
      data: { rows: [snapshot('a', -4, 10), snapshot('b', 6, 20)], capped: false, total: 2 },
    });
    show(<ReconciliationPage />, '/?q=S-a&end=2026-11-18');
    const table = screen.getByRole('table', { name: 'Till closes' });
    expect(within(table).getByText('S-a')).toBeTruthy();
    expect(within(table).queryByText('S-b')).toBeNull();
    expect(
      within(table)
        .getByRole('link', { name: /End of day for/ })
        .getAttribute('href'),
    ).toBe('/erp/pos/end-of-day?day=2026-11-18&register=reg-1');
    expect(within(table).getByText('$100.00')).toBeTruthy();
  });

  it('keeps the closes and their figures when a refresh fails', () => {
    state.reads.set('entity:EndOfDaySnapshot:recon:', {
      data: { rows: [snapshot('a', -4, 10)], capped: false, total: 1 },
      error: 'Offline',
    });
    show(<ReconciliationPage />);
    expect(screen.getByText(/Could not load the latest till closes\. Offline/)).toBeTruthy();
    expect(screen.queryByText('Could not load till closes.')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(state.reload).toHaveBeenCalled();
  });

  it('sorts the closes by difference', () => {
    state.reads.set('entity:EndOfDaySnapshot:recon:', {
      data: {
        rows: [snapshot('a', -4, 10), snapshot('b', 6, 20), snapshot('c', 0, 30)],
        capped: false,
        total: 3,
      },
    });
    show(<ReconciliationPage />);
    const table = screen.getByRole('table', { name: 'Till closes' });
    fireEvent.click(within(table).getByRole('button', { name: /Difference/ }));
    expect(search()).toBe('?sort=variance');
    const sessions = within(table)
      .getAllByRole('row')
      .slice(1, 4)
      .map((row) => row.textContent ?? '');
    expect(sessions[0]).toMatch(/S-a/);
    expect(sessions[2]).toMatch(/S-b/);
  });

  it('says no matches when the outcome hides every close, and clears it', () => {
    state.reads.set('entity:EndOfDaySnapshot:recon:', {
      data: { rows: [snapshot('a', 0, 10)], capped: false, total: 1 },
    });
    show(<ReconciliationPage />, '/?outcome=short');
    expect(screen.getByText('No closes with that outcome')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(search()).toBe('');
  });
});

describe('Tips report', () => {
  const tip = (id: string, amount: number, status: string) => ({
    id,
    employee_id: 'emp-1',
    amount,
    currency: 'USD',
    payment_method: 'card',
    tip_date: '2026-11-18',
    status,
    voided: false,
  });

  it.each([
    ['amount', ['A', 'B', 'C', 'D']],
    ['-amount', ['B', 'A', 'D', 'C']],
  ])('groups mixed currencies and sorts amounts within each group for %s', (sort, expected) => {
    const rows = [
      { ...tip('t1', 10, 'paid'), currency: 'EGP', payment_method: 'A' },
      { ...tip('t2', 100, 'paid'), currency: 'EGP', payment_method: 'B' },
      { ...tip('t3', 5, 'paid'), currency: '', payment_method: 'C' },
      { ...tip('t4', 30, 'paid'), payment_method: 'D' },
    ];
    state.reads.set('entity:TipEntry:report:', { data: { rows, capped: false, total: 4 } });
    show(<TipsReportPage />, `/?sort=${sort}`);
    const table = screen.getByRole('table', { name: 'Tip entries' });
    expect(
      [...table.querySelectorAll('tbody tr')].map((row) => row.children[2]?.textContent),
    ).toEqual(expected);
    expect(screen.getByText('Amounts sorted within each currency')).toBeTruthy();
  });

  it('uses a historical company window and drills into an employee without opening the tip', async () => {
    state.reads.set('entity:TipEntry:report:', {
      data: { rows: [tip('t1', 5, 'paid')], capped: false, total: 1 },
    });
    show(<TipsReportPage />, '/?span=7&through=2026-11-18');
    fireEvent.click(screen.getByRole('button', { name: 'Show tips for Ana Ruiz' }));
    expect(search()).toBe('?span=7&through=2026-11-18&employee=emp-1');
    const load = state.loaders.get('entity:TipEntry:report:2026-11-12:2026-11-18:emp-1');
    expect(load).toBeDefined();
    await load?.(new AbortController().signal);
    expect(listEntities).toHaveBeenCalledWith(
      'TipEntry',
      expect.objectContaining({
        filter: {
          employee_id: 'emp-1',
          voided: false,
          tip_date: { $gte: '2026-11-12', $lte: '2026-11-18' },
        },
      }),
    );
  });

  it('filters payment method and currency before displaying totals', () => {
    state.reads.set('entity:TipEntry:report:', {
      data: {
        rows: [
          tip('t1', 5, 'paid'),
          { ...tip('t2', 10, 'unpaid'), payment_method: 'cash' },
          { ...tip('t3', 20, 'unpaid'), payment_method: 'cash', currency: 'EGP' },
        ],
        capped: false,
        total: 3,
      },
    });
    show(<TipsReportPage />);
    fireEvent.change(screen.getByRole('combobox', { name: 'Payment method' }), {
      target: { value: 'cash' },
    });
    fireEvent.change(screen.getByRole('combobox', { name: 'Tip currency' }), {
      target: { value: 'USD' },
    });
    const table = screen.getByRole('table', { name: 'Tip entries' });
    expect(within(table).getByText('$10.00')).toBeTruthy();
    expect(within(table).queryByText('$5.00')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(search()).toBe('');
    expect(within(table).getByText('3 tips')).toBeTruthy();
  });

  it('lists the tips with their total', () => {
    state.reads.set('entity:TipEntry:report:', {
      data: {
        rows: [tip('t1', 5, 'paid'), tip('t2', 7, 'unpaid')],
        capped: false,
        total: 2,
      },
    });
    show(<TipsReportPage />);
    const table = screen.getByRole('table', { name: 'Tip entries' });
    expect(within(table).getByText('2 tips')).toBeTruthy();
    expect(within(table).getByText('$12.00')).toBeTruthy();
  });

  it('keeps the figures when a refresh fails', () => {
    state.reads.set('entity:TipEntry:report:', {
      data: { rows: [tip('t1', 5, 'paid')], capped: false, total: 1 },
      error: 'Offline',
    });
    show(<TipsReportPage />);
    expect(screen.getByText('Tips earned')).toBeTruthy();
    expect(screen.getByText(/Could not load the latest tips\. Offline/)).toBeTruthy();
  });

  it('says no matches when the payout filter hides every tip', () => {
    state.reads.set('entity:TipEntry:report:', {
      data: { rows: [tip('t1', 5, 'paid')], capped: false, total: 1 },
    });
    show(<TipsReportPage />, '/?paid=unpaid');
    expect(screen.getByText('No matches')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(search()).toBe('');
  });
});

describe('Receipt preview', () => {
  it('chooses the active template and compares both languages with print disabled until load', () => {
    state.reads.set('entity:ReceiptTemplate:pos-preview', {
      data: {
        items: [
          { id: 'off', name: 'Old template', is_default: true, is_active: false, paper_size: '80' },
          { id: 'current', name: 'Counter', is_active: true, paper_size: 'A4' },
        ],
        total: 2,
      },
    });
    state.reads.set('pos:template-preview:current:en', { data: '<p>English</p>' });
    state.reads.set('pos:template-preview:current:ar', { data: '<p>Arabic</p>' });
    show(<ReceiptPreviewPage />);
    expect(screen.getByRole('button', { name: /Counter/ }).getAttribute('aria-pressed')).toBe(
      'true',
    );
    const frame = screen.getByTitle('Receipt preview');
    expect(frame.getAttribute('srcdoc')).toContain('English');
    expect(frame.getAttribute('sandbox')).toBe('allow-same-origin allow-modals');
    expect(screen.getByRole('button', { name: 'Test print' })).toHaveProperty('disabled', true);
    fireEvent.click(screen.getByRole('button', { name: 'Compare languages' }));
    expect(screen.getByTitle('Receipt preview in Arabic').getAttribute('srcdoc')).toContain(
      'Arabic',
    );
    fireEvent.change(screen.getByRole('combobox', { name: 'Paper size' }), {
      target: { value: '80' },
    });
    expect(screen.queryByRole('button', { name: /Counter/ })).toBeNull();
    expect(screen.getByRole('button', { name: /Old template/ })).toBeTruthy();
  });

  it('does not print a different template when a bookmarked template is missing', () => {
    state.reads.set('entity:ReceiptTemplate:pos-preview', {
      data: { items: [{ id: 'tpl-1', name: 'Counter' }], total: 1 },
    });
    show(<ReceiptPreviewPage />, '/?template=missing');
    expect(screen.getByText('Template unavailable')).toBeTruthy();
    expect(screen.queryByTitle('Receipt preview')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Choose the default' }));
    expect(screen.getByRole('button', { name: /Counter/ }).getAttribute('aria-pressed')).toBe(
      'true',
    );
  });

  it('lists the templates and previews the default', () => {
    state.reads.set('entity:ReceiptTemplate:pos-preview', {
      data: {
        items: [
          {
            id: 'tpl-1',
            name: 'Counter',
            paper_size: '80',
            is_default: true,
            is_active: true,
          },
        ],
        total: 1,
      },
    });
    state.reads.set('pos:template-preview:tpl-1', { data: '<p>Sample</p>' });
    show(<ReceiptPreviewPage />);
    expect(screen.getByRole('button', { name: /Counter/ }).getAttribute('aria-pressed')).toBe(
      'true',
    );
    expect(screen.getByTitle('Receipt preview')).toBeTruthy();
  });
});

describe('Device pairing', () => {
  it('finds a terminal by register and starts a second pairing on the same register', () => {
    state.reads.set('entity:Register:pos-active', {
      data: {
        items: [
          { id: 'reg-1', name: 'Front till' },
          { id: 'reg-2', name: 'Back till' },
        ],
        total: 2,
      },
    });
    state.reads.set('pos:devices', {
      data: [
        { device_id: 'dev-1', register_id: 'reg-1', label: 'Counter tablet', status: 'active' },
        { device_id: 'dev-2', register_id: 'reg-2', label: 'Kitchen tablet', status: 'active' },
      ],
    });
    show(<DevicesPage />);
    fireEvent.change(screen.getByLabelText('Search terminals'), { target: { value: 'front' } });
    expect(screen.queryByText('Kitchen tablet')).toBeNull();
    fireEvent.change(screen.getByLabelText('Terminal register'), { target: { value: 'reg-2' } });
    expect(screen.getByText('No matching terminals')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filter' }));
    fireEvent.change(screen.getByLabelText('Terminal register'), { target: { value: 'reg-2' } });
    fireEvent.click(screen.getByRole('button', { name: 'Pair another' }));
    const sheet = screen.getByRole('dialog', { name: 'Pair a terminal' });
    expect(within(sheet).getByRole('combobox')).toHaveProperty('value', 'reg-2');
  });

  it('removes the pairing QR and copy action when the server no longer knows the link', async () => {
    state.reads.set('entity:Register:pos-active', {
      data: { items: [{ id: 'reg-1', name: 'Front till' }], total: 1 },
    });
    vi.mocked(erpRequest)
      .mockResolvedValueOnce({
        link_id: 'link-1',
        pairing_token: 'a'.repeat(64),
        expires_in_seconds: 120,
      })
      .mockResolvedValueOnce({ status: 'unknown' });
    show(<DevicesPage />);
    fireEvent.click(screen.getAllByRole('button', { name: 'Pair a terminal' })[0]!);
    fireEvent.click(screen.getByRole('radio', { name: 'QR code' }));
    fireEvent.click(screen.getByRole('button', { name: 'Generate QR code' }));
    expect(await screen.findByRole('img', { name: 'Terminal pairing QR code' })).toBeTruthy();
    expect(await screen.findByText(/This credential is no longer available/)).toBeTruthy();
    expect(screen.queryByRole('img', { name: 'Terminal pairing QR code' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Copy pairing link' })).toBeNull();
    expect(screen.getByRole('button', { name: 'Generate new' })).toBeTruthy();
  });

  it('shares the reusable terminal address without any current workspace or pairing parameters', async () => {
    const share = vi.fn(async () => undefined);
    vi.stubGlobal('navigator', { ...navigator, share });
    window.history.replaceState(null, '', '/erp/pos/devices?tenant=demo#pair=secret');
    try {
      show(<DevicesPage />);
      fireEvent.click(screen.getByRole('button', { name: 'Terminal QR' }));
      expect(screen.getByRole('img', { name: 'POS terminal QR code' })).toBeTruthy();
      const url = `${window.location.origin}/erp/pos/terminal`;
      expect(screen.getByText(url)).toBeTruthy();
      fireEvent.click(screen.getByRole('button', { name: 'Share link' }));
      expect(share).toHaveBeenCalledWith({ title: 'Open POS terminal', url });
    } finally {
      vi.unstubAllGlobals();
      window.history.replaceState(null, '', '/');
    }
  });

  it('lists the paired terminals and opens pairing with n', () => {
    const now = Date.now();
    state.reads.set('pos:devices', {
      data: [
        {
          device_id: 'dev-1',
          register_id: 'reg-1',
          label: 'Counter iPad',
          status: 'active',
          bound_at: now - 86_400_000 * 30,
          last_seen_at: now - 120_000,
        },
      ],
      updatedAt: now,
    });
    state.reads.set('pos:users', { data: [] });
    show(<DevicesPage />);
    const table = screen.getByRole('table', { name: 'Paired terminals' });
    expect(within(table).getByText('Counter iPad')).toBeTruthy();
    expect(within(table).getByText(/2 min/)).toBeTruthy();
    act(() => {
      fireEvent.keyDown(document.body, { key: 'n' });
    });
    expect(screen.getByRole('dialog', { name: 'Pair a terminal' })).toBeTruthy();
  });

  it('keeps focus in the list when an unpaired terminal leaves it', async () => {
    const device = (id: string, label: string) => ({
      device_id: id,
      register_id: 'reg-1',
      label,
      status: 'active',
      bound_at: NOW - 86_400_000,
      last_seen_at: NOW - 60_000,
    });
    state.reads.set('pos:devices', {
      data: [device('dev-1', 'Counter iPad'), device('dev-2', 'Back iPad')],
    });
    state.reads.set('pos:users', { data: [] });
    const view = show(<DevicesPage />);
    const table = screen.getByRole('table', { name: 'Paired terminals' });
    const [first] = within(table).getAllByRole('button', { name: 'Unpair' });
    if (!first) throw new Error('expected an Unpair button');
    first.focus();
    fireEvent.click(first);
    const confirm = screen.getByRole('alertdialog', {
      name: 'Unpair this terminal?',
    });
    fireEvent.click(within(confirm).getByRole('button', { name: 'Unpair' }));
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 0));
    });
    state.reads.set('pos:devices', { data: [device('dev-2', 'Back iPad')] });
    view.rerender(
      <MemoryRouter initialEntries={['/']}>
        <DevicesPage />
        <Where />
      </MemoryRouter>,
    );
    const left = within(screen.getByRole('table', { name: 'Paired terminals' })).getByRole(
      'button',
      { name: 'Unpair' },
    );
    expect(document.activeElement).toBe(left);
  });

  it('keeps the Unpair confirm open when the device list reloads with new row references', () => {
    const dev = (label: string) => ({
      device_id: 'dev-1',
      register_id: 'reg-1',
      label,
      status: 'active',
      bound_at: NOW - 86_400_000,
      last_seen_at: NOW - 60_000,
    });
    state.reads.set('pos:devices', { data: [dev('Counter iPad')] });
    state.reads.set('pos:users', { data: [] });
    const view = show(<DevicesPage />);
    fireEvent.click(screen.getByRole('button', { name: 'Unpair' }));
    expect(screen.getByRole('alertdialog', { name: 'Unpair this terminal?' })).toBeTruthy();
    state.reads.set('pos:devices', { data: [dev('Counter iPad')] });
    view.rerender(
      <MemoryRouter initialEntries={['/']}>
        <DevicesPage />
        <Where />
      </MemoryRouter>,
    );
    expect(screen.getByRole('alertdialog', { name: 'Unpair this terminal?' })).toBeTruthy();
  });
});

describe('Sell', () => {
  it('auto-launches a sole open till and lets cashiers switch via the Till launcher dialog', async () => {
    state.reads.set('entity:CashierSession:pos-open', {
      data: { items: [SESSION], total: 1 },
    });
    show(<SellPage />);
    await waitFor(() => expect(search()).toBe('?till=sess-1'));
    expect(screen.getByRole('region', { name: 'Products' })).toBeTruthy();
    expect(screen.getByRole('region', { name: 'Sale' }).textContent).toMatch(/The cart is empty/);
    const body = screen.getByRole('region', { name: 'Products' }).parentElement!;
    expect(body.firstElementChild?.className).toContain('pos-register__order');
    expect(body.lastElementChild?.className).toContain('pos-register__products');
    expect(screen.getByRole('heading', { level: 1, name: 'Front till' })).toBeTruthy();
    expect(document.documentElement.dataset['posRegister']).toBe('true');
    fireEvent.click(screen.getByRole('button', { name: 'Order 0' }));
    await waitFor(() =>
      expect(document.activeElement).toBe(
        screen.getByRole('region', { name: 'Sale' }).parentElement,
      ),
    );
    fireEvent.click(screen.getByRole('button', { name: 'Products' }));
    await waitFor(() =>
      expect(document.activeElement).toBe(
        screen.getByRole('searchbox', { name: 'Search products' }),
      ),
    );
    fireEvent.click(screen.getByRole('button', { name: 'Leave the register' }));
    expect(search()).toBe('');
    expect(document.documentElement.dataset['posRegister']).toBeUndefined();
    expect(screen.getByRole('dialog', { name: 'Till launcher' })).toBeTruthy();
  });

  it('shows the centered Till launcher dialog when multiple tills are open', () => {
    state.reads.set('entity:CashierSession:pos-open', {
      data: {
        items: [
          SESSION,
          {
            ...SESSION,
            id: 'sess-2',
            register_id: 'reg-2',
            register_name: 'Back till',
            session_number: 'S-002',
          },
        ],
        total: 2,
      },
    });
    show(<SellPage />);
    const dialog = screen.getByRole('dialog', { name: 'Till launcher' });
    expect(dialog).toBeTruthy();
    fireEvent.click(within(dialog).getByRole('button', { name: /Back till/ }));
    expect(search()).toBe('?till=sess-2');
  });

  it('does not put a paired terminal back on the till it just left', () => {
    state.reads.set('entity:CashierSession:pos-open', {
      data: { items: [SESSION], total: 1 },
    });
    show(<SellPage terminalRegisterId="reg-1" />, '/?till=sess-1');
    fireEvent.click(screen.getByRole('button', { name: 'Leave the register' }));
    expect(search()).toBe('');
  });
});

// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import { listEntities } from '@erp-platform/api/client';
import B2bHubPage from './B2bHubPage';

interface Resource {
  data: unknown;
  error: string | null;
  loading: boolean;
  updatedAt?: number | null;
}

const state = vi.hoisted(() => ({
  hub: { data: undefined, error: null, loading: false } as Resource,
  reload: vi.fn(),
  can: (() => true) as (perm: string) => boolean,
  capturedKey: null as string | null,
  capturedLoad: null as ((signal: AbortSignal) => Promise<unknown>) | null,
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null, load: (signal: AbortSignal) => Promise<unknown>) => {
    state.capturedKey = key;
    state.capturedLoad = load;
    return { ...state.hub, errorStatus: null, reload: state.reload };
  },
}));
vi.mock('@erp-platform/api/client', () => ({
  fetchEntitiesById: vi.fn(async () => []),
  listEntities: vi.fn(),
}));
vi.mock('@erp/hooks/useRefLabels', () => ({
  useRefLabels: () =>
    new Map([
      ['cus-1', 'Acme Trading'],
      ['cus-2', 'Blue Harbor'],
    ]),
}));
vi.mock('@erp/hooks/useErpSession', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/hooks/useErpSession')>()),
  useErpCan: () => state.can,
  useErpCurrency: () => 'USD',
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ children, actions }: { children: ReactNode; actions?: ReactNode }) => (
    <main>
      <div data-testid="page-actions">{actions}</div>
      {children}
    </main>
  ),
}));

const CONTRACT = {
  status: 'active',
  currency: 'USD',
  start_date: '2026-01-01',
};

const LOADED = {
  contracts: [
    {
      ...CONTRACT,
      id: 'c-1',
      contract_number: 'B2B-001',
      customer_id: 'cus-1',
      tier_id: 'tier-gold',
      end_date: '2026-11-20',
      contract_value: 1000,
    },
    {
      ...CONTRACT,
      id: 'c-2',
      contract_number: 'B2B-002',
      customer_id: 'cus-2',
      tier_id: 'tier-gold',
      end_date: '2026-12-20',
      contract_value: 500,
    },
    {
      ...CONTRACT,
      id: 'c-3',
      contract_number: 'B2B-003',
      customer_id: 'cus-1',
      tier_id: '',
      end_date: '2027-06-01',
      contract_value: 250,
    },
  ],
  activeTotal: 3,
  drafts: 1,
  tiers: [
    {
      id: 'tier-gold',
      tier_code: 'GOLD',
      name: 'Gold',
      discount_percent: 10,
      min_order_amount: 100,
      status: 'active',
    },
  ],
};

function Where() {
  const location = useLocation();
  return <output data-testid="where">{`${location.pathname}${location.search}`}</output>;
}

function open() {
  return render(
    <MemoryRouter initialEntries={['/erp/b2b']}>
      <B2bHubPage />
      <Where />
    </MemoryRouter>,
  );
}

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'] });
  vi.setSystemTime(new Date(2026, 11, 2, 9, 0));
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
  state.hub = { data: undefined, error: null, loading: false };
  state.reload.mockReset();
  state.can = () => true;
  state.capturedKey = null;
  state.capturedLoad = null;
  vi.mocked(listEntities).mockReset();
});

describe('B2bHubPage', () => {
  it('filters renewals by customer or contract and clears all filters together', () => {
    state.hub = { data: LOADED, error: null, loading: false };
    open();
    const search = screen.getByRole('searchbox', { name: 'Search renewals' });
    fireEvent.change(search, { target: { value: 'blue harbor' } });
    expect(screen.queryByText('Acme Trading')).toBeNull();
    fireEvent.change(search, { target: { value: 'B2B-001' } });
    expect(screen.getByText('Acme Trading')).toBeTruthy();
    fireEvent.change(screen.getByRole('combobox', { name: 'Renewal tier' }), {
      target: { value: 'none' },
    });
    expect(screen.getByText('No matching contracts')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(screen.getByText('Blue Harbor')).toBeTruthy();
  });

  it('shows only contracts already past their end date when requested', () => {
    state.hub = { data: LOADED, error: null, loading: false };
    open();
    fireEvent.click(screen.getByRole('switch', { name: 'Past end date only' }));
    expect(screen.getByText('Acme Trading')).toBeTruthy();
    expect(screen.queryByText('Blue Harbor')).toBeNull();
  });

  it('excludes inactive tiers from the highest discount and labels partial results', () => {
    state.hub = {
      data: {
        ...LOADED,
        activeTotal: 300,
        tiers: [...LOADED.tiers, { id: 'old', discount_percent: 90, status: 'inactive' }],
      },
      error: null,
      loading: false,
    };
    open();
    expect(within(screen.getByLabelText('B2B figures')).getByText(/Up to 10%/)).toBeTruthy();
    expect(screen.getByText('Showing the latest 3 active contracts')).toBeTruthy();
  });

  it('shows the figures, the contracts to renew, and tier pricing once loaded', () => {
    state.hub = { data: LOADED, error: null, loading: false, updatedAt: Date.now() - 120_000 };
    open();
    const figures = screen.getByLabelText('B2B figures');
    expect(within(figures).getByText('Active contracts')).toBeTruthy();
    expect(within(figures).getByText('1 draft')).toBeTruthy();
    const renew = screen.getByRole('list', { name: 'Contracts to renew' });
    expect(within(renew).getAllByRole('link')).toHaveLength(2);
    expect(within(renew).getByText('Acme Trading')).toBeTruthy();
    expect(within(renew).getByText('Blue Harbor')).toBeTruthy();
    const tiers = screen.getByRole('table', { name: 'Tier pricing' });
    expect(within(tiers).getByRole('link', { name: 'Gold' })).toBeTruthy();
    expect(screen.getByTestId('page-actions').textContent).toContain('Updated');
  });

  it('opens a new contract from the header button or the n key', () => {
    state.hub = { data: LOADED, error: null, loading: false };
    open();
    const create = screen.getByRole('link', { name: 'New contract' });
    expect(create.getAttribute('aria-keyshortcuts')).toBe('n');
    fireEvent.keyDown(document.body, { key: 'n' });
    expect(screen.getByTestId('where').textContent).toBe('/erp/b2b/contracts?new=1');
  });

  it('keeps the n shortcut on the header button alone when the empty state offers one too', () => {
    state.hub = {
      data: { contracts: [], activeTotal: 0, drafts: 0, tiers: [] },
      error: null,
      loading: false,
    };
    open();
    expect(screen.getByText('No active contracts')).toBeTruthy();
    expect(screen.getAllByRole('link', { name: 'New contract' })).toHaveLength(2);
    expect(document.querySelectorAll('[aria-keyshortcuts="n"]')).toHaveLength(1);
  });

  it('shows the first contracts to renew and says how many there are', () => {
    const ending = Array.from({ length: 12 }, (_, i) => ({
      ...CONTRACT,
      id: `c-${i}`,
      contract_number: `B2B-1${String(i).padStart(2, '0')}`,
      customer_id: 'cus-1',
      tier_id: '',
      end_date: '2026-12-20',
      contract_value: 100,
    }));
    state.hub = {
      data: { ...LOADED, contracts: ending, activeTotal: ending.length },
      error: null,
      loading: false,
    };
    open();
    const renew = screen.getByRole('list', { name: 'Contracts to renew' });
    expect(within(renew).getAllByRole('link')).toHaveLength(10);
    expect(screen.getByText('Showing 10 of 12 contracts')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Show all 12' }));
    expect(within(renew).getAllByRole('link')).toHaveLength(12);
    expect(screen.getByText('12 contracts')).toBeTruthy();
  });

  it('totals the months in the table layout', () => {
    state.hub = { data: LOADED, error: null, loading: false };
    open();
    fireEvent.click(screen.getByRole('button', { name: 'Table by month' }));
    const table = screen.getByRole('table', { name: 'Active contracts ending per month' });
    expect(within(table).getAllByRole('rowheader')[0]?.textContent).toBe('December 2026');
    const total = within(table).getByRole('rowheader', { name: 'Total' }).closest('tr');
    expect(total).toBeTruthy();
    expect(
      within(total!)
        .getAllByRole('cell')
        .map((cell) => cell.textContent),
    ).toEqual(['2', '$750.00']);
  });

  it('keeps the page under a quiet notice when only a refresh failed', () => {
    state.hub = { data: LOADED, error: 'Network down', loading: false };
    open();
    expect(screen.queryByRole('alert')).toBeNull();
    const notice = screen
      .getAllByRole('status')
      .find((status) => status.textContent?.includes('Could not load B2B contracts.'));
    expect(notice?.textContent).toContain('Network down');
    fireEvent.click(within(notice!).getByRole('button', { name: 'Try again' }));
    expect(state.reload).toHaveBeenCalledOnce();
    expect(screen.getByRole('list', { name: 'Contracts to renew' })).toBeTruthy();
  });

  it('looks further ahead when nothing ends soon and keeps focus on the section', () => {
    state.hub = {
      data: {
        ...LOADED,
        contracts: [
          {
            ...CONTRACT,
            id: 'c-9',
            contract_number: 'B2B-009',
            customer_id: 'cus-2',
            tier_id: 'tier-gold',
            end_date: '2027-04-15',
            contract_value: 900,
          },
        ],
        activeTotal: 1,
      },
      error: null,
      loading: false,
    };
    open();
    expect(screen.getByText('No terms end in the next 90 days')).toBeTruthy();
    const ahead = screen.getByRole('button', { name: 'Look 180 days ahead' });
    ahead.focus();
    fireEvent.click(ahead);
    const renew = screen.getByRole('list', { name: 'Contracts to renew' });
    expect(within(renew).getByText('Blue Harbor')).toBeTruthy();
    expect(document.activeElement?.closest('h2')?.textContent).toContain('Renew next');
  });

  it('shows the inactive tiers again from the empty tier list and keeps focus on the section', () => {
    state.hub = {
      data: { ...LOADED, tiers: [{ ...LOADED.tiers[0], status: 'inactive' }] },
      error: null,
      loading: false,
    };
    open();
    fireEvent.click(screen.getByRole('switch', { name: 'Inactive tiers' }));
    expect(screen.getByText('No active B2B tiers')).toBeTruthy();
    expect(screen.getByText('Turn on inactive tiers to see the rest.')).toBeTruthy();
    const show = screen.getByRole('button', { name: 'Show inactive tiers' });
    show.focus();
    fireEvent.click(show);
    const tiers = screen.getByRole('table', { name: 'Tier pricing' });
    expect(within(tiers).getByRole('link', { name: 'Gold' })).toBeTruthy();
    expect(document.activeElement?.closest('h2')?.textContent).toContain('Tier pricing');
  });

  it('shows the page failure card with a retry when nothing loaded', () => {
    state.hub = { data: undefined, error: 'Network down', loading: false };
    open();
    const alert = screen.getByRole('alert');
    expect(within(alert).getByText('Could not load B2B contracts.')).toBeTruthy();
    fireEvent.click(within(alert).getByRole('button', { name: 'Try again' }));
    expect(state.reload).toHaveBeenCalledOnce();
    expect(screen.queryByRole('region', { name: 'Renew next' })).toBeNull();
  });

  it('skips fetching and hides tier sections without b2btier:view, and falls back on blank row currency', async () => {
    vi.mocked(listEntities).mockResolvedValue({ items: [], total: 0, page: 1, size: 50 });
    state.can = (perm) => perm !== 'b2btier:view';
    state.hub = {
      data: {
        ...LOADED,
        contracts: [{ ...LOADED.contracts[0], currency: '   ' }],
      },
      error: null,
      loading: false,
    };
    open();
    expect(screen.queryByRole('table', { name: 'Tier pricing' })).toBeNull();
    expect(
      within(screen.getByRole('list', { name: 'Contracts to renew' })).getByText('$1,000.00'),
    ).toBeTruthy();
    await state.capturedLoad?.(new AbortController().signal);
    const entitiesLoaded = vi.mocked(listEntities).mock.calls.map(([entity]) => entity);
    expect(entitiesLoaded).not.toContain('B2bTier');
  });
});

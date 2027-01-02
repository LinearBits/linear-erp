// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import { addDays, dayShortLabel, localIsoDay } from '@erp/kit/days';
import { formatDate } from '@erp/kit/format';

const hub = {
  tiers: [
    { id: 'g', name: 'Gold', discount_percent: 10, points_required: 500 },
    { id: 's', name: 'Silver', discount_percent: 5, points_required: 100 },
    { id: 'p', name: 'Platinum', discount_percent: 15, points_required: 2000 },
  ],
  tierCounts: [8, 3, 0],
  active: [],
  endingTotal: 0,
  lateTotal: 0,
  pending: [{ id: 'm1', member_number: 'M-1', name: 'Ada', joined_at: '2026-11-20' }],
  total: 12,
  fresh: 2,
  counts: { active: 11, pending: 1, suspended: 0, inactive: 0 },
};

const read: {
  data: unknown;
  error: string | null;
  lastError: string | null;
  loading: boolean;
} = { data: hub, error: null, lastError: null, loading: false };
const activateRun = vi.hoisted(() => vi.fn((..._args: unknown[]) => Promise.resolve()));
const invalidate = vi.hoisted(() => vi.fn());
const listEntities = vi.hoisted(() => vi.fn());
const loader = vi.hoisted(() => ({
  run: null as ((signal: AbortSignal) => Promise<unknown>) | null,
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: invalidate,
  useErpResource: (key: string | null, load: (signal: AbortSignal) => Promise<unknown>) => {
    if (key === null) return { data: undefined };
    loader.run = load;
    return { ...read, reload: vi.fn(), updatedAt: Date.now() };
  },
}));
vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  listEntities,
}));
vi.mock('@erp/components/entityActions', () => ({ callForRecord: () => activateRun }));
vi.mock('@erp/components/automationAccess', () => ({
  useAutomationAccess: () => ({ rules: false }),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => () => true,
  useErpBootstrap: () => ({ data: { enabledModules: new Set(['memberships', 'loyalty']) } }),
}));
vi.mock('../components/MembershipSaleSheet', () => ({
  MembershipSaleSheet: ({ memberId }: { readonly memberId: string }) => (
    <p>{`sheet ${memberId || 'new'}`}</p>
  ),
}));
vi.mock('@erp/hooks/useRefLabels', () => ({ useRefLabels: () => new Map() }));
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
      {actions}
      {children}
    </section>
  ),
}));

import MembershipsHubPage from './MembershipsHubPage';

afterEach(() => {
  cleanup();
  read.data = hub;
  read.error = null;
  read.lastError = null;
  read.loading = false;
  vi.useRealTimers();
  activateRun.mockClear();
  invalidate.mockClear();
  listEntities.mockReset();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

const hubTree = () => (
  <MemoryRouter>
    <MembershipsHubPage />
  </MemoryRouter>
);

function renderHub() {
  return render(hubTree());
}

const tierNames = () =>
  within(screen.getByRole('list', { name: 'Members per tier' }))
    .getAllByRole('link')
    .map((link) => link.textContent?.match(/^(Gold|Silver|Platinum|No tier)/)?.[1]);

describe('MembershipsHubPage', () => {
  it('loads tiers across pages and counts their members with a grouped read', async () => {
    listEntities.mockImplementation(
      (entity: string, query: { page?: number; groupBy?: string }) => {
        if (entity === 'MembershipTier') {
          return Promise.resolve({
            items: [{ id: query.page === 1 ? 'gold' : 'silver' }],
            total: 2,
            hasMore: query.page === 1,
          });
        }
        if (query.groupBy === 'status')
          return Promise.resolve({ groupCounts: { active: 6, pending: 2 }, total: 8, items: [] });
        if (query.groupBy === 'membership_tier_id')
          return Promise.resolve({ groupCounts: { gold: 5, silver: 3 }, total: 8, items: [] });
        return Promise.resolve({ total: 0, items: [] });
      },
    );
    renderHub();
    const loaded = await loader.run?.(new AbortController().signal);
    expect(loaded).toMatchObject({
      total: 8,
      counts: { active: 6, pending: 2, inactive: 0, suspended: 0 },
      tiers: [{ id: 'gold' }, { id: 'silver' }],
      tierCounts: [5, 3],
    });
    expect(listEntities.mock.calls.filter(([entity]) => entity === 'MembershipTier')).toHaveLength(
      2,
    );
  });

  it('finds queued members by number and filters renewal dates independently', () => {
    read.data = {
      ...hub,
      active: [
        { id: 'm2', name: 'Bo', status: 'active', expires_at: addDays(localIsoDay(), 3) },
        { id: 'm3', name: 'Cy', status: 'active', expires_at: addDays(localIsoDay(), -2) },
      ],
      lateTotal: 1,
      endingTotal: 1,
    };
    renderHub();
    const window = screen.getByRole('combobox', { name: 'Renewal window' });
    fireEvent.change(window, { target: { value: 'expired' } });
    expect(screen.getByRole('button', { name: 'Renew Cy' })).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Renew Bo' })).toBeNull();
    fireEvent.change(window, { target: { value: 'ending' } });
    expect(screen.getByRole('button', { name: 'Renew Bo' })).toBeTruthy();
    const search = screen.getByRole('searchbox', { name: 'Find a member in the queues' });
    fireEvent.change(search, { target: { value: 'm-1' } });
    expect(screen.getByRole('button', { name: 'Activate Ada' })).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Renew Bo' })).toBeNull();
    fireEvent.change(search, { target: { value: 'bo' } });
    expect(screen.getByRole('button', { name: 'Renew Bo' })).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Activate Ada' })).toBeNull();
  });

  it('expands the pending queue without implying that all server rows are loaded', () => {
    read.data = {
      ...hub,
      pending: Array.from({ length: 9 }, (_, index) => ({
        id: String(index),
        name: `Member ${index}`,
      })),
      counts: { ...hub.counts, pending: 15 },
    };
    renderHub();
    expect(screen.queryByRole('button', { name: 'Activate Member 8' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Show all 9 loaded pending members' }));
    expect(screen.getByRole('button', { name: 'Activate Member 8' })).toBeTruthy();
    expect(screen.getByText('Showing 9 of 15 members.')).toBeTruthy();
  });

  it('blocks stale membership actions and repeated activation of an already saved row', async () => {
    read.lastError = 'Offline';
    const { rerender } = renderHub();
    const activate = screen.getByRole('button', { name: 'Activate Ada' });
    expect(activate).toHaveProperty('disabled', true);
    read.lastError = null;
    read.loading = true;
    rerender(hubTree());
    expect(activate).toHaveProperty('disabled', true);
    read.loading = false;
    rerender(hubTree());
    fireEvent.click(activate);
    await waitFor(() => expect(activate).toHaveProperty('disabled', true));
    fireEvent.click(activate);
    expect(activateRun).toHaveBeenCalledTimes(1);
  });

  it('counts who joined this month from the start of the viewer’s own month', async () => {
    listEntities.mockResolvedValue({ items: [], total: 0 });
    renderHub();
    await loader.run?.(new AbortController().signal);
    const now = new Date();
    expect(listEntities).toHaveBeenCalledWith(
      'Member',
      expect.objectContaining({
        filter: {
          created_at: { $gte: new Date(now.getFullYear(), now.getMonth(), 1).toISOString() },
        },
      }),
    );
  });

  it('finds the memberships that end among all active members, not only the newest', async () => {
    const total = 340;
    listEntities.mockImplementation(
      (_entity: string, query: { filter?: object; size?: number }) => {
        const ends = JSON.stringify(query.filter ?? {}).includes('expires_at');
        return Promise.resolve({
          items: ends && query.size !== 1 ? [{ id: 'old', status: 'active' }] : [],
          total: ends ? total : 0,
        });
      },
    );
    renderHub();
    const loaded = await loader.run?.(new AbortController().signal);
    expect(loaded).toMatchObject({
      active: [{ id: 'old' }, { id: 'old' }],
      endingTotal: total,
      lateTotal: total,
    });
    const today = localIsoDay();
    for (const expires_at of [
      { $gte: `${today}T00:00:00Z`, $lt: `${addDays(today, 31)}T00:00:00Z` },
      { $lt: `${today}T00:00:00Z` },
    ]) {
      expect(listEntities).toHaveBeenCalledWith(
        'Member',
        expect.objectContaining({ filter: { status: 'active', expires_at } }),
      );
    }
  });

  it('orders tiers by members or by level, and can leave empty tiers out', () => {
    render(
      <MemoryRouter>
        <MembershipsHubPage />
      </MemoryRouter>,
    );
    expect(tierNames()).toEqual(['Gold', 'Silver', 'Platinum', 'No tier']);

    fireEvent.click(screen.getByRole('button', { name: 'Tier level' }));
    expect(tierNames()).toEqual(['Silver', 'Gold', 'Platinum', 'No tier']);
    fireEvent.click(screen.getByRole('switch', { name: 'Empty tiers' }));
    expect(tierNames()).toEqual(['Silver', 'Gold', 'No tier']);

    expect(screen.getByRole('button', { name: /^Activate/ })).toBeTruthy();
  });

  it('shows the tiers as a table with the points that reach each', () => {
    renderHub();
    fireEvent.click(screen.getByRole('button', { name: 'Table' }));
    const table = screen.getByRole('table', { name: 'Members per tier' });
    const gold = within(table).getByRole('rowheader', { name: 'Gold' }).closest('tr');
    expect(gold?.textContent).toContain('500');
    expect(screen.queryByRole('list', { name: 'Members per tier' })).toBeNull();
  });

  it('says how many pending members the list leaves out', () => {
    read.data = { ...hub, counts: { ...hub.counts, pending: 12 } };
    renderHub();
    const pending = screen.getByRole('region', { name: /^Waiting to start/ });
    expect(within(pending).getByText('Showing 1 of 12 members.')).toBeTruthy();
  });

  it('keeps the figures when a later read fails, noting it quietly without taking focus', () => {
    read.error = 'The server is away.';
    read.lastError = 'The server is away.';
    renderHub();
    expect(screen.queryByRole('alert')).toBeNull();
    const status = screen
      .getByText('Could not load memberships. The server is away.')
      .closest('[role="status"]');
    expect(status).toBeTruthy();
    expect(status?.contains(document.activeElement)).toBe(false);
    expect(within(status as HTMLElement).getByRole('button', { name: 'Try again' })).toBeTruthy();
    expect(screen.getByLabelText('Membership figures')).toBeTruthy();
  });

  it('keeps the quiet failure and its focused retry while the retry runs', () => {
    read.error = 'The server is away.';
    read.lastError = 'The server is away.';
    const { rerender } = renderHub();
    const retry = screen.getByRole('button', { name: 'Try again' });
    act(() => retry.focus());

    read.error = null;
    read.loading = true;
    rerender(hubTree());
    expect(screen.getByRole('button', { name: 'Try again' })).toBe(retry);
    expect(document.activeElement).toBe(retry);

    read.lastError = null;
    read.loading = false;
    rerender(hubTree());
    expect(screen.queryByRole('button', { name: 'Try again' })).toBeNull();
  });

  it('offers a retry instead of empty panels when nothing could be read', () => {
    read.data = undefined;
    read.error = 'The server is away.';
    read.lastError = 'The server is away.';
    renderHub();
    expect(screen.getByRole('alert').textContent).toContain('Could not load memberships');
    expect(screen.queryByText('No tiers yet')).toBeNull();
    expect(screen.queryByText('No memberships end soon')).toBeNull();
  });

  it('adds every member under the tier table', () => {
    renderHub();
    fireEvent.click(screen.getByRole('button', { name: 'Table' }));
    const table = screen.getByRole('table', { name: 'Members per tier' });
    const footer = within(table).getByRole('rowheader', { name: 'All members' }).closest('tr');
    expect(footer?.textContent).toContain('12');
  });

  it('dates memberships by their calendar day, with the full date on hover', () => {
    read.data = {
      ...hub,
      lateTotal: 1,
      active: [{ id: 'm9', name: 'Bo', status: 'active', expires_at: '2020-01-04T23:30:00Z' }],
    };
    renderHub();
    const ending = screen.getByRole('region', { name: /^Ending in the next/ });
    const ended = within(ending).getByText(/^ended/);
    const time = ended.querySelector('time');
    expect(time?.getAttribute('dateTime')).toBe('2020-01-04');
    expect(time?.getAttribute('title')).toContain('2020');
  });

  it('names the year of a member date only outside the current year', () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date('2026-12-01T12:00:00'));
    read.data = {
      ...hub,
      active: [
        { id: 'm7', name: 'Cy', status: 'active', expires_at: '2026-12-04' },
        { id: 'm8', name: 'Di', status: 'active', expires_at: '2025-11-30T10:00:00Z' },
      ],
    };
    renderHub();
    const ending = screen.getByRole('region', { name: /^Ending in the next/ });
    const ends = within(ending).getByText(/^ends/).querySelector('time');
    expect(ends?.textContent).toBe(dayShortLabel('2026-12-04'));
    expect(ends?.getAttribute('title')).toContain('2026');
    const ended = within(ending)
      .getByText(/^ended/)
      .querySelector('time');
    expect(ended?.textContent).toBe(formatDate('2025-11-30'));
    const pending = screen.getByRole('region', { name: /^Waiting to start/ });
    const joined = within(pending)
      .getByText(/^joined/)
      .querySelector('time');
    expect(joined?.textContent).toBe(dayShortLabel('2026-11-20'));
  });

  it('offers a new member and says when the figures were read', () => {
    renderHub();
    const create = screen.getByRole('link', { name: 'New member' });
    expect(create.getAttribute('aria-keyshortcuts')).toBe('n');
    expect(create.getAttribute('href')).toMatch(/members\?new=1$/);
    expect(screen.getByText(/^Updated/)).toBeTruthy();
  });

  it('moves focus to the next pending member after an activation, then to the empty list', async () => {
    const bo = { id: 'm2', member_number: 'M-2', name: 'Bo', joined_at: '2026-11-21' };
    read.data = { ...hub, pending: [hub.pending[0], bo], counts: { ...hub.counts, pending: 2 } };
    const { rerender } = renderHub();
    const pending = () => screen.getByRole('list', { name: 'Pending members' });
    const first = within(pending()).getAllByRole('button', { name: /^Activate/ })[0]!;
    act(() => first.focus());
    fireEvent.click(first);
    await waitFor(() => expect(invalidate).toHaveBeenCalledTimes(1));
    expect(document.activeElement).toBe(first);

    read.data = { ...hub, pending: [bo], counts: { ...hub.counts, pending: 1 } };
    rerender(hubTree());
    expect(document.activeElement).toBe(within(pending()).getByRole('link', { name: /Bo/ }));
    const second = within(pending()).getByRole('button', { name: /^Activate/ });
    act(() => second.focus());
    fireEvent.click(second);
    await waitFor(() => expect(invalidate).toHaveBeenCalledTimes(2));

    read.data = { ...hub, pending: [], counts: { ...hub.counts, pending: 0 } };
    rerender(hubTree());
    const waiting = screen.getByRole('region', { name: /^Waiting to start/ });
    expect(within(waiting).getByText('Nobody is waiting to start.')).toBeTruthy();
    expect(waiting.contains(document.activeElement)).toBe(true);
    expect(document.activeElement?.hasAttribute('data-erp-landing')).toBe(true);
  });

  it('keeps focus on Activate when an activation fails', async () => {
    activateRun.mockRejectedValueOnce(new Error('The server is away.'));
    renderHub();
    const activateButton = screen.getByRole('button', { name: /^Activate/ });
    act(() => activateButton.focus());
    fireEvent.click(activateButton);
    expect(activateButton.getAttribute('aria-busy')).toBe('true');
    expect(document.activeElement).toBe(activateButton);
    await waitFor(() => expect(activateButton.getAttribute('aria-busy')).toBeNull());
    expect(document.activeElement).toBe(activateButton);
    expect(invalidate).not.toHaveBeenCalled();
  });
});

describe('MembershipsHubPage money', () => {
  it('opens the sale from the page and the renewal from a member about to end', () => {
    read.data = {
      ...hub,
      active: [
        {
          id: 'm2',
          member_number: 'M-2',
          name: 'Bo',
          status: 'active',
          expires_at: addDays(localIsoDay(), 3),
        },
      ],
    };
    renderHub();
    fireEvent.click(screen.getByRole('button', { name: 'Renew Bo' }));
    expect(screen.getByText('sheet m2')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Sell a membership' }));
    expect(screen.getByText('sheet new')).toBeTruthy();
  });
});

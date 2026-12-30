// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';

const failing = new Set<string>();
const stale = new Set<string>();
const EMPTY: Record<string, unknown> = {
  'entity:LoyaltyLedger:hub': { rows: [], capped: false },
  'entity:LoyaltyAccount:hub': {
    sample: [],
    leaders: [],
    tiers: [],
    outstanding: 0,
    total: 0,
    active: 0,
  },
  'entity:LoyaltyProgram:hub': { items: [], total: 0 },
  'entity:MembershipTier:loyalty-ladder': { items: [], total: 0 },
};
let answers: Record<string, unknown> = { ...EMPTY };

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    const name = Object.keys(answers).find((prefix) => key?.startsWith(prefix));
    const failed = name !== undefined && failing.has(name);
    return {
      data: name && !failed ? answers[name] : undefined,
      error: failed || (name && stale.has(name)) ? 'Offline' : null,
      errorStatus: null,
      lastError: failed || (name && stale.has(name)) ? 'Offline' : null,
      loading: false,
      reload: vi.fn(),
      updatedAt: failed ? null : Date.now() - 180_000,
    };
  },
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpBootstrap: () => ({ data: { enabledModules: new Set(['loyalty', 'memberships']) } }),
  useErpCan: () => () => true,
  useErpCurrency: () => 'USD',
}));
vi.mock('@erp/hooks/useRefLabels', () => ({ useRefLabels: () => new Map() }));
vi.mock('@erp/components/RefPicker', () => ({
  RefPicker: ({ label, value }: { readonly label: string; readonly value: string }) => (
    <input aria-label={label} value={value} readOnly />
  ),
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
      {actions}
      {children}
    </section>
  ),
}));

import LoyaltyHubPage from './LoyaltyHubPage';

afterEach(() => {
  cleanup();
  failing.clear();
  stale.clear();
  answers = { ...EMPTY };
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

function Search() {
  return <output data-testid="search">{useLocation().search}</output>;
}

function renderHub(at = '/') {
  render(
    <MemoryRouter initialEntries={[at]}>
      <LoyaltyHubPage />
      <Search />
    </MemoryRouter>,
  );
}

const retries = (text: string) =>
  [...screen.queryAllByRole('alert'), ...screen.queryAllByRole('status')]
    .filter((node) => node.textContent?.includes(text))
    .flatMap((node) => within(node).queryAllByRole('button', { name: 'Try again' }));

const containing = (role: 'alert' | 'status', text: string) =>
  screen.queryAllByRole(role).filter((node) => node.textContent?.includes(text));

describe('LoyaltyHubPage', () => {
  it('hides both simulator shortcuts without the sales module', () => {
    renderHub();
    expect(screen.queryByRole('button', { name: /simulator/i })).toBeNull();
  });

  it('shows the loaded hub with when its figures were read', () => {
    answers['entity:LoyaltyAccount:hub'] = {
      sample: [],
      leaders: [
        { id: 'a1', customer_id: 'c1', tier: 'Gold', total_points: 900, total_earned: 1200 },
        { id: 'a2', customer_id: 'c2', tier: 'Silver', total_points: 300, total_earned: 400 },
      ],
      tiers: [
        { tier: 'Gold', count: 40 },
        { tier: 'Silver', count: 460 },
      ],
      outstanding: 123_456,
      total: 500,
      active: 480,
    };
    answers['entity:LoyaltyLedger:hub'] = {
      rows: [
        {
          id: 'l1',
          customer_id: 'c1',
          transaction_type: 'EARN',
          points: 50,
          reference_type: 'sale',
          created_at: new Date(Date.now() - 3_600_000).toISOString(),
        },
      ],
      capped: false,
    };
    renderHub();
    expect(screen.getByRole('list', { name: 'Members by points balance' }).textContent).toContain(
      '900 pts',
    );
    expect(screen.getByRole('list', { name: 'Members per tier' }).textContent).toContain('460');
    expect(screen.getByText('123,456')).toBeTruthy();
    const activity = screen.getByRole('list', { name: 'Latest ledger entries' });
    expect(activity.textContent).toContain('+50');
    expect(activity.querySelector('time')?.getAttribute('title')).toBeTruthy();
    expect(screen.getByText(/Updated/)).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Refresh' })).toBeTruthy();
  });

  it('keeps every panel when refreshes fail, and says each once with a retry', () => {
    answers['entity:LoyaltyAccount:hub'] = {
      sample: [],
      leaders: [{ id: 'a1', customer_id: 'c1', tier: 'Gold', total_points: 900 }],
      tiers: [{ tier: 'Gold', count: 40 }],
      outstanding: 900,
      total: 40,
      active: 40,
    };
    stale.add('entity:LoyaltyAccount:hub');
    stale.add('entity:LoyaltyLedger:hub');
    renderHub();
    expect(screen.getByRole('list', { name: 'Members by points balance' }).textContent).toContain(
      '900 pts',
    );
    expect(screen.getByRole('list', { name: 'Members per tier' }).textContent).toContain('40');
    expect(screen.queryAllByRole('alert')).toHaveLength(0);
    expect(screen.getAllByText(/^Could not load the latest .* Offline$/)).toHaveLength(2);
    expect(screen.getAllByRole('button', { name: 'Try again' })).toHaveLength(2);
  });

  it('raises a failed accounts read once and keeps the other panels quiet', () => {
    failing.add('entity:LoyaltyAccount:hub');
    renderHub();
    expect(containing('alert', 'Could not load loyalty accounts.')).toHaveLength(1);
    expect(containing('status', 'Could not load loyalty accounts.')).toHaveLength(2);
    expect(retries('Could not load loyalty accounts.')).toHaveLength(1);
  });

  it('raises a failed ledger read in the trend panel and keeps the others quiet', () => {
    failing.add('entity:LoyaltyLedger:hub');
    renderHub();
    expect(containing('alert', 'Could not load the points ledger.')).toHaveLength(1);
    expect(containing('status', 'Could not load the points ledger.')).toHaveLength(2);
    expect(retries('Could not load the points ledger.')).toHaveLength(1);
  });

  it('shows when the figures were read only once every read has landed', () => {
    failing.add('entity:MembershipTier:loyalty-ladder');
    renderHub();
    expect(screen.queryByText(/Updated/)).toBeNull();
    expect(screen.getByRole('button', { name: 'Refresh' })).toBeTruthy();
  });

  it('opens the adjust sheet from a link and drops the link’s customer on close', () => {
    renderHub('/?adjust=c9&from=profile');
    const sheet = screen.getByRole('dialog', { name: 'Adjust points' });
    expect(
      (within(sheet).getByRole('textbox', { name: 'Customer' }) as HTMLInputElement).value,
    ).toBe('c9');
    fireEvent.click(within(sheet).getByRole('button', { name: 'Cancel' }));
    expect(screen.getByTestId('search').textContent).toBe('?from=profile');
  });

  it('prices outstanding points by the program’s value, and says when they have none', () => {
    answers['entity:LoyaltyAccount:hub'] = {
      sample: [],
      leaders: [{ id: 'a1', customer_id: 'c1', total_points: 1200, status: 'active' }],
      tiers: [{ tier: 'No tier', count: 1 }],
      outstanding: 1200,
      total: 1,
      active: 1,
    };
    answers['entity:LoyaltyProgram:hub'] = {
      items: [{ id: 'p1', name: 'Rewards', points_per_unit: 1, redemption_rate: 0.02 }],
      total: 1,
      pointValue: 0.02,
    };
    renderHub();
    expect(screen.getByText(/≈ \$24\.00 owed/)).toBeTruthy();
    expect(screen.getByText(/a point is worth \$0\.02/)).toBeTruthy();
    cleanup();

    answers['entity:LoyaltyProgram:hub'] = {
      items: [{ id: 'p1', name: 'Rewards', points_per_unit: 1, redemption_rate: 0 }],
      total: 1,
      pointValue: 0,
    };
    renderHub();
    expect(screen.queryByText(/owed/)).toBeNull();
    expect(
      screen.getByText('No active program gives points a value, so they can’t be redeemed.'),
    ).toBeTruthy();
    expect(screen.getByText(/points have no value, so they can’t be redeemed/)).toBeTruthy();
    expect(screen.queryByText(/% back/)).toBeNull();
  });

  it('shows a failed programs or tiers read as a card in its own panel', () => {
    failing.add('entity:LoyaltyProgram:hub');
    failing.add('entity:MembershipTier:loyalty-ladder');
    renderHub();
    expect(containing('alert', 'Could not load programs.')).toHaveLength(1);
    expect(containing('alert', 'Could not load tiers.')).toHaveLength(1);
  });
});

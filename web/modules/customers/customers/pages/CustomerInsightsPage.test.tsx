// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import type { CustomerInsights, CustomerScore } from '../lib/insights';

const score = (patch: Partial<CustomerScore>): CustomerScore => ({
  customer_id: 'c1',
  name: 'Amira Hassan',
  email: 'amira@example.com',
  phone: '',
  orders: 12,
  spent: 6000,
  average_order: 500,
  first_order: '2025-12-20',
  last_order: '2026-11-25',
  recency_days: 6,
  recency: 5,
  frequency: 5,
  monetary: 5,
  segment: 'champions',
  usual_gap_days: 30.91,
  expected_next: '2026-12-26',
  overdue_ratio: 0.19,
  churn_risk: 'low',
  ...patch,
});

const insights: CustomerInsights = {
  as_of: '2026-12-01',
  days: 365,
  truncated: false,
  summary: {
    customers: 5,
    repeat: 3,
    spent: 10090,
    repeat_rate: 60,
    average_order: 403.6,
    top_fifth_share: 59.46,
    typical_gap_days: 35.8,
    at_risk_spent: 3040,
    at_risk_customers: 2,
    segments: [
      { segment: 'champions', customers: 1, spent: 6000, share: 59.46 },
      { segment: 'at_risk', customers: 1, spent: 3000, share: 29.73 },
      { segment: 'lost', customers: 1, spent: 40, share: 0.4 },
    ],
  },
  best: [score({})],
  win_back: [
    score({
      customer_id: 'c2',
      name: 'Basil Nour',
      email: '',
      phone: '+201000000002',
      orders: 6,
      spent: 3000,
      segment: 'at_risk',
      recency_days: 124,
      usual_gap_days: 35.8,
      overdue_ratio: 3.46,
      churn_risk: 'high',
    }),
    score({
      customer_id: 'c3',
      name: '',
      email: '',
      orders: 1,
      spent: 40,
      segment: 'lost',
      recency_days: 330,
      overdue_ratio: 9.2,
      churn_risk: 'high',
    }),
  ],
};

const state = vi.hoisted(() => ({
  insights: null as unknown,
  error: null as string | null,
  keys: [] as (string | null)[],
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    state.keys.push(key);
    return {
      data: state.insights,
      loading: false,
      error: state.error,
      lastError: state.error,
      reload: vi.fn(),
    };
  },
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

import CustomerInsightsPage from './CustomerInsightsPage';

const show = () =>
  render(
    <MemoryRouter>
      <CustomerInsightsPage />
    </MemoryRouter>,
  );

beforeEach(() => {
  state.insights = insights;
  state.error = null;
  state.keys.length = 0;
});

afterEach(() => {
  cleanup();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

describe('CustomerInsightsPage', () => {
  it('sums the base up: who bought, who came back, and what is in doubt', () => {
    show();
    expect(screen.getByText('Customers who bought')).toBeTruthy();
    expect(screen.getByText('$10,090.00 spent, $403.60 an order')).toBeTruthy();
    expect(screen.getByText('3 bought again, typically every 36 days')).toBeTruthy();
    expect(screen.getByText('The best fifth brings more than half')).toBeTruthy();
    expect(screen.getByText('$3,040.00')).toBeTruthy();
    expect(screen.getByText('2 customers are late by their own rhythm')).toBeTruthy();
  });

  it('lists who to win back, the most valuable first, with how late they are', () => {
    show();
    const winBack = screen.getByRole('table', { name: 'Customers to win back' });
    const rows = within(winBack).getAllByRole('row');
    expect(rows).toHaveLength(3);
    expect(
      within(rows[1] as HTMLElement)
        .getByRole('link', { name: 'Basil Nour' })
        .getAttribute('href'),
    ).toBe('/erp/customers/profile?id=c2');
    expect(within(rows[1] as HTMLElement).getByText('124 days ago')).toBeTruthy();
    expect(within(rows[1] as HTMLElement).getByText('Buys every 36 days')).toBeTruthy();
    expect(within(rows[1] as HTMLElement).getByText('3.5× their usual gap')).toBeTruthy();
    expect(within(rows[1] as HTMLElement).getByText('+201000000002')).toBeTruthy();
    // A customer deleted since still shows, without a name.
    expect(within(rows[2] as HTMLElement).getByText('Unnamed customer')).toBeTruthy();
  });

  it('shows each segment with its share, and the best customers', () => {
    show();
    const segments = screen.getByRole('table', { name: 'Customer segments' });
    expect(within(segments).getByText('Champions')).toBeTruthy();
    expect(within(segments).getByText('59.5%')).toBeTruthy();
    expect(within(segments).getByText('Used to buy often or a lot, and has stopped.')).toBeTruthy();

    const best = screen.getByRole('table', { name: 'Best customers' });
    expect(within(best).getByRole('link', { name: 'Amira Hassan' })).toBeTruthy();
    expect(within(best).getByText('amira@example.com')).toBeTruthy();
    expect(within(best).getByText('$500.00')).toBeTruthy();
  });

  it('prioritizes overdue purchases and limits both lists to reachable customers', () => {
    show();
    const winBack = screen.getByRole('table', { name: 'Customers to win back' });
    fireEvent.click(screen.getByRole('button', { name: 'Most overdue' }));
    expect(within(winBack).getAllByRole('row')[1]?.textContent).toContain('Unnamed customer');
    expect(within(winBack).getAllByText(/Expected /)).toHaveLength(2);
    fireEvent.click(screen.getByRole('button', { name: 'Has phone' }));
    expect(screen.getByText('Win back 1 of 2 · Best customers 0 of 1')).toBeTruthy();
    expect(screen.getByRole('link', { name: '+201000000002' }).getAttribute('href')).toBe(
      'tel:+201000000002',
    );
    fireEvent.click(screen.getByRole('button', { name: 'Has email' }));
    expect(screen.getByRole('link', { name: 'amira@example.com' }).getAttribute('href')).toBe(
      'mailto:amira@example.com',
    );
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(screen.getByText('Win back 2 of 2 · Best customers 1 of 1')).toBeTruthy();
    expect(new Set(state.keys).size).toBe(1);
  });

  it('narrows only the two ranked lists and keeps segment totals for the entire window', () => {
    show();
    const input = screen.getByRole('searchbox', { name: 'Search customer lists' });
    fireEvent.change(input, { target: { value: 'Básil +2010' } });
    expect(screen.getByText('Win back 1 of 2 · Best customers 0 of 1')).toBeTruthy();
    expect(screen.getByText('Basil Nour')).toBeTruthy();
    expect(screen.queryByText('Unnamed customer')).toBeNull();
    expect(screen.queryByText('Amira Hassan')).toBeNull();
    expect(screen.getByText('Try a different name, phone, email or segment.')).toBeTruthy();
    expect(screen.getByRole('table', { name: 'Customer segments' })).toBeTruthy();
    expect(screen.getByText('$10,090.00 spent, $403.60 an order')).toBeTruthy();
    fireEvent.change(input, { target: { value: 'example.com hassan' } });
    expect(screen.getByText('Amira Hassan')).toBeTruthy();
    expect(screen.queryByText('Basil Nour')).toBeNull();
    expect(new Set(state.keys).size).toBe(1);
  });

  it('flags stale results without dropping the last successful customer lists', () => {
    state.error = 'Refresh failed';
    show();
    expect(screen.getByText(/Could not load the latest customer insights/)).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Try again' })).toBeTruthy();
    expect(screen.getByText('Basil Nour')).toBeTruthy();
    expect(screen.queryByRole('alert')).toBeNull();
  });

  it('re-reads the base over another window', () => {
    show();
    expect(state.keys).toContain('entity:Customer:insights:365');
    fireEvent.click(screen.getByRole('button', { name: '90 days' }));
    expect(state.keys).toContain('entity:Customer:insights:90');
  });

  it('reads calmly for an empty window and offers a retry on failure', () => {
    state.insights = {
      ...insights,
      truncated: true,
      best: [],
      win_back: [],
      summary: {
        ...insights.summary,
        customers: 0,
        repeat: 0,
        spent: 0,
        repeat_rate: 0,
        top_fifth_share: 0,
        typical_gap_days: 0,
        at_risk_spent: 0,
        at_risk_customers: 0,
        segments: [],
      },
    };
    const first = show();
    expect(screen.getByText('Nobody has bought twice yet')).toBeTruthy();
    expect(screen.getByText('Everyone is buying on rhythm')).toBeTruthy();
    expect(screen.getByText('Nobody to win back')).toBeTruthy();
    expect(screen.getByText(/the smallest spenders were left out/)).toBeTruthy();
    first.unmount();

    state.insights = null;
    state.error = 'customer insights need the sales module';
    show();
    expect(screen.getByText('Could not load customer insights')).toBeTruthy();
    expect(screen.queryByRole('table')).toBeNull();
  });
});

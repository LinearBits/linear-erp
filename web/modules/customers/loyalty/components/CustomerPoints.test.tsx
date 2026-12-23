/** @vitest-environment happy-dom */
import type { ReactElement } from 'react';
import { cleanup, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';

const api = vi.hoisted(() => ({
  points: { data: undefined, error: null, reload: vi.fn() } as Record<string, unknown>,
  ledger: { data: undefined, error: null, loading: false, reload: vi.fn() } as Record<
    string,
    unknown
  >,
}));
vi.mock('../lib/loyaltyApi', () => ({
  CUSTOMER_LEDGER_PAGE: 15,
  useCustomerPoints: () => api.points,
  useCustomerLedger: () => api.ledger,
}));

import loyalty from '../module';
import CustomerPointsHistory from './CustomerPointsHistory';
import CustomerPointsPanel from './CustomerPointsPanel';

const props = {
  entity: 'Customer',
  recordId: 'c1',
  record: { id: 'c1' },
  onChanged: vi.fn(),
};
const show = (body: ReactElement) => render(<MemoryRouter>{body}</MemoryRouter>);

afterEach(cleanup);

describe('loyalty on the customer page', () => {
  it('adds a panel, a tab and an action to customers, each behind its own permission', () => {
    expect(
      loyalty.recordExtensions?.map(({ slot, entity, permission }) => [slot, entity, permission]),
    ).toEqual([
      ['panel', 'Customer', 'loyalty_accounts:view'],
      ['tab', 'Customer', 'loyalty_ledgers:view'],
      ['action', 'Customer', 'loyalty:edit'],
    ]);
  });

  it('shows what they hold', () => {
    api.points = {
      data: {
        balance: 120,
        earned: 300,
        redeemed: 180,
        tier: 'Gold',
        status: 'active',
        joinedAt: '',
      },
      error: null,
      reload: vi.fn(),
    };
    show(<CustomerPointsPanel {...props} />);
    expect(screen.getByText('120 points')).toBeTruthy();
    expect(screen.getByText('Gold')).toBeTruthy();
  });

  it('says when they have no account, and when it could not be read', () => {
    api.points = { data: null, error: null, reload: vi.fn() };
    show(<CustomerPointsPanel {...props} />);
    expect(screen.getByText('Not enrolled')).toBeTruthy();
    cleanup();
    const reload = vi.fn();
    api.points = { data: undefined, error: 'No connection', reload };
    show(<CustomerPointsPanel {...props} />);
    screen.getByRole('button', { name: /again|retry/i }).click();
    expect(reload).toHaveBeenCalledOnce();
  });

  it('lists every entry with its reason, direction and balance', () => {
    api.ledger = {
      data: {
        items: [
          {
            id: 'l2',
            transaction_type: 'VOID',
            reference_type: 'CORRECTION',
            points: -20,
            balance_after: 80,
            created_at: '2026-12-02T10:00:00Z',
          },
          {
            id: 'l1',
            transaction_type: 'EARN',
            reference_type: 'WELCOME',
            points: 100,
            balance_after: 100,
            created_at: '2026-12-01T10:00:00Z',
          },
        ],
        total: 2,
      },
      error: null,
      loading: false,
      reload: vi.fn(),
    };
    show(<CustomerPointsHistory {...props} />);
    const table = screen.getByRole('table', { name: 'Points history' });
    expect(within(table).getByText('Welcome points')).toBeTruthy();
    expect(within(table).getByText('+100')).toBeTruthy();
    expect(within(table).getByText('Taken back')).toBeTruthy();
    expect(within(table).getByText('−20')).toBeTruthy();
  });
});

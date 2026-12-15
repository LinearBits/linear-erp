// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { ErpRecord } from '@erp/kit/entity';

const mocks = vi.hoisted(() => ({ update: vi.fn(async () => ({})) }));

vi.mock('@erp-platform/api/client', () => ({ updateEntity: mocks.update }));
vi.mock('@erp-platform/api/useErpResource', () => ({ invalidateErpResources: vi.fn() }));
vi.mock('@erp/hooks/useErpSession', () => ({ useErpCan: () => () => true }));
vi.mock('@erp/hooks/useRefLabels', () => ({
  useRefLabels: () => new Map([['c1', 'Ana Silva']]),
}));

import { TierLadderPanel } from './TierLadderPanel';

const TIERS: readonly ErpRecord[] = [
  { id: 't1', name: 'Silver', points_required: 100 },
  { id: 't2', name: 'Gold', points_required: 500 },
];
const READY = { loading: false, error: null, onRetry: () => undefined };

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

function ladder(accounts: readonly ErpRecord[]) {
  return (
    <MemoryRouter>
      <TierLadderPanel accounts={accounts} accountsState={READY} tiers={TIERS} tiersState={READY} />
    </MemoryRouter>
  );
}

describe('TierLadderPanel', () => {
  it('reads a promotion as from and to, and keeps focus on the ladder once the member moves', async () => {
    const due = {
      id: 'a1',
      customer_id: 'c1',
      tier: 'Silver',
      total_earned: 800,
      status: 'active',
    };
    const view = render(ladder([due]));
    expect(screen.getByText('Earned a higher tier')).toBeTruthy();
    expect(screen.getByText(/to/, { selector: '.sr-only' })).toBeTruthy();

    const move = screen.getByRole('button', { name: 'Move up' });
    move.focus();
    await act(async () => {
      fireEvent.click(move);
    });
    expect(mocks.update).toHaveBeenCalledWith('LoyaltyAccount', 'a1', {
      tier: 'Gold',
      tier_id: 't2',
    });
    view.rerender(ladder([{ ...due, tier: 'Gold' }]));
    expect(screen.queryByRole('button', { name: 'Move up' })).toBeNull();
    expect(document.activeElement).toBe(screen.getByRole('list', { name: 'Accounts per tier' }));
  });

  it('moves focus to the next member’s Move up once the promoted one leaves the list', async () => {
    const first = {
      id: 'a1',
      customer_id: 'c1',
      tier: 'Silver',
      total_earned: 800,
      status: 'active',
    };
    const second = { ...first, id: 'a2', customer_id: 'c2', total_earned: 700 };
    const view = render(ladder([first, second]));
    const [move] = screen.getAllByRole('button', { name: 'Move up' });
    move?.focus();
    await act(async () => {
      if (move) fireEvent.click(move);
    });
    view.rerender(ladder([{ ...first, tier: 'Gold' }, second]));
    const left = screen.getAllByRole('button', { name: 'Move up' });
    expect(left).toHaveLength(1);
    expect(document.activeElement).toBe(left[0]);
  });

  it('gives focus back to Move up when a promotion fails after the buttons waited', async () => {
    let fail: (reason: Error) => void = () => undefined;
    mocks.update.mockImplementationOnce(
      () =>
        new Promise((_, reject) => {
          fail = reject;
        }),
    );
    render(
      ladder([
        { id: 'a1', customer_id: 'c1', tier: 'Silver', total_earned: 800, status: 'active' },
      ]),
    );
    const move = screen.getByRole('button', { name: 'Move up' });
    move.focus();
    fireEvent.click(move);
    expect(screen.getByRole('button', { name: 'Moving…' }).hasAttribute('disabled')).toBe(true);
    // A browser drops focus to the page when the focused button turns disabled.
    const gone = document.body.appendChild(document.createElement('button'));
    gone.focus();
    gone.remove();
    expect(document.activeElement === document.body || !document.activeElement?.isConnected).toBe(
      true,
    );
    await act(async () => {
      fail(new Error('Offline'));
    });
    expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Move up' }));
  });
});

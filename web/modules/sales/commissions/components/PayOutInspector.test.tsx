// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { SellerRow } from '../lib/leaderboard';
import { PayOutInspector } from './PayOutInspector';

afterEach(cleanup);

const ROW: SellerRow = {
  employeeId: 'emp-1',
  earned: 40,
  clawedBack: 0,
  adjusted: 0,
  net: 40,
  base: 400,
  sales: 2,
  pending: 0,
  approved: 40,
  paid: 0,
};

const money = (value: number) => `$${value}`;

function show(
  owed: { data: unknown; error: string | null; reload: () => void },
  rows: readonly SellerRow[] = [],
  withPayroll = false,
) {
  return render(
    <MemoryRouter>
      <PayOutInspector
        owed={owed}
        rows={rows}
        names={new Map([['emp-1', 'Ana Ruiz']])}
        money={money}
        mayEdit
        withPayroll={withPayroll}
        mayPay={() => true}
        onPayOut={vi.fn()}
      />
    </MemoryRouter>,
  );
}

describe('PayOutInspector', () => {
  it('shows the failure card, not the one-line row, when the approved entries never loaded', () => {
    const reload = vi.fn();
    show({ data: undefined, error: 'Network down', reload });
    const alert = screen.getByRole('alert');
    expect(within(alert).getByText('Could not load approved entries.')).toBeTruthy();
    expect(within(alert).getByText('Network down')).toBeTruthy();
    expect(screen.queryByRole('list', { name: 'Approved commission by employee' })).toBeNull();
    fireEvent.click(within(alert).getByRole('button', { name: 'Try again' }));
    expect(reload).toHaveBeenCalledOnce();
  });

  it('keeps the approved list under a quiet one-line notice when only a refresh failed', () => {
    const reload = vi.fn();
    show({ data: { items: [] }, error: 'Network down', reload }, [ROW]);
    expect(screen.queryByRole('alert')).toBeNull();
    const notice = screen.getByRole('status');
    expect(notice.textContent).toContain('Could not load approved entries. Network down');
    expect(notice.contains(document.activeElement)).toBe(false);
    fireEvent.click(within(notice).getByRole('button', { name: 'Try again' }));
    expect(reload).toHaveBeenCalledOnce();
    const list = screen.getByRole('list', { name: 'Approved commission by employee' });
    expect(within(list).getByText('Ana Ruiz')).toBeTruthy();
    expect(within(list).getByText('$40')).toBeTruthy();
  });

  it('says a negative balance comes off the next payout instead of paying it', () => {
    const owes: SellerRow = { ...ROW, earned: 0, adjusted: -15, net: -15, approved: -15 };
    show({ data: { items: [] }, error: null, reload: vi.fn() }, [owes]);
    const list = screen.getByRole('list', { name: 'Approved commission by employee' });
    expect(within(list).getByText('$15 off next payout')).toBeTruthy();
    expect(within(list).queryByText('$-15')).toBeNull();
  });

  it('says payroll pays them, and offers no way to mark them paid, when the company chose that', () => {
    const owed = { data: { items: [] }, error: null, reload: vi.fn() };
    show(owed, [ROW]);
    expect(screen.getByText(/^Pay out records all of somebody’s/)).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Pay out Ana Ruiz' })).toBeTruthy();
    cleanup();
    show(owed, [ROW], true);
    expect(screen.getByText(/^Payroll pays these/)).toBeTruthy();
    expect(screen.queryByText(/^Pay out records/)).toBeNull();
    expect(screen.queryByRole('button', { name: 'Pay out Ana Ruiz' })).toBeNull();
    cleanup();
    show(owed, [], true);
    expect(screen.getByText(/until a payroll run pays them/)).toBeTruthy();
  });

  it('says nothing is waiting once the approved entries load empty', () => {
    show({ data: { items: [] }, error: null, reload: vi.fn() });
    expect(screen.getByText('Nothing waiting to be paid')).toBeTruthy();
    expect(screen.queryByRole('alert')).toBeNull();
  });
});

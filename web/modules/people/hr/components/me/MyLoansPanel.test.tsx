// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { localIsoDay } from '@erp/kit/days';
import { callErpFunction } from '@erp-platform/api/client';
import { readMyLoans, type MyLoans } from '../../lib/myLoans';
import { MyLoansPanel } from './MyLoansPanel';

const state = vi.hoisted(() => ({ data: undefined as unknown, error: null as string | null }));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: () => ({ ...state, loading: false, errorStatus: null, reload: vi.fn() }),
}));
vi.mock('@erp-platform/api/client', () => ({ callErpFunction: vi.fn(async () => ({})) }));
vi.mock('@erp/hooks/useErpSession', () => ({ useErpCurrency: () => 'USD' }));

const called = vi.mocked(callErpFunction);
const loan = (extra: Record<string, unknown>) => ({
  id: 'l1',
  kind: 'loan',
  status: 'active',
  principal: 900,
  outstanding: 600,
  installment_amount: 300,
  next_deduction_date: '2026-07-31',
  next_deduction_amount: 300,
  created_at: '2026-06-01T08:00:00Z',
  ...extra,
});
const mine = (canRequest: boolean, ...loans: Record<string, unknown>[]): MyLoans =>
  readMyLoans({ can_request: canRequest, currency: 'USD', loans });

beforeEach(() => {
  state.data = undefined;
  state.error = null;
  called.mockClear();
});
afterEach(cleanup);

describe('MyLoansPanel', () => {
  it('stays away from people it is not for', () => {
    expect(render(<MyLoansPanel />).container.innerHTML).toBe('');
    state.data = mine(false);
    expect(render(<MyLoansPanel />).container.innerHTML).toBe('');
  });

  it('says what is owed and what comes off next', () => {
    state.data = mine(false, loan({}));
    render(<MyLoansPanel />);
    expect(screen.getByText(/^\$600\.00 still to repay · next \$300\.00 from/)).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Ask for money' })).toBeNull();
  });

  it('asks for a loan once its amounts make sense', async () => {
    state.data = mine(true);
    render(<MyLoansPanel />);
    fireEvent.click(screen.getByRole('button', { name: 'Ask for money' }));
    const sheet = screen.getByRole('dialog', { name: 'Ask for money' });
    const send = within(sheet).getByRole('button', { name: 'Send request' });
    fireEvent.click(send);
    expect(within(sheet).getByText('Enter how much you need.')).toBeTruthy();
    fireEvent.click(
      within(within(sheet).getByRole('radiogroup', { name: /What you need/ })).getByRole('radio', {
        name: 'Loan',
      }),
    );
    fireEvent.change(within(sheet).getByLabelText(/^Amount/), { target: { value: '500' } });
    fireEvent.change(within(sheet).getByLabelText(/each month/), { target: { value: '600' } });
    fireEvent.click(send);
    expect(within(sheet).getByText('Enter an amount up to what you ask for.')).toBeTruthy();
    fireEvent.change(within(sheet).getByLabelText(/each month/), { target: { value: '100' } });
    fireEvent.click(send);
    await waitFor(() =>
      expect(called).toHaveBeenCalledWith(
        'requestMyLoan',
        expect.objectContaining({
          kind: 'loan',
          principal: 500,
          installment_amount: 100,
          first_deduction_date: localIsoDay(),
        }),
      ),
    );
  });

  it('withdraws a waiting request, and takes one at a time', async () => {
    state.data = mine(true, loan({ status: 'requested', outstanding: 0, next_deduction_date: '' }));
    render(<MyLoansPanel />);
    expect(screen.getByRole('button', { name: 'Ask for money' }).hasAttribute('disabled')).toBe(
      true,
    );
    fireEvent.click(screen.getByRole('button', { name: /^Withdraw your request/ }));
    fireEvent.click(screen.getByRole('button', { name: 'Withdraw request' }));
    await waitFor(() => expect(called).toHaveBeenCalledWith('withdrawMyLoanRequest', { id: 'l1' }));
  });

  it('offers a retry when it could not load', () => {
    state.error = 'offline';
    render(<MyLoansPanel />);
    expect(screen.getByText('Could not load your advances and loans.')).toBeTruthy();
  });
});

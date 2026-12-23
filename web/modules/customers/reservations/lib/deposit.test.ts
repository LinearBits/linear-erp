import { describe, expect, it } from 'vitest';
import {
  depositActions,
  depositProblems,
  depositRequest,
  depositText,
  movesMoney,
  type Deposit,
  type DepositForm,
} from './deposit';

const deposit = (over: Partial<Deposit>): Deposit => ({ amount: 120, currency: 'USD', ...over });
const form = (over: Partial<DepositForm> = {}): DepositForm => ({
  method: 'card',
  reason: '',
  sessionId: '',
  registerId: '',
  ...over,
});

describe('a reservation deposit', () => {
  it('offers the step the terms advise first, and none while the guest is expected', () => {
    expect(depositActions(deposit({ status: 'due' }))).toEqual(['take', 'waive']);
    expect(depositActions(deposit({ status: 'held' }))).toEqual(['undo']);
    expect(depositActions(deposit({ status: 'held', outcome: 'keep' }))[0]).toBe('keep');
    expect(depositActions(deposit({ status: 'held', outcome: 'return' }))[0]).toBe('return');
    expect(depositActions(deposit({ status: 'used' }))).toEqual([]);
    expect(depositActions(deposit({}))).toEqual([]);
  });

  it('asks for a reason only against the terms, and for a till only with cash', () => {
    const late = deposit({ status: 'held', outcome: 'keep', paid_with: 'card' });
    expect(depositProblems(late, 'keep', form())).toEqual({});
    expect(depositProblems(late, 'return', form({ method: 'cash' }))).toEqual({
      till: 'Choose the till.',
      reason: 'Say why.',
    });
    expect(depositProblems(late, 'undo', form({ reason: 'typo' }))).toEqual({});
    const cash = deposit({ status: 'held', paid_with: 'cash' });
    expect(movesMoney(cash, 'undo', 'card')).toBe('cash');
    expect(movesMoney(deposit({ status: 'kept', paid_with: 'cash' }), 'undo', 'card')).toBe(
      undefined,
    );
  });

  it('sends the till with cash alone, and the outcome with a settlement', () => {
    const due = deposit({ status: 'due' });
    const till = { sessionId: 's1', registerId: 'r1' };
    expect(depositRequest('v1', due, 'take', form({ method: 'cash', ...till }))).toEqual({
      name: 'takeReservationDeposit',
      payload: { id: 'v1', payment_method: 'cash', session_id: 's1', register_id: 'r1' },
    });
    expect(depositRequest('v1', due, 'take', form(till)).payload).toEqual({
      id: 'v1',
      payment_method: 'card',
    });
    expect(
      depositRequest('v1', deposit({ status: 'held' }), 'keep', form({ reason: ' late ' })),
    ).toEqual({
      name: 'settleReservationDeposit',
      payload: { id: 'v1', outcome: 'keep', reason: 'late' },
    });
  });

  it('says where the money is', () => {
    expect(depositText(deposit({ status: 'held', paid_with: 'cash' }))).toContain(
      '$120.00 was paid in cash and is held',
    );
    expect(depositText(deposit({ status: 'used' }))).toContain('store credit');
    expect(depositText(deposit({}))).toBe('No deposit is asked for this reservation.');
  });
});

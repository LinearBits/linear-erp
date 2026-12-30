import { describe, expect, it } from 'vitest';
import { accountCurrency, accountLabel, moneyAccounts } from './moneyAccounts';
import {
  buildTransfer,
  calculateArrival,
  transferTotals,
  type TransferDraft,
} from './transferForm';

const draft: TransferDraft = {
  from: 'bank',
  to: 'safe',
  amount: '1,500.25',
  received: '',
  fee: '',
  date: '2026-12-20',
  reference: ' TR-1 ',
  notes: '',
};
const USD = { from: 'USD', to: 'USD' };
const today = '2026-12-22';

describe('money accounts', () => {
  const chart = [
    { id: 'cash', account_type: 'asset', account_subtype: 'Cash', account_code: '1000' },
    { id: 'clearing', account_type: 'asset', account_subtype: 'card_clearing' },
    { id: 'card', account_type: 'liability', account_subtype: 'credit_card' },
    { id: 'closed', account_type: 'asset', account_subtype: 'bank', is_active: false },
    { id: 'rent', account_type: 'expense', account_subtype: 'cash' },
  ];
  const ids = (use: Parameters<typeof moneyAccounts>[1]) =>
    moneyAccounts(chart, use).map((a) => a.id);

  it('offers each use only the accounts the server takes for it', () => {
    expect(ids('receipt')).toEqual(['cash', 'clearing']);
    expect(ids('disbursement')).toEqual(['cash', 'clearing', 'card']);
    expect(ids('transfer')).toEqual(['cash', 'clearing', 'card']);
    expect(ids('reconcile')).toEqual(['cash', 'card']);
    expect(moneyAccounts(undefined, 'transfer')).toEqual([]);
  });

  it('names an account by code and name and reads its currency', () => {
    expect(accountLabel({ account_code: '1000', account_name: 'Cash' })).toBe('1000 Cash');
    expect(accountLabel(undefined)).toBe('');
    expect(accountCurrency({ currency: ' eur ' }, 'EGP')).toBe('EUR');
    expect(accountCurrency({}, 'EGP')).toBe('EGP');
  });
});

describe('transfer form', () => {
  it('rounds a calculated arrival once in the destination currency and excludes fees', () => {
    expect(
      calculateArrival(
        { ...draft, amount: '10.01', fee: '0.01' },
        { from: 'USD', to: 'KWD' },
        true,
        '0.10005',
      ),
    ).toEqual({ received: '1.001' });
    expect(
      calculateArrival({ ...draft, amount: '5' }, { from: 'USD', to: 'JPY' }, false, '0.5'),
    ).toEqual({ received: '3' });
    expect(calculateArrival(draft, { from: 'USD', to: 'EUR' }, false, '-2')).toMatchObject({
      field: 'received',
    });
  });

  it('sends the amount, the day and what was typed', () => {
    expect(buildTransfer(draft, USD, today)).toEqual({
      payload: {
        from_account_id: 'bank',
        to_account_id: 'safe',
        amount: 1500.25,
        currency: 'USD',
        received_currency: 'USD',
        date: '2026-12-20',
        reference: 'TR-1',
      },
    });
    expect(buildTransfer({ ...draft, fee: '3.5' }, USD, today)).toMatchObject({
      payload: { fee_amount: 3.5 },
    });
  });

  it('asks for what arrived only between two currencies', () => {
    const pair = { from: 'USD', to: 'KWD' };
    expect(buildTransfer(draft, pair, today)).toMatchObject({ field: 'received' });
    expect(buildTransfer({ ...draft, received: '460.125' }, pair, today)).toMatchObject({
      payload: { received_amount: 460.125, received_currency: 'KWD' },
    });
    expect(buildTransfer({ ...draft, received: '9' }, USD, today)).not.toHaveProperty(
      'payload.received_amount',
    );
  });

  it.each([
    [{ from: '' }, 'from'],
    [{ to: '' }, 'to'],
    [{ to: 'bank' }, 'to'],
    [{ amount: '0' }, 'amount'],
    [{ amount: '1.005' }, 'amount'],
    [{ fee: 'x' }, 'fee'],
    [{ date: '' }, 'date'],
    [{ date: '2026-02-30' }, 'date'],
    [{ date: '2026-12-23' }, 'date'],
  ])('points at the field to fix: %o', (change, field) => {
    expect(buildTransfer({ ...draft, ...change }, USD, today)).toMatchObject({ field });
  });

  it('adds the fee to what leaves, not to what arrives', () => {
    expect(transferTotals({ ...draft, amount: '100.10', fee: '0.20' }, USD)).toEqual({
      leaves: 100.3,
      arrives: 100.1,
    });
    expect(transferTotals({ ...draft, amount: '' }, USD)).toBeNull();
    expect(transferTotals(draft, { from: 'USD', to: 'EUR' })).toBeNull();
  });

  it('splits an inclusive debit into principal and fees in minor units', () => {
    const included = { ...draft, amount: '100.10', fee: '0.20' };
    expect(buildTransfer(included, USD, today, true)).toMatchObject({
      payload: { amount: 99.9, fee_amount: 0.2 },
    });
    expect(transferTotals(included, USD, true)).toEqual({ leaves: 100.1, arrives: 99.9 });
    expect(buildTransfer({ ...included, fee: '100.10' }, USD, today, true)).toMatchObject({
      field: 'fee',
    });
    expect(
      transferTotals({ ...included, received: '89.91' }, { from: 'USD', to: 'EUR' }, true),
    ).toEqual({
      leaves: 100.1,
      arrives: 89.91,
      rate: expect.closeTo(0.9, 10),
    });
  });
});

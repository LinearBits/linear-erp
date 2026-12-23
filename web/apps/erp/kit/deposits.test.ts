import { describe, expect, it } from 'vitest';
import {
  buildDeposit,
  depositDocument,
  depositUseText,
  startingDeposit,
  type OrderDeposits,
} from './deposits';

const ORDER: OrderDeposits = {
  sales_order_id: 'so-1',
  number: 'SO-1',
  status: 'confirmed',
  customer_id: 'c-1',
  customer_name: 'Acme',
  currency: 'USD',
  total: 100,
  invoiced: 0,
  paid: 0,
  held: 20,
  awaiting_refund: 0,
  left_to_pay: 80,
  asked: 50,
  asked_percent: 50,
  asked_left: 30,
  can_take: true,
  deposits: [],
};
const FORM = {
  amount: '30',
  method: 'card',
  accountId: '',
  date: '2026-12-22',
  reference: ' T-1 ',
};
const build = (form: Partial<typeof FORM>, order: OrderDeposits = ORDER, decimals = 2) =>
  buildDeposit('order', 'so-1', order, { ...FORM, ...form }, '2026-12-22', decimals);

describe('deposits', () => {
  it('starts from the rest of what was asked', () => {
    expect(startingDeposit(ORDER, 2)).toBe('30.00');
    expect(startingDeposit({ ...ORDER, asked_left: 0 }, 2)).toBe('');
  });

  it('names its document and leaves out what was not filled in', () => {
    expect(build({})).toEqual({
      payload: {
        sales_order_id: 'so-1',
        amount: 30,
        payment_method: 'card',
        paid_on: '2026-12-22',
        reference: 'T-1',
      },
    });
    expect(depositDocument('quotation', 'q-1')).toEqual({ quotation_id: 'q-1' });
  });

  it.each([
    [{ amount: '' }, 'amount', 'above zero'],
    [{ amount: '80.01' }, 'amount', 'At most $80.00'],
    [{ amount: '1.005' }, 'amount', '2 decimal places'],
    [{ date: '2026-12-23' }, 'date', 'after today'],
    [{ date: '' }, 'date', 'Enter the day'],
  ])('refuses %j', (form, field, error) => {
    const built = build(form);
    expect(built).toMatchObject({ field });
    expect('error' in built && built.error).toContain(error);
  });

  it('takes whole amounts in a currency without cents', () => {
    expect(build({ amount: '30.5' }, { ...ORDER, currency: 'JPY' }, 0)).toMatchObject({
      field: 'amount',
    });
  });

  it('says what became of the money', () => {
    const use = { id: 'u', amount: 10, day: '2026-12-22' };
    expect(depositUseText({ ...use, kind: 'applied', invoice_number: 'INV-3' }, 'USD')).toBe(
      '$10.00 used on invoice INV-3',
    );
    expect(depositUseText({ ...use, kind: 'refunded' }, 'USD')).toBe('$10.00 refunded');
    expect(depositUseText({ ...use, kind: 'kept', reason: 'Made to size' }, 'USD')).toBe(
      '$10.00 kept: Made to size',
    );
  });
});

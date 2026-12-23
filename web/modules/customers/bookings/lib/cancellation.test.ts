import { describe, expect, it } from 'vitest';
import { formatMoney } from '@erp/kit/format';
import {
  cancellationText,
  outcomeLabel,
  outcomePermission,
  outcomes,
  settleRequest,
  type Cancellation,
} from './cancellation';

const usd = (amount: number) => formatMoney(amount, 'USD');
const fee: Cancellation = {
  status: 'open',
  way: 'fee_invoice',
  billed: 0,
  keep: 25,
  give_back: 0,
  currency: 'USD',
};
const billed: Cancellation = {
  status: 'open',
  way: 'credit_note',
  billed: 100,
  keep: 60,
  give_back: 40,
  currency: 'USD',
  document_number: 'INV-1',
};
const sold: Cancellation = { ...billed, way: 'sale_return', document_number: 'S-1' };
const form = { reason: '  regular  ', sessionId: 's1', registerId: 'r1' };

describe('what a cancellation costs', () => {
  it('says it in words', () => {
    expect(cancellationText(fee)).toContain(`a fee of ${usd(25)}`);
    expect(cancellationText(billed)).toContain(
      `keeps ${usd(60)} and gives ${usd(40)} back of the ${usd(100)} billed on INV-1`,
    );
    const { way: _way, ...done } = billed;
    expect(
      cancellationText({
        ...done,
        status: 'settled',
        settled_by: 'credit_note',
        settled_number: 'CN-1',
      }),
    ).toBe(`${usd(40)} was given back on credit note CN-1, of the ${usd(100)} billed on INV-1.`);
    expect(cancellationText({ ...done, status: 'settled' })).toBe(
      `${usd(40)} was given back of the ${usd(100)} billed on INV-1.`,
    );
    expect(cancellationText({ ...done, give_back: 0, status: 'settled' })).toBe(
      `Nothing is given back of the ${usd(100)} billed on INV-1.`,
    );
    const { way: _fee, ...charged } = fee;
    expect(
      cancellationText({
        ...charged,
        status: 'settled',
        settled_by: 'fee_invoice',
        settled_number: 'INV-2',
      }),
    ).toBe(`The fee of ${usd(25)} is on invoice INV-2.`);
    expect(cancellationText({ ...charged, status: 'waived' })).toBe(
      `The fee of ${usd(25)} was let go.`,
    );
  });

  it('offers what can still be decided', () => {
    expect(outcomes(fee)).toEqual(['apply', 'forgive']);
    expect(outcomes(billed)).toEqual(['apply', 'forgive', 'close']);
    expect(outcomes({ ...billed, keep: 0, give_back: 100 })).toEqual(['apply', 'close']);
    const nothingLeft = { ...sold, keep: 100, give_back: 0 };
    expect(outcomes(nothingLeft)).toEqual(['apply', 'forgive']);
    expect(outcomeLabel(nothingLeft, 'apply')).toBe(`Keep ${usd(100)}`);
    expect(settleRequest('a', nothingLeft, 'apply', form)).not.toHaveProperty('session_id');
    expect(outcomes({ ...fee, status: 'waived' })).toEqual(['reopen']);
    expect(outcomes({ ...fee, status: 'waived', settled_by: 'fee_invoice' })).toEqual([]);
    expect(outcomes({ ...fee, status: 'settled' })).toEqual([]);
    expect(outcomeLabel(fee, 'apply')).toBe(`Charge ${usd(25)}`);
    expect(outcomeLabel(billed, 'apply')).toBe(`Give ${usd(40)} back`);
  });

  it('asks for the right to raise the document', () => {
    expect(outcomePermission(fee, 'apply')).toBe('invoices:create');
    expect(outcomePermission(fee, 'forgive')).toBeNull();
    expect(outcomePermission(sold, 'forgive')).toBe('returns:create');
    expect(outcomePermission(sold, 'close')).toBeNull();
  });

  it('names the till only when the till pays', () => {
    expect(settleRequest('a', sold, 'apply', form)).toEqual({
      id: 'a',
      outcome: 'apply',
      reason: 'regular',
      session_id: 's1',
      register_id: 'r1',
    });
    expect(settleRequest('a', billed, 'apply', { ...form, reason: ' ' })).toEqual({
      id: 'a',
      outcome: 'apply',
    });
  });
});

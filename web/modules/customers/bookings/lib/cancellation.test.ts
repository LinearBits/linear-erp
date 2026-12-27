import { describe, expect, it } from 'vitest';
import { formatMoney } from '@erp/kit/format';
import {
  cancellationText,
  cancellationWhy,
  feeHeading,
  isNoShow,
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

  it('calls the fee of a missed booking a no-show fee', () => {
    const missed: Cancellation = { ...fee, no_show: true };
    expect(cancellationText(missed)).toBe(
      `The customer did not come, and your no-show fee is ${usd(25)}. It could not be billed on its own, so nothing is charged until you do it here.`,
    );
    expect(cancellationText({ ...billed, no_show: true, keep: 25, give_back: 75 })).toBe(
      `The customer did not come. Your no-show fee keeps ${usd(25)} and gives ${usd(75)} back of the ${usd(100)} billed on INV-1. Nothing is given back until you do it here. Tax follows that document.`,
    );
    const { way: _way, ...charged } = missed;
    expect(
      cancellationText({
        ...charged,
        status: 'settled',
        settled_by: 'fee_invoice',
        settled_number: 'INV-7',
      }),
    ).toBe(`The no-show fee of ${usd(25)} is on invoice INV-7.`);
    expect(
      cancellationText({
        ...charged,
        status: 'waived',
        settled_by: 'fee_invoice',
        settled_number: 'INV-7',
      }),
    ).toBe(`The no-show fee of ${usd(25)} on INV-7 was credited.`);
    expect(cancellationText({ ...charged, status: 'waived' })).toBe(
      `The no-show fee of ${usd(25)} was let go.`,
    );
    expect(cancellationText({ ...charged, status: undefined })).toContain(
      'charges nothing for a missed appointment',
    );
    expect(outcomes(missed)).toEqual(['apply', 'forgive']);
    expect(outcomeLabel(missed, 'apply')).toBe(`Charge ${usd(25)}`);
    expect(outcomePermission(missed, 'apply')).toBe('invoices:create');
  });

  it('says that the rule asks a no-show fee when the rule decided it', () => {
    const ruled: Cancellation = { ...fee, no_show: true, by_rule: true };
    expect(cancellationText(ruled)).toBe(
      `Your cancellation rule asks a no-show fee of ${usd(25)}. Nothing is charged until you do it here.`,
    );
    expect(cancellationText({ ...billed, no_show: true, by_rule: true })).toContain(
      `Your cancellation rule keeps ${usd(60)} and gives ${usd(40)} back`,
    );
  });

  it('says why the rule asks it', () => {
    expect(cancellationWhy(fee)).toBe('');
    expect(cancellationWhy({ ...fee, reason: 'late cancellation' })).toBe(
      'Reason: late cancellation.',
    );
    expect(cancellationWhy({ ...fee, reason: 'late change', late_move: true })).toBe(
      'Reason: late change. The customer moved this booking late before they cancelled it, so what that move costs counts.',
    );
    expect(cancellationWhy({ ...fee, status: undefined, reason: 'late change' })).toBe('');
  });

  it('heads the panel by what happened to the booking', () => {
    expect(isNoShow({ id: 'a', status: 'No_Show' })).toBe(true);
    expect(isNoShow({ id: 'a', status: 'cancelled' })).toBe(false);
    expect(isNoShow(null)).toBe(false);
    expect(feeHeading({ id: 'a', status: 'no_show' })).toBe('No-show fee and refund');
    expect(feeHeading({ id: 'a', status: 'cancelled' })).toBe('Cancellation fee and refund');
    expect(feeHeading(null)).toBe('Cancellation fee and refund');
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
      outcome: 'apply_cancellation',
      reason: 'regular',
      session_id: 's1',
      register_id: 'r1',
    });
    expect(settleRequest('a', billed, 'apply', { ...form, reason: ' ' })).toEqual({
      id: 'a',
      outcome: 'apply_cancellation',
    });
  });
});

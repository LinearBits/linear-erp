import { describe, expect, it } from 'vitest';
import { checkRows, rowsFromValue } from '@erp/kit/rows';
import { formFields } from '@erp/kit/entity';
import { recurringSurface } from '../surfaces/recurringSurface';
import { firstRepeatDay, scheduleProblem, scheduleText } from './recurring';

describe('firstRepeatDay', () => {
  it('is a month after the invoice, on the same day', () => {
    expect(firstRepeatDay({ id: '1', invoice_date: '2027-01-15' }, '2027-01-20')).toBe(
      '2027-02-15',
    );
    expect(firstRepeatDay({ id: '1', invoice_date: '2027-01-30T00:00:00Z' }, '2027-01-30')).toBe(
      '2027-02-28',
    );
    expect(firstRepeatDay({ id: '1', invoice_date: '2027-02-28' }, '2027-03-01')).toBe(
      '2027-03-31',
    );
  });

  it('is still to come for an old invoice, and a month from today without a date', () => {
    expect(firstRepeatDay({ id: '1', invoice_date: '2026-11-05' }, '2027-02-05')).toBe(
      '2027-03-05',
    );
    expect(firstRepeatDay({ id: '1' }, '2027-02-05')).toBe('2027-03-05');
  });
});

describe('the schedule of an invoice', () => {
  const schedule = { id: 's', status: 'active', frequency: 'monthly', next_date: '2027-02-28' };

  it('says how often and when next', () => {
    expect(scheduleText(schedule)).toMatch(/^Repeats every month, next on .*28.*2027\.$/);
    expect(scheduleText({ ...schedule, status: 'paused' })).toBe('Repeats, but is paused.');
  });

  it('says what is wrong only while it runs', () => {
    expect(scheduleProblem({ ...schedule, problem: 'Blocked.' })).toBe('Blocked.');
    expect(scheduleProblem({ ...schedule, status: 'paused', problem: 'Blocked.' })).toBe('');
  });
});

describe('the lines of a recurring invoice', () => {
  const field = recurringSurface.fields.find((f) => f.key === 'items')!;

  it('keep what the form does not show and name a line without a product', () => {
    const rows = rowsFromValue(field, [
      { product_name: 'Cleaning', quantity: 1, unit_price: 40, unit_of_measure: 'visit' },
    ]);
    const { value, message } = checkRows(field, rows);
    expect(message).toBeNull();
    expect(value).toEqual([
      expect.objectContaining({
        description: 'Cleaning',
        unit_price: 40,
        unit_of_measure: 'visit',
      }),
    ]);
  });

  it('refuse a line for nothing and an empty list', () => {
    expect(checkRows(field, [{ quantity: '1', unit_price: '5' }]).message).toBe(
      'Line 1: choose a product or say what it is for.',
    );
    expect(checkRows(field, []).message).toBe('Add at least one line.');
  });

  it('leaves what the server keeps out of the form', () => {
    const keys = formFields(recurringSurface).map((f) => f.key);
    for (const key of [
      'status',
      'problem',
      'customer_name',
      'last_invoice_id',
      'source_invoice_id',
    ])
      expect(keys).not.toContain(key);
  });
});

import { describe, expect, it } from 'vitest';
import {
  availableBy,
  earliestPromise,
  formatPromiseQuantity,
  orderName,
  orderPath,
  productCopy,
  requestedQuantity,
  riskCopy,
  supplyNotes,
  type PromiseDay,
} from './orderPromising';

const day = (date: string, promisable: number): PromiseDay => ({
  day: date,
  receipts: 0,
  demand: 0,
  balance: promisable,
  promisable,
});

describe('risk and product copy', () => {
  it('says how late an order will be, or that nothing is coming', () => {
    expect(riskCopy({ unfilled: true, days_late: 0, covered_on: '' })).toEqual({
      label: 'Nothing on order',
      tone: 'bad',
    });
    expect(riskCopy({ unfilled: false, days_late: 5, covered_on: '2026-12-08' }).label).toBe(
      '5 days late',
    );
    expect(riskCopy({ unfilled: false, days_late: 1, covered_on: '2026-12-04' }).label).toBe(
      '1 day late',
    );
    expect(riskCopy({ unfilled: false, days_late: 0, covered_on: '2026-12-02' }).label).toBe(
      'Covered today',
    );
  });

  it('grades a product by whether anything is on its way', () => {
    expect(productCopy({ short: 0, unfilled: 0 })).toEqual({ label: 'Covered', tone: 'good' });
    expect(productCopy({ short: 6, unfilled: 0 }).tone).toBe('warn');
    expect(productCopy({ short: 6, unfilled: 6 })).toEqual({
      label: 'Short, nothing on order',
      tone: 'bad',
    });
  });

  it('names and links an order', () => {
    expect(orderName({ number: 'SO-0042' })).toBe('SO-0042');
    expect(orderName({ number: '' })).toBe('Unnumbered order');
    expect(orderPath('so 1')).toMatch(/sales\/order\?id=so%201$/);
  });
});

describe('earliestPromise', () => {
  const timeline = [day('2026-12-01', 0), day('2026-12-08', 20), day('2026-12-15', 75)];

  it('finds the first day with enough free stock', () => {
    expect(earliestPromise(timeline, 10)).toBe('2026-12-08');
    expect(earliestPromise(timeline, 20)).toBe('2026-12-08');
    expect(earliestPromise(timeline, 21)).toBe('2026-12-15');
    expect(earliestPromise(timeline, 76)).toBeNull();
  });

  it('uses the preceding stock position for a deadline between arrivals', () => {
    expect(availableBy(timeline, '2026-11-30')).toBeNull();
    expect(availableBy(timeline, '2026-12-08')).toBe(20);
    expect(availableBy(timeline, '2026-12-12')).toBe(20);
    expect(availableBy(timeline, '2026-12-20')).toBe(75);
  });

  it('retains four decimal places and rejects unsupported quantities', () => {
    expect(formatPromiseQuantity(0.0001)).toBe('0.0001');
    expect(requestedQuantity('1,2345')).toBe(1.2345);
    expect(requestedQuantity('1.23456')).toBeNull();
    expect(requestedQuantity('0')).toBeNull();
    expect(requestedQuantity('1e3')).toBeNull();
  });

  it('answers today for nothing asked, and null without a timeline', () => {
    expect(earliestPromise(timeline, 0)).toBe('2026-12-01');
    expect(earliestPromise([], 5)).toBeNull();
    expect(earliestPromise(timeline, Number.NaN)).toBe('2026-12-01');
  });
});

describe('supplyNotes', () => {
  it('names the supply nobody should promise against', () => {
    const text = (value: number) => String(value);
    expect(supplyNotes({ overdue_incoming: 0, undated_incoming: 0 }, text)).toEqual([]);
    const notes = supplyNotes({ overdue_incoming: 50, undated_incoming: 80 }, text);
    expect(notes[0]).toMatch(/^50 is on purchase orders past their expected day/);
    expect(notes[1]).toMatch(/^80 is on purchase orders with no expected day/);
  });
});

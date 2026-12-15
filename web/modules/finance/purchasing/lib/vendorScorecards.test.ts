import { describe, expect, it, vi } from 'vitest';

const call = vi.hoisted(() => vi.fn());
vi.mock('@erp-platform/api/client', () => ({ callErpFunction: call }));

import {
  cardNotes,
  daysText,
  fetchVendorScorecards,
  gradeCopy,
  rateText,
  rateTone,
  supplierPath,
  weightsNote,
  windowLabel,
  type VendorScorecard,
} from './vendorScorecards';

const card = (patch: Partial<VendorScorecard>): VendorScorecard => ({
  supplier_id: 'v-1',
  name: 'Nile Paper Co.',
  code: 'V-NPC',
  status: 'active',
  orders: 6,
  spend: 12000,
  orders_due: 5,
  on_time_rate: 96,
  in_full_rate: 100,
  late_days: null,
  lead_time_days: 12,
  overdue_orders: 0,
  overdue_quantity: 0,
  price_rate: 100,
  billed_lines: 14,
  quality_rate: 100,
  receipts: 6,
  score: 98.4,
  grade: 'A',
  thin: false,
  ...patch,
});

describe('grade and rates', () => {
  it('shows the grade with its score, or that there is none', () => {
    expect(gradeCopy(card({}))).toEqual({ label: 'A · 98', tone: 'good' });
    expect(gradeCopy(card({ grade: 'C', score: 61.5 }))).toEqual({ label: 'C · 61', tone: 'warn' });
    // A score just under a band never reads as the band above.
    expect(gradeCopy(card({ grade: 'D', score: 59.9 })).label).toBe('D · 59');
    expect(gradeCopy(card({ grade: 'B', score: 89.5 })).label).toBe('B · 89');
    expect(gradeCopy(card({ grade: 'D', score: 19.2 })).tone).toBe('bad');
    expect(gradeCopy(card({ grade: '', score: null }))).toEqual({
      label: 'Not scored',
      tone: 'muted',
    });
  });

  it('writes a rate as a whole percentage and a missing one as a dash', () => {
    expect(rateText(73.3)).toBe('73%');
    expect(rateText(0)).toBe('0%');
    expect(rateText(null)).toBe('—');
    expect(rateTone(null)).toBe('muted');
    expect(rateTone(95)).toBe('good');
    expect(rateTone(90)).toBe('accent');
    expect(rateTone(84.9)).toBe('warn');
    expect(rateTone(69.9)).toBe('bad');
  });

  it('writes days and windows in words', () => {
    expect(daysText(1)).toBe('1 day');
    expect(daysText(7)).toBe('7 days');
    expect(daysText(10.5)).toBe('10.5 days');
    expect(daysText(null)).toBe('—');
    expect(windowLabel('90')).toBe('3 months');
    expect(windowLabel('180')).toBe('6 months');
    expect(windowLabel('365')).toBe('12 months');
  });
});

describe('notes', () => {
  it('has nothing to add for a supplier that delivers', () => {
    expect(cardNotes(card({}))).toEqual([]);
  });

  it('names what stands out, the most pressing first', () => {
    const notes = cardNotes(
      card({
        overdue_orders: 2,
        late_days: 7,
        price_rate: 90,
        billed_lines: 10,
        thin: true,
        orders_due: 2,
      }),
    );
    expect(notes[0]).toBe('2 orders are past their promised day and still short.');
    expect(notes[1]).toBe('What came late came 7 days late on average.');
    expect(notes[2]).toBe('1 of 10 billed lines were charged above the ordered price.');
    expect(notes[3]).toMatch(/rests on 2 orders due/);
  });

  it('says what the score leaves out and why', () => {
    const quiet = cardNotes(card({ quality_rate: null, price_rate: null }));
    expect(quiet).toHaveLength(2);
    expect(quiet[0]).toMatch(/no inspection result/);
    expect(quiet[1]).toMatch(/No bill was raised/);
    const none = cardNotes(
      card({
        score: null,
        grade: '',
        orders_due: 0,
        receipts: 0,
        quality_rate: null,
        price_rate: null,
      }),
    );
    expect(none).toEqual([
      'Nothing to score yet: no order was due in this window, and no bill or inspection was recorded.',
    ]);
    expect(cardNotes(card({ overdue_orders: 1 }))[0]).toMatch(/^1 order is past/);
    // One line in 250 is one line, not "0%".
    expect(cardNotes(card({ price_rate: 99.6, billed_lines: 250 }))[0]).toBe(
      '1 of 250 billed lines were charged above the ordered price.',
    );
    expect(cardNotes(card({ price_rate: 0, billed_lines: 1 }))[0]).toBe(
      '1 of 1 billed line was charged above the ordered price.',
    );
    // Plenty of orders, none of them due: the score is not "a first impression".
    const undue = cardNotes(card({ orders: 12, orders_due: 0, thin: true }));
    expect(undue).toEqual([
      'No order was due in this window, so delivery could not be measured: the score rests on price and quality alone.',
    ]);
    expect(cardNotes(card({ thin: true, orders_due: 1 }))[0]).toMatch(/rests on 1 order due/);
  });
});

describe('fetchVendorScorecards', () => {
  it('asks for the window as a number of days', async () => {
    call.mockResolvedValue({ suppliers: [] });
    await fetchVendorScorecards(365);
    expect(call).toHaveBeenCalledWith('getVendorScorecards', { days: 365 }, undefined);
  });
});

describe('links and footnote', () => {
  it('opens the supplier and explains the weights', () => {
    expect(supplierPath('v 1')).toMatch(/purchasing\/suppliers\/v%201$/);
    expect(weightsNote({ on_time: 40, in_full: 25, price: 20, quality: 15 })).toMatch(
      /on-time delivery 40, delivery in full 25, price 20 and quality 15/,
    );
  });
});

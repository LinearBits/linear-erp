import { describe, expect, it } from 'vitest';
import {
  linePicksText,
  NO_PICKS,
  picksError,
  picksPayload,
  resolvePicks,
  type TrackingOptions,
} from './trackingPicks';

const batches: TrackingOptions = {
  serials: null,
  serialCount: 0,
  batches: [
    { batchNumber: 'A', expiryDate: '2027-01-01', quantity: 3 },
    { batchNumber: 'B', expiryDate: '', quantity: 5 },
  ],
};
const serials: TrackingOptions = { serials: ['S1', 'S2'], serialCount: 2, batches: null };

describe('tracking picks', () => {
  it('fills a sale from the earliest expiry and a return only when there is no choice', () => {
    expect(resolvePicks(batches, NO_PICKS, 4, 'earliest').batches).toEqual([
      { batch_number: 'A', quantity: 3 },
      { batch_number: 'B', quantity: 1 },
    ]);
    expect(resolvePicks(batches, NO_PICKS, 4, 'certain').batches).toEqual([]);
    expect(resolvePicks(batches, NO_PICKS, 8, 'certain').batches).toHaveLength(2);
    expect(resolvePicks(serials, NO_PICKS, 2, 'certain').serials).toEqual(['S1', 'S2']);
    expect(resolvePicks(serials, NO_PICKS, 2, 'earliest').serials).toEqual([]);
  });

  it('says what is wrong with the picks', () => {
    const check = (options: TrackingOptions, picks: typeof NO_PICKS, quantity: number) =>
      picksError(options, resolvePicks(options, picks, quantity, 'earliest'), quantity);
    expect(check(serials, NO_PICKS, 1)).toBe('Choose 1 serial number; 0 chosen.');
    expect(check(serials, NO_PICKS, 1.5)).toContain('whole units');
    expect(check(serials, { serials: ['S2'], batches: null }, 1)).toBeNull();
    expect(check(batches, NO_PICKS, 9)).toBe('The batches must add up to 9; they add up to 8.');
    expect(check(batches, { serials: null, batches: { A: '4' } }, 4)).toBe(
      'Only 3 of batch A can be taken.',
    );
    expect(check(batches, { serials: null, batches: { A: 'x' } }, 4)).toContain('0 or more');
    expect(check(batches, NO_PICKS, 0)).toBeNull();
  });

  it('writes and reads the picks of a line', () => {
    const chosen = resolvePicks(batches, NO_PICKS, 4, 'earliest');
    expect(linePicksText(picksPayload(chosen))).toBe('Batch A × 3, B × 1');
    expect(linePicksText({ serial_numbers: ['S1', 'S2'] })).toBe('Serial S1, S2');
    expect(linePicksText({})).toBe('');
  });
});

it('does not auto-select a partial serial list when more stock is available', () => {
  const options = { ...serials, serialCount: 10 };
  expect(resolvePicks(options, NO_PICKS, 2, 'certain').serials).toEqual([]);
});

it('treats a batch named like an object property as an ordinary unfilled batch', () => {
  const options = {
    ...batches,
    batches: [{ batchNumber: 'constructor', expiryDate: '', quantity: 1 }],
  };
  expect(resolvePicks(options, { serials: null, batches: {} }, 1, 'certain').batches).toEqual([]);
});

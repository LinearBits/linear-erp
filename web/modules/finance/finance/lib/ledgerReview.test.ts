import { describe, expect, it, vi } from 'vitest';

const call = vi.hoisted(() => vi.fn());
vi.mock('@erp-platform/api/client', () => ({ callErpFunction: call }));

import {
  conformityCopy,
  digitList,
  digitsThatStandOut,
  fetchLedgerReview,
  journalName,
  kindCounts,
  kindLabel,
  reviewWindowLabel,
  severityCopy,
  type BenfordTest,
} from './ledgerReview';

const test: BenfordTest = {
  lines: 900,
  deviation: 0.021,
  conformity: 'nonconforming',
  digits: [
    { digit: 1, count: 240, share: 26.7, expected: 30.1 },
    { digit: 2, count: 150, share: 16.7, expected: 17.6 },
    { digit: 3, count: 110, share: 12.2, expected: 12.5 },
    { digit: 4, count: 180, share: 20, expected: 9.7 },
    { digit: 5, count: 70, share: 7.8, expected: 7.9 },
    { digit: 6, count: 50, share: 5.6, expected: 6.7 },
    { digit: 7, count: 40, share: 4.4, expected: 5.8 },
    { digit: 8, count: 30, share: 3.3, expected: 5.1 },
    { digit: 9, count: 60, share: 6.7, expected: 4.6 },
  ],
};

describe('labels', () => {
  it('names each reason and keeps one it does not know', () => {
    expect(kindLabel('duplicate')).toBe('Posted twice');
    expect(kindLabel('unusual_amount')).toBe('Unusual amount');
    expect(kindLabel('backdated')).toBe('Entered late');
    expect(kindLabel('a_future_check')).toBe('a_future_check');
  });

  it('grades by severity', () => {
    expect(severityCopy('high')).toEqual({ label: 'Look first', tone: 'bad' });
    expect(severityCopy('medium').tone).toBe('warn');
    expect(severityCopy('something')).toEqual({ label: 'Minor', tone: 'muted' });
  });

  it('names journals and windows', () => {
    expect(journalName({ number: 'JV-0042' })).toBe('JV-0042');
    expect(journalName({ number: '' })).toBe('Unnumbered journal');
    expect(reviewWindowLabel('30')).toBe('30 days');
    expect(reviewWindowLabel('90')).toBe('3 months');
    expect(reviewWindowLabel('365')).toBe('12 months');
  });

  it('counts the reasons, the most frequent first', () => {
    expect(kindCounts({ backdated: 1, duplicate: 4, round_amount: 0, unusual_amount: 1 })).toEqual([
      { kind: 'duplicate', count: 4 },
      { kind: 'backdated', count: 1 },
      { kind: 'unusual_amount', count: 1 },
    ]);
    expect(kindCounts({})).toEqual([]);
  });
});

describe('fetchLedgerReview', () => {
  it('asks for the window as a number of days', async () => {
    call.mockResolvedValue({ flags: [] });
    await fetchLedgerReview(30);
    expect(call).toHaveBeenCalledWith('getLedgerAnomalies', { days: 30 }, undefined);
  });
});

describe('first digits', () => {
  it('says how the test came out', () => {
    expect(conformityCopy(null).label).toBe('Too few amounts');
    expect(conformityCopy({ ...test, conformity: 'close' })).toMatchObject({
      label: 'As expected',
      tone: 'good',
    });
    expect(conformityCopy({ ...test, conformity: 'marginal' }).tone).toBe('warn');
    expect(conformityCopy(test)).toMatchObject({ label: 'Unusual', tone: 'bad' });
  });

  it('picks out the digits that lead too often', () => {
    expect(digitsThatStandOut(test).map((digit) => digit.digit)).toEqual([4, 9]);
    expect(digitsThatStandOut(null)).toEqual([]);
    expect(digitList(digitsThatStandOut(test))).toBe('4 and 9');
    expect(digitList(test.digits.slice(0, 3))).toBe('1, 2 and 3');
    expect(digitList(test.digits.slice(0, 1))).toBe('1');
    expect(digitList([])).toBe('');
  });
});

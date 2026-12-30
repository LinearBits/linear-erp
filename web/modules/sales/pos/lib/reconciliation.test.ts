import { describe, expect, it } from 'vitest';
import { matchesFilter, matchRate, reconRow, summarizeRecon } from './reconciliation';

const snapshot = (payload: Record<string, unknown>, extra: Record<string, unknown> = {}) => ({
  id: 'snap',
  snapshot_date: '2026-11-27',
  session_id: 'sess',
  register_id: 'reg',
  total_sales: 500,
  total_refunds: 20,
  total_cash: 300,
  total_card: 200,
  raw_payload: payload,
  ...extra,
});

describe('reconRow', () => {
  it('reads earlier expected cash fields and keeps blank amounts uncounted', () => {
    const row = reconRow(snapshot({ expected_cash: 20, closing_balance: ' ', variance: 0 }), 'USD');
    expect(row).toMatchObject({ expected: 20, counted: null, variance: null, status: 'uncounted' });
  });
  it('reads the count and difference a close saved', () => {
    const row = reconRow(
      snapshot({
        session_number: 'S-12',
        register_name: 'Front',
        cashier_name: 'Mona',
        expected_balance: 400,
        closing_balance: 395,
        variance: -5,
      }),
      'USD',
    );
    expect(row).toMatchObject({
      day: '2026-11-27',
      sessionNumber: 'S-12',
      registerName: 'Front',
      expected: 400,
      counted: 395,
      variance: -5,
      status: 'variance',
    });
  });

  it('treats a sub-cent difference as balanced', () => {
    const row = reconRow(
      snapshot({ expected_balance: 100, closing_balance: 100.004, variance: 0.004 }),
      'USD',
    );
    expect(row.status).toBe('matched');
  });

  it('never reads an uncounted drawer as a count of zero', () => {
    const row = reconRow(
      snapshot({
        expected_balance: 250,
        closing_balance: null,
        variance: null,
        drawer_uncounted: true,
      }),
      'USD',
    );
    expect(row).toMatchObject({
      counted: null,
      variance: null,
      status: 'uncounted',
      expected: 250,
    });
  });

  it('reads a payload stored as JSON text', () => {
    const row = reconRow(
      snapshot({}, { raw_payload: '{"expected_balance":10,"closing_balance":12,"variance":2}' }),
      'USD',
    );
    expect(row).toMatchObject({ counted: 12, variance: 2, status: 'variance' });
  });
});

describe('summarizeRecon', () => {
  const rows = [
    reconRow(snapshot({ expected_balance: 100, closing_balance: 100, variance: 0 }), 'USD'),
    reconRow(snapshot({ expected_balance: 100, closing_balance: 90, variance: -10 }), 'USD'),
    reconRow(snapshot({ expected_balance: 100, closing_balance: 104, variance: 4 }), 'USD'),
    reconRow(snapshot({ drawer_uncounted: true }), 'USD'),
  ];

  it('counts matched, short, over, and uncounted closes', () => {
    const summary = summarizeRecon(rows);
    expect(summary).toMatchObject({
      closes: 4,
      matched: 1,
      short: 1,
      over: 1,
      uncounted: 1,
      netVariance: -6,
      shortTotal: 10,
      overTotal: 4,
      sales: 2000,
    });
    expect(matchRate(summary)).toBeCloseTo(1 / 3);
    expect(matchRate(summarizeRecon([]))).toBeNull();
  });

  it('filters by outcome', () => {
    expect(rows.filter((r) => matchesFilter(r, 'short'))).toHaveLength(1);
    expect(rows.filter((r) => matchesFilter(r, 'over'))).toHaveLength(1);
    expect(rows.filter((r) => matchesFilter(r, 'uncounted'))).toHaveLength(1);
    expect(rows.filter((r) => matchesFilter(r, 'all'))).toHaveLength(4);
  });
});

import { describe, expect, it } from 'vitest';
import {
  BOARD_FIGURES,
  BOARD_SORTS,
  boardTotals,
  effectiveRate,
  LEADERBOARD_CSV_HEADER,
  leaderboard,
  leaderboardCsvRows,
  payoutDue,
  payoutTotals,
  sortLeaderboard,
  totalPayoutDue,
} from './leaderboard';

const entries = [
  {
    employee_id: 'a',
    entry_type: 'sale',
    commission_amount: 10,
    commission_base: 200,
    status: 'paid',
  },
  {
    employee_id: 'a',
    entry_type: 'sale',
    commission_amount: 5,
    commission_base: 100,
    status: 'approved',
  },
  { employee_id: 'a', entry_type: 'return_clawback', commission_amount: -3, status: 'pending' },
  {
    employee_id: 'b',
    entry_type: 'sale',
    commission_amount: 20,
    commission_base: 400,
    status: 'pending',
  },
  { employee_id: 'b', entry_type: 'manual', commission_amount: -2, status: 'pending' },
  { employee_id: 'b', entry_type: 'sale', commission_amount: 99, status: 'voided' },
];

describe('commission leaderboard', () => {
  it('nets earnings, adjustments, and clawbacks per employee', () => {
    const rows = leaderboard(entries);
    expect(rows.map((r) => r.employeeId)).toEqual(['b', 'a']);
    expect(rows[0]).toMatchObject({ earned: 20, adjusted: -2, net: 18, pending: 18, sales: 1 });
    expect(rows[1]).toMatchObject({
      earned: 15,
      clawedBack: 3,
      net: 12,
      paid: 10,
      approved: 5,
      pending: -3,
    });
    expect(effectiveRate(rows[1]!)).toBeCloseTo(5);
  });

  it('counts an invoice as a sale and a credit note as a clawback', () => {
    const [row] = leaderboard([
      {
        employee_id: 'a',
        entry_type: 'invoice',
        commission_amount: 30,
        commission_base: 300,
        status: 'approved',
      },
      {
        employee_id: 'a',
        entry_type: 'credit_clawback',
        commission_amount: -10,
        status: 'pending',
      },
    ]);
    expect(row).toMatchObject({ earned: 30, base: 300, sales: 1, clawedBack: 10, net: 20 });
  });

  it('adds amounts without float drift, and leaves a plain zero when entries cancel out', () => {
    const drift = [10.1, 20.2, 0.1, 0.2].map((commission_amount) => ({
      employee_id: 'a',
      entry_type: 'sale',
      commission_amount,
      commission_base: commission_amount,
      status: 'approved',
    }));
    const [row] = leaderboard(drift);
    expect(row).toMatchObject({ earned: 30.6, net: 30.6, approved: 30.6, base: 30.6 });
    expect(leaderboardCsvRows([row!], (id) => id)[0]?.slice(4)).toEqual([
      30.6, 0, 0, 30.6, 0, 30.6, 0,
    ]);
    expect(boardTotals([row!, row!])).toMatchObject({ net: 61.2, approved: 61.2 });

    const [even] = leaderboard([
      { employee_id: 'b', entry_type: 'sale', commission_amount: 0.3, status: 'pending' },
      {
        employee_id: 'b',
        entry_type: 'return_clawback',
        commission_amount: -0.1,
        status: 'pending',
      },
      {
        employee_id: 'b',
        entry_type: 'return_clawback',
        commission_amount: -0.2,
        status: 'pending',
      },
    ]);
    expect(Object.is(even?.net, 0)).toBe(true);
    expect(Object.is(even?.pending, 0)).toBe(true);
    expect(Object.is(BOARD_FIGURES.clawedBack(row!), 0)).toBe(true);
  });

  it('counts a void clawback that gives a paid return clawback back as a credit', () => {
    const [row] = leaderboard([
      { employee_id: 'a', entry_type: 'sale', commission_amount: 10, status: 'voided' },
      { employee_id: 'a', entry_type: 'return_clawback', commission_amount: -4, status: 'paid' },
      { employee_id: 'a', entry_type: 'void_clawback', commission_amount: 4, status: 'pending' },
    ]);
    expect(row).toMatchObject({ clawedBack: 0, net: 0, paid: -4, pending: 4 });
  });

  it('pays out no negative balance: an adjustment taking back more waits for a later payout', () => {
    const owed = leaderboard([
      { employee_id: 'a', entry_type: 'sale', commission_amount: 100, status: 'approved' },
      { employee_id: 'a', entry_type: 'manual', commission_amount: -15, status: 'approved' },
      { employee_id: 'b', entry_type: 'manual', commission_amount: -40, status: 'approved' },
    ]);
    expect(owed.map((row) => [row.employeeId, row.adjusted, row.approved, payoutDue(row)])).toEqual(
      [
        ['a', -15, 85, 85],
        ['b', -40, -40, 0],
      ],
    );
    // The balance still adds up signed; the payout does not net b against a.
    expect(boardTotals(owed)).toMatchObject({ adjusted: -55, approved: 45, net: 45 });
    expect(totalPayoutDue(owed)).toBe(85);
  });

  it('totals payouts and counts statuses', () => {
    const totals = payoutTotals(leaderboard(entries), entries);
    expect(totals).toMatchObject({ pending: 15, approved: 5, paid: 10, clawedBack: 3, net: 30 });
    expect(totals.counts).toEqual({ pending: 3, approved: 1, paid: 1, voided: 1 });
  });

  it('exports the leaderboard as CSV rows matching the header', () => {
    const csv = leaderboardCsvRows(leaderboard(entries), (id) => `Emp ${id}`);
    expect(csv).toHaveLength(2);
    expect(csv[0]).toHaveLength(LEADERBOARD_CSV_HEADER.length);
    expect(csv[0]).toEqual(['Emp b', 1, 400, 5, 20, 0, -2, 18, 18, 0, 0]);
    expect(csv[1]?.slice(0, 4)).toEqual(['Emp a', 2, 300, 5]);
  });

  it('adds the whole board up into one row', () => {
    const total = boardTotals(leaderboard(entries));
    expect(total).toMatchObject({
      employeeId: '',
      earned: 35,
      clawedBack: 3,
      adjusted: -2,
      net: 30,
      base: 700,
      sales: 3,
      pending: 15,
      approved: 5,
      paid: 10,
    });
    expect(effectiveRate(total)).toBeCloseTo(5);
  });

  it('sorts the board by name, figure, or rate, and leaves it ranked for an unknown key', () => {
    const rows = leaderboard(entries);
    const names = new Map([
      ['a', 'Zoe'],
      ['b', 'Ana'],
    ]);
    const nameOf = (id: string) => names.get(id) ?? id;
    const ids = (sort: string) => sortLeaderboard(rows, sort, nameOf).map((r) => r.employeeId);
    expect(ids('employee')).toEqual(['b', 'a']);
    expect(ids('-employee')).toEqual(['a', 'b']);
    expect(ids('net')).toEqual(['a', 'b']);
    expect(ids('-net')).toEqual(['b', 'a']);
    expect(ids('clawedBack')).toEqual(['a', 'b']);
    expect(ids('-sales')).toEqual(['a', 'b']);
    expect(ids('-rate')).toEqual(['b', 'a']);
    expect(ids('nonsense')).toEqual(['b', 'a']);
    expect(BOARD_SORTS).toContain('-net');
    expect(BOARD_SORTS).toContain('employee');
  });

  it('puts an employee with no sales base last whichever way the rate sorts', () => {
    const rows = leaderboard([
      ...entries,
      { employee_id: 'c', entry_type: 'manual', commission_amount: 40, status: 'pending' },
    ]);
    const ids = (sort: string) => sortLeaderboard(rows, sort, (id) => id).map((r) => r.employeeId);
    expect(ids('-net')[0]).toBe('c');
    expect(ids('rate')).toEqual(['b', 'a', 'c']);
    expect(ids('-rate')).toEqual(['b', 'a', 'c']);
  });
});

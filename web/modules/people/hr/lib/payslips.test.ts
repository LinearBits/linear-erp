import { describe, expect, it } from 'vitest';
import { latestIssuedPayslip, readMyPayslips, statementRows, yearPayTotals } from './payslips';

describe('payslips', () => {
  const read = readMyPayslips({
    year: 2026,
    payslips: [
      {
        id: 'p1',
        period_start: '2026-10-01',
        period_end: '2026-10-31',
        status: 'paid',
        currency: 'EGP',
        totals: { gross: 1000, tax: 100, deductions: 50, net: 850, employer_contributions: 70 },
        lines: [
          { line_type: 'base', name: 'Salary', amount: 900 },
          { line_type: 'earning', name: 'Transport', amount: 150 },
          { line_type: 'unpaid_leave', name: '', amount: 50 },
          { line_type: 'deduction', name: 'Loan', amount: 50 },
          { line_type: 'tax', name: '', amount: 100 },
          { line_type: 'employer_contribution', name: 'Social insurance', amount: 70 },
        ],
      },
    ],
    year_to_date: { gross: 1000, net: 850 },
  });
  it('reads the year', () => {
    expect(read.payslips).toHaveLength(1);
    expect(read.yearToDate.net).toBe(850);
    expect(read.payslips[0]!.totals.employer).toBe(70);
  });
  it('lays a payslip out top to bottom', () => {
    const rows = statementRows(read.payslips[0]!);
    expect(rows.map((r) => [r.label, r.amount])).toEqual([
      ['Base pay', 900],
      ['Transport', 150],
      ['Unpaid leave', -50],
      ['Gross pay', 1000],
      ['Loan', -50],
      ['Income tax', -100],
      ['Net pay', 850],
      ['Social insurance', 70],
    ]);
  });
  it('falls back to the totals without lines', () => {
    const rows = statementRows({ ...read.payslips[0]!, lines: [] });
    expect(rows.map((r) => r.label)).toEqual(['Gross pay', 'Income tax', 'Deductions', 'Net pay']);
  });
});

describe('latestIssuedPayslip', () => {
  it('skips a draft and a cancelled payslip for the newest approved or paid one', () => {
    const rows = [
      { id: 'p4', status: 'draft', net_pay: 1 },
      { id: 'p3', status: 'cancelled', net_pay: 2 },
      { id: 'p2', status: 'finalized', net_pay: 3 },
      { id: 'p1', status: 'paid', net_pay: 4 },
    ];
    expect(latestIssuedPayslip(rows)?.id).toBe('p2');
    expect(latestIssuedPayslip(rows.slice(0, 2))).toBeUndefined();
  });
});

describe('yearPayTotals', () => {
  const weekly = (week: number, status = 'paid') => ({
    period_end: `2026-${String(Math.ceil(week / 4.4) || 1).padStart(2, '0')}-0${(week % 7) + 1}`,
    status,
    gross_pay: 100,
    tax_amount: 10,
    net_pay: 90,
  });

  it('sums every issued payslip of the year, past the 24 a monthly year has', () => {
    const rows = Array.from({ length: 40 }, (_, i) => weekly(40 - i));
    rows.push({ ...weekly(1), status: 'draft' });
    rows.push({ ...weekly(1), period_end: '2025-12-31' });
    const totals = yearPayTotals(rows, '2026', 60);
    expect(totals).toEqual({ issued: 40, gross: 4000, tax: 400, net: 3600, partial: false });
  });

  it('flags totals cut short when the read stopped inside the year', () => {
    const rows = Array.from({ length: 5 }, (_, i) => weekly(10 - i));
    expect(yearPayTotals(rows, '2026', 5).partial).toBe(true);
    expect(
      yearPayTotals(
        [...rows.slice(0, 4), weekly(1, 'paid')].map((r, i) =>
          i === 4 ? { ...r, period_end: '2025-12-26' } : r,
        ),
        '2026',
        5,
      ).partial,
    ).toBe(false);
  });
});

it('uses issued totals and employee labels without exposing administrative details', () => {
  const rows = statementRows({
    totals: { gross: 950, net: 800, tax: 120, deductions: 30, employer: 90 },
    lines: [
      { type: 'tax', name: 'Internal tax rate', amount: -120 },
      { type: 'employer_contribution', name: 'Pension', amount: 90 },
      { type: 'base', name: 'Base', amount: 1000 },
      { type: 'unpaid_leave', name: 'Private payroll detail', amount: 45 },
      { type: 'benefit_post_tax', name: 'Internal benefit plan', amount: 30 },
    ],
  });
  expect(rows.map((r) => [r.key, r.section, r.label, r.amount])).toEqual([
    ['e2', 'earnings', 'Base pay', 1000],
    ['e3', 'earnings', 'Unpaid leave', -45],
    ['gross', 'earnings', 'Gross pay', 950],
    ['d0', 'deductions', 'Income tax', -120],
    ['d4', 'deductions', 'Benefits', -30],
    ['net', 'deductions', 'Net pay', 800],
    ['r1', 'employer', 'Pension', 90],
  ]);
});

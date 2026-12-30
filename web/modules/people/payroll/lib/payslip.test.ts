import { describe, expect, it } from 'vitest';
import { formatPercent } from '@erp/kit/format';
import { sortRowsBy } from '@erp/kit/sort';
import {
  bankFileRows,
  payDetailRows,
  payslipDifference,
  runDifferences,
  payslipRows,
  payslipSections,
  payslipStatusOption,
  payslipSummaryRows,
  readBankFile,
  runEmployerCost,
  RUN_PAYSLIP_SORT,
  sumRunPayslips,
  toPayslipLine,
  visibleRunPayslips,
} from './payslip';

const lines = [
  { id: 't', line_type: 'tax', name: 'Income tax', amount: 150, sort_order: 5 },
  { id: 'b', line_type: 'base', name: 'Base pay', amount: 1000, sort_order: 1 },
  { id: 'o', line_type: 'earning', name: 'Overtime (5 h at 1.5×)', amount: 75, sort_order: 2 },
  {
    id: 'u',
    line_type: 'unpaid_leave',
    name: 'Unpaid leave (1 days)',
    amount: '45',
    sort_order: 3,
  },
  { id: 'p', line_type: 'benefit_pre_tax', name: 'Health', amount: 30, sort_order: 4 },
  { id: 'e', line_type: 'employer_benefit', name: 'Health', amount: 60, sort_order: 6 },
  {
    id: 'c',
    line_type: 'employer_contribution',
    name: 'Social insurance',
    amount: 90,
    sort_order: 7,
  },
].map((r, i) => toPayslipLine(r, i));

describe('payslipRows', () => {
  const rows = payslipRows({ gross: 1030, net: 850 }, lines);

  it('lists earnings, then the gross, deductions, the net, and the employer’s share', () => {
    expect(rows.map((r) => [r.section, r.label, r.amount, r.total])).toEqual([
      ['earnings', 'Base pay', 1000, false],
      ['earnings', 'Overtime (5 h at 1.5×)', 75, false],
      ['earnings', 'Unpaid leave (1 days)', -45, false],
      ['earnings', 'Gross pay', 1030, true],
      ['deductions', 'Benefits (pre-tax)', -30, false],
      ['deductions', 'Income tax', -150, false],
      ['deductions', 'Net pay', 850, true],
      ['employer', 'Employer benefit contribution', 60, false],
      ['employer', 'Social insurance', 90, false],
    ]);
  });

  it('groups the rows into one run per section', () => {
    expect(payslipSections(rows).map((g) => [g.section, g.rows.length])).toEqual([
      ['earnings', 4],
      ['deductions', 3],
      ['employer', 2],
    ]);
    expect(payslipSections([])).toEqual([]);
  });

  it('reads string amounts and missing fields safely', () => {
    expect(toPayslipLine({ amount: 'x' }, 3)).toMatchObject({ id: 'line-3', amount: 0, type: '' });
  });
});

describe('payslipSummaryRows', () => {
  it('includes other deductions without repeating benefit deductions', () => {
    const rows = payslipSummaryRows({
      gross_pay: 1000,
      total_deductions: 120,
      benefit_deduction_pre_tax: 20,
      benefit_deduction_post_tax: 10,
      tax_amount: 80,
      net_pay: 800,
    });
    expect(rows.find((row) => row.label === 'Other deductions')?.amount).toBe(-90);
  });

  it('keeps extra earnings and avoids a rounding remainder on benefit deductions', () => {
    const rows = payslipSummaryRows({
      currency: 'USD',
      gross_pay: 1000,
      base_salary: 900,
      total_earnings: 100,
      total_deductions: 0.3,
      benefit_deduction_pre_tax: 0.1,
      benefit_deduction_post_tax: 0.2,
      net_pay: 999.7,
    });
    expect(rows.find((row) => row.label === 'Other earnings')?.amount).toBe(100);
    expect(rows.some((row) => row.label === 'Other deductions')).toBe(false);
  });

  it('falls back to the payslip’s own columns, skipping zero lines', () => {
    const rows = payslipSummaryRows({
      base_salary: 1000,
      gross_pay: 1000,
      tax_amount: 100,
      net_pay: 900,
      employer_contributions: 0,
    });
    expect(rows.map((r) => [r.label, r.amount])).toEqual([
      ['Base pay', 1000],
      ['Gross pay', 1000],
      ['Income tax', -100],
      ['Net pay', 900],
    ]);
  });
});

describe('run payslips', () => {
  const slips = [
    { id: '1', employee_name: 'Zed', status: 'draft' },
    { id: '2', employee_name: 'Amy', status: 'cancelled' },
    { id: '3', employee_name: 'Bo', status: 'draft' },
  ];

  it('hides cancelled payslips of a live run, sorted by name', () => {
    expect(visibleRunPayslips(slips, 'calculated').map((s) => s.id)).toEqual(['3', '1']);
  });

  it('keeps every payslip of a cancelled run', () => {
    expect(visibleRunPayslips(slips, 'cancelled').map((s) => s.id)).toEqual(['2', '3', '1']);
  });

  it('shows the cancelled payslips of a live run on request', () => {
    expect(visibleRunPayslips(slips, 'calculated', true).map((s) => s.id)).toEqual(['2', '3', '1']);
  });

  it('adds employer contributions and benefits', () => {
    expect(
      runEmployerCost({ total_employer_contributions: '40.5', total_employer_benefits: 9.5 }),
    ).toBe(50);
  });

  it('labels statuses, including unknown ones', () => {
    expect(payslipStatusOption('finalized').label).toBe('Approved');
    expect(payslipStatusOption('odd')).toMatchObject({ label: 'odd', tone: 'neutral' });
  });
});

describe('bank file', () => {
  it('reads transfers and builds CSV rows', () => {
    const file = readBankFile({
      run_number: 'PR-1',
      pay_date: '2026-11-30T00:00:00Z',
      currency: 'EGP',
      transfers: [
        {
          employee_id: 'e1',
          employee_name: 'Amy',
          bank_name: 'NBE',
          bank_account_number: 'EG12',
          amount: 900,
          reference: 'PR-1 Amy',
        },
        null,
      ],
      without_account: [{ employee_id: 'e2', employee_name: 'Bo', amount: 800 }],
      total: 1700,
    });
    expect(file.payDate).toBe('2026-11-30');
    expect(file.transfers).toHaveLength(1);
    expect(file.withoutAccount[0]).toMatchObject({ name: 'Bo', amount: 800, account: '' });
    expect(bankFileRows(file)).toEqual([['Amy', 'NBE', 'EG12', 900, 'EGP', 'PR-1 Amy']]);
  });

  it('survives an empty answer', () => {
    expect(readBankFile(null)).toMatchObject({ transfers: [], withoutAccount: [], total: 0 });
  });
});

describe('payDetailRows', () => {
  const money = (value: number) => `£${value}`;

  it('shows the payslip’s own figures and the tax share of taxable pay', () => {
    expect(
      payDetailRows(
        { base_salary: 3000, total_earnings: '3100', taxable_pay: 2500, tax_amount: 250 },
        money,
      ),
    ).toEqual([
      { label: 'Base salary', value: '£3000' },
      { label: 'Earnings on top of base', value: '£3100' },
      { label: 'Taxable pay', value: '£2500' },
      { label: 'Tax on taxable pay', value: formatPercent(10) },
    ]);
  });

  it('shows a dash for a figure the payslip does not carry, never a zero', () => {
    const rows = payDetailRows({ base_salary: null, total_earnings: '', tax_amount: 40 }, money);
    expect(rows.map((row) => row.value)).toEqual(['—', '—', '—', '—']);
  });

  it('keeps a real zero', () => {
    expect(payDetailRows({ base_salary: 0 }, money)[0]).toEqual({
      label: 'Base salary',
      value: '£0',
    });
  });
});

describe('payroll comparison', () => {
  it('compares gross less deductions and tax in the actual currency minor units', () => {
    const slip = { gross_pay: '1.125', total_deductions: 0.101, tax_amount: 0.2, net_pay: 0.824 };
    expect(payslipDifference(slip, 'KWD')).toBe(0);
    expect(payslipDifference({ ...slip, net_pay: 0.823 }, 'KWD')).toBe(-0.001);
    expect(payslipDifference({ ...slip, tax_amount: null }, 'KWD')).toBeNull();
    expect(
      payslipDifference(
        { gross_pay: 0.3, total_deductions: 0.1, tax_amount: 0.2, net_pay: 0 },
        'USD',
      ),
    ).toBe(0);
    expect(
      payslipDifference(
        { gross_pay: 500, total_deductions: 50, tax_amount: 20, net_pay: 430 },
        'JPY',
      ),
    ).toBe(0);
    expect(
      runDifferences(
        { total_gross: 1.125, total_deductions: 0.101, total_tax: 0.2, total_net: 0.825 },
        [slip],
        'KWD',
      ),
    ).toEqual({ gross: 0, deductions: 0, tax: 0, net: -0.001 });
  });
});

describe('RUN_PAYSLIP_SORT', () => {
  const named = [
    { id: 'a', employee_name: 'Ana', gross_pay: 900, net_pay: '700' },
    { id: 'b', employee_name: 'Bo', gross_pay: 1200, net_pay: 950 },
    { id: 'c', employee_name: 'Cy', gross_pay: 900, net_pay: 720 },
  ];
  const ids = (rows: readonly { readonly id?: unknown }[]) => rows.map((r) => r.id);

  it('orders by a figure either way, ties keeping their order', () => {
    expect(ids(sortRowsBy(named, 'net', RUN_PAYSLIP_SORT))).toEqual(['a', 'c', 'b']);
    expect(ids(sortRowsBy(named, '-gross', RUN_PAYSLIP_SORT))).toEqual(['b', 'a', 'c']);
  });

  it('orders the employee column by name', () => {
    expect(ids(sortRowsBy(named, 'employee', RUN_PAYSLIP_SORT))).toEqual(['a', 'b', 'c']);
    expect(ids(sortRowsBy(named, '-employee', RUN_PAYSLIP_SORT))).toEqual(['c', 'b', 'a']);
  });

  it('adds up the listed figures', () => {
    expect(
      sumRunPayslips([
        { gross_pay: 900, total_deductions: '50', tax_amount: 100, net_pay: 750 },
        { gross_pay: '1200.5', total_deductions: 0, tax_amount: 'x', net_pay: 1000 },
      ]),
    ).toEqual({ gross: 2100.5, deductions: 50, tax: 100, net: 1750 });
  });
});

it('retains payroll identifiers, sort order and issued totals across all sections', () => {
  const rows = payslipRows(
    { gross: 950, net: 800 },
    [
      { id: 'benefit', line_type: 'benefit_post_tax', amount: 30, sort_order: 5 },
      {
        id: 'pension',
        line_type: 'employer_contribution',
        name: 'Pension',
        amount: 90,
        sort_order: 2,
      },
      { id: 'base', line_type: 'base', amount: 1000, sort_order: 3 },
      {
        id: 'leave',
        line_type: 'unpaid_leave',
        name: 'Unpaid leave (1 day)',
        amount: 45,
        sort_order: 4,
      },
      { id: 'tax', line_type: 'tax', amount: -120, sort_order: 1 },
    ].map(toPayslipLine),
  );
  expect(rows.map((r) => [r.key, r.section, r.label, r.amount])).toEqual([
    ['base', 'earnings', 'Base pay', 1000],
    ['leave', 'earnings', 'Unpaid leave (1 day)', -45],
    ['gross', 'earnings', 'Gross pay', 950],
    ['tax', 'deductions', 'Income tax', -120],
    ['benefit', 'deductions', 'Benefits', -30],
    ['net', 'deductions', 'Net pay', 800],
    ['pension', 'employer', 'Pension', 90],
  ]);
});

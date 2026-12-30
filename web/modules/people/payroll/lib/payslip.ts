import {
  buildPayslipStatement,
  type PayslipSection,
  type StatementRow as PayslipRow,
} from '@erp/kit/payslipStatement';
import type { ErpFieldOption, ErpRecord } from '@erp/kit/entity';
import { currencyMinorUnits, formatPercent } from '@erp/kit/format';
import { num, text } from './values';

/**
 * A payslip as its employee reads it (linear-erp `payslipRows`): what it pays
 * up to the gross (unpaid leave taken off), what comes off it down to the
 * net, and what the employer pays on top. Also the run screen's reading of
 * its payslips and bank file.
 */

/** Payslip statuses ("finalized" = its run was approved). Only payroll moves them. */
export const PAYSLIP_STATUS: readonly ErpFieldOption[] = [
  { value: 'draft', label: 'Draft', tone: 'neutral', selectable: false },
  { value: 'finalized', label: 'Approved', tone: 'accent', selectable: false },
  { value: 'paid', label: 'Paid', tone: 'good', selectable: false },
  { value: 'cancelled', label: 'Cancelled', tone: 'bad', selectable: false },
];

export function payslipStatusOption(status: unknown): ErpFieldOption {
  const value = typeof status === 'string' ? status : '';
  return (
    PAYSLIP_STATUS.find((o) => o.value === value) ?? {
      value,
      label: value || 'Draft',
      tone: 'neutral',
    }
  );
}

export const PAYSLIP_LINE_FIELDS = [
  'id',
  'name',
  'line_type',
  'amount',
  'is_taxable',
  'sort_order',
] as const;

interface PayslipLine {
  readonly id: string;
  readonly name: string;
  readonly type: string;
  readonly amount: number;
  readonly taxable: boolean;
  readonly order: number;
}

export function toPayslipLine(record: ErpRecord, index = 0): PayslipLine {
  return {
    id: text(record.id) || `line-${index}`,
    name: text(record['name']),
    type: text(record['line_type']),
    amount: num(record['amount']),
    taxable: record['is_taxable'] === true,
    order: num(record['sort_order']),
  };
}

export type { StatementRow as PayslipRow } from '@erp/kit/payslipStatement';

/** The statement's section headings, on screen and in print. */
export const PAYSLIP_SECTION_TITLES: Readonly<Record<PayslipSection, string>> = {
  earnings: 'Earnings',
  deductions: 'Deductions',
  employer: 'Paid by the employer',
};

/**
 * The statement's rows from the payslip's lines, in the order payroll wrote
 * them. Gross and net are the payslip's own totals, not re-added lines.
 */
export function payslipRows(
  payslip: { readonly gross: number; readonly net: number },
  lines: readonly PayslipLine[],
): PayslipRow[] {
  const ordered = [...lines].sort((a, b) => a.order - b.order);
  return buildPayslipStatement(payslip, ordered);
}

/** The statement's rows in runs of one section each, in order, for one heading per run. */
export function payslipSections(
  rows: readonly PayslipRow[],
): { readonly section: PayslipSection; readonly rows: readonly PayslipRow[] }[] {
  const groups: { section: PayslipSection; rows: PayslipRow[] }[] = [];
  for (const row of rows) {
    const last = groups[groups.length - 1];
    if (last && last.section === row.section) last.rows.push(row);
    else groups.push({ section: row.section, rows: [row] });
  }
  return groups;
}

/**
 * Rows from the payslip's own columns, for a payslip whose lines could not be
 * read (or an old one written before lines): the same shape, fewer details.
 */
export function payslipSummaryRows(record: ErpRecord): PayslipRow[] {
  const totals = { gross: num(record['gross_pay']), net: num(record['net_pay']) };
  const scale = 10 ** currencyMinorUnits(text(record['currency']));
  const otherDeductions =
    ((minor(record['total_deductions'], scale) ?? 0) -
      (minor(record['benefit_deduction_pre_tax'], scale) ?? 0) -
      (minor(record['benefit_deduction_post_tax'], scale) ?? 0)) /
    scale;
  const lines = [
    { id: 'base', type: 'base', amount: num(record['base_salary']) },
    {
      id: 'earnings',
      type: 'earning',
      name: 'Other earnings',
      amount: num(record['total_earnings']),
    },
    {
      id: 'leave',
      type: 'unpaid_leave',
      name: 'Unpaid days',
      amount: num(record['unpaid_leave_deduction']),
    },
    { id: 'pre', type: 'benefit_pre_tax', amount: num(record['benefit_deduction_pre_tax']) },
    { id: 'post', type: 'benefit_post_tax', amount: num(record['benefit_deduction_post_tax']) },
    {
      id: 'other',
      type: 'deduction',
      name: 'Other deductions',
      amount: Math.max(0, otherDeductions),
    },
    { id: 'tax', type: 'tax', amount: num(record['tax_amount']) },
    {
      id: 'employer',
      type: 'employer_contribution',
      name: 'Employer contributions',
      amount: num(record['employer_contributions']),
    },
    {
      id: 'employer-benefit',
      type: 'employer_benefit',
      amount: num(record['employer_benefit_contribution']),
    },
  ];
  return buildPayslipStatement(
    totals,
    lines.filter((line) => line.amount !== 0),
  );
}

interface PayDetail {
  readonly label: string;
  readonly value: string;
}

/**
 * The figures behind the statement that it does not list itself: base salary,
 * the earnings on top of base and taxable pay ('—' when the payslip carries
 * none), and the tax as a share of taxable pay.
 */
export function payDetailRows(record: ErpRecord, money: (value: number) => string): PayDetail[] {
  const figure = (key: string) => {
    const value = record[key];
    return value === null || value === undefined || value === '' ? '—' : money(num(value));
  };
  const taxable = num(record['taxable_pay']);
  return [
    { label: 'Base salary', value: figure('base_salary') },
    { label: 'Earnings on top of base', value: figure('total_earnings') },
    { label: 'Taxable pay', value: figure('taxable_pay') },
    {
      label: 'Tax on taxable pay',
      value: taxable > 0 ? formatPercent((num(record['tax_amount']) / taxable) * 100) : '—',
    },
  ];
}

/**
 * A cancelled run keeps its cancelled payslips; a live run shows the live
 * ones (or every one, with `includeCancelled`), by name.
 */
export function visibleRunPayslips(
  slips: readonly ErpRecord[],
  runStatus: string,
  includeCancelled = false,
): ErpRecord[] {
  return slips
    .filter(
      (slip) => includeCancelled || runStatus === 'cancelled' || slip['status'] !== 'cancelled',
    )
    .sort((a, b) => text(a['employee_name']).localeCompare(text(b['employee_name'])));
}

const SLIP_FIGURES = {
  gross: 'gross_pay',
  deductions: 'total_deductions',
  tax: 'tax_amount',
  net: 'net_pay',
} as const;

type SlipFigure = keyof typeof SLIP_FIGURES;
const FIGURES = Object.keys(SLIP_FIGURES) as SlipFigure[];
const RUN_FIGURES: Readonly<Record<SlipFigure, string>> = {
  gross: 'total_gross',
  deductions: 'total_deductions',
  tax: 'total_tax',
  net: 'total_net',
};

function minor(value: unknown, scale: number): number | null {
  if (typeof value !== 'number' && !(typeof value === 'string' && value.trim())) return null;
  const rounded = Math.round(Number(value) * scale);
  return Number.isSafeInteger(rounded) ? rounded : null;
}

/** All four amounts are rounded separately by payroll before the net is calculated. */
export function payslipDifference(slip: ErpRecord, currency: string | undefined): number | null {
  const scale = 10 ** currencyMinorUnits(currency);
  const gross = minor(slip['gross_pay'], scale);
  const tax = minor(slip['tax_amount'], scale);
  const deductions = minor(slip['total_deductions'], scale);
  const net = minor(slip['net_pay'], scale);
  if (gross === null || tax === null || deductions === null || net === null) return null;
  const difference = net - (gross - deductions - tax);
  return Number.isSafeInteger(difference) ? difference / scale : null;
}

/** Compare the run to its complete, live payslips. Missing fields are unknown, not zero. */
export function runDifferences(
  run: ErpRecord,
  slips: readonly ErpRecord[],
  currency: string | undefined,
): Readonly<Record<SlipFigure, number>> | null {
  const scale = 10 ** currencyMinorUnits(currency);
  const differences: Record<SlipFigure, number> = { gross: 0, deductions: 0, tax: 0, net: 0 };
  for (const key of FIGURES) {
    const expected = minor(run[RUN_FIGURES[key]], scale);
    if (expected === null) return null;
    let total = 0;
    for (const slip of slips) {
      const amount = minor(slip[SLIP_FIGURES[key]], scale);
      if (amount === null) return null;
      total += amount;
      if (!Number.isSafeInteger(total)) return null;
    }
    if (!Number.isSafeInteger(total - expected)) return null;
    differences[key] = (total - expected) / scale;
  }
  return differences;
}

/** What each sortable column of a run's payslips sorts by, for `sortRowsBy`. */
export const RUN_PAYSLIP_SORT: Readonly<Record<string, (slip: ErpRecord) => string | number>> = {
  employee: (slip) => text(slip['employee_name']),
  gross: (slip) => num(slip[SLIP_FIGURES.gross]),
  deductions: (slip) => num(slip[SLIP_FIGURES.deductions]),
  tax: (slip) => num(slip[SLIP_FIGURES.tax]),
  net: (slip) => num(slip[SLIP_FIGURES.net]),
};

/** The gross, deductions, tax, and net of `slips` added up. */
export function sumRunPayslips(
  slips: readonly ErpRecord[],
  currency?: string,
): Readonly<Record<SlipFigure, number>> {
  const scale = 10 ** currencyMinorUnits(currency);
  const totals: Record<SlipFigure, number> = { gross: 0, deductions: 0, tax: 0, net: 0 };
  for (const slip of slips) {
    for (const key of FIGURES) totals[key] += minor(slip[SLIP_FIGURES[key]], scale) ?? 0;
  }
  for (const key of FIGURES) totals[key] /= scale;
  return totals;
}

/** What a run costs the employer on top of gross pay. */
export function runEmployerCost(run: ErpRecord): number {
  return num(run['total_employer_contributions']) + num(run['total_employer_benefits']);
}

export interface BankTransfer {
  readonly payslipId: string;
  readonly employeeId: string;
  readonly name: string;
  readonly bank: string;
  readonly account: string;
  readonly amount: number;
  readonly reference: string;
}

export interface BankFile {
  readonly runNumber: string;
  readonly payDate: string;
  readonly currency: string;
  readonly transfers: readonly BankTransfer[];
  readonly withoutAccount: readonly BankTransfer[];
  readonly total: number;
}

function toTransfer(raw: unknown): BankTransfer | null {
  if (!raw || typeof raw !== 'object') return null;
  const row = raw as Record<string, unknown>;
  return {
    payslipId: text(row['payslip_id']),
    employeeId: text(row['employee_id']),
    name: text(row['employee_name']) || 'Employee',
    bank: text(row['bank_name']),
    account: text(row['bank_account_number']),
    amount: num(row['amount']),
    reference: text(row['reference']),
  };
}

function transfers(value: unknown): BankTransfer[] {
  return Array.isArray(value)
    ? value.map(toTransfer).filter((t): t is BankTransfer => t !== null)
    : [];
}

/** `getPayrollBankFile`'s answer, read defensively. */
export function readBankFile(raw: unknown): BankFile {
  const row = raw && typeof raw === 'object' ? (raw as Record<string, unknown>) : {};
  return {
    runNumber: text(row['run_number']),
    payDate: text(row['pay_date']).slice(0, 10),
    currency: text(row['currency']),
    transfers: transfers(row['transfers']),
    withoutAccount: transfers(row['without_account']),
    total: num(row['total']),
  };
}

export const BANK_FILE_HEADER = [
  'Employee',
  'Bank',
  'Account',
  'Amount',
  'Currency',
  'Reference',
] as const;

/** The bank file as CSV rows (one transfer each), for the bank's upload. */
export function bankFileRows(file: BankFile): (string | number)[][] {
  return file.transfers.map((t) => [
    t.name,
    t.bank,
    t.account,
    t.amount,
    file.currency,
    t.reference,
  ]);
}

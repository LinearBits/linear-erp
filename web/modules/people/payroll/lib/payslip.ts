import type { ErpFieldOption, ErpRecord } from '@erp/kit/entity';
import { formatPercent } from '@erp/kit/format';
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

/** Lines that come off the gross (tax included); unpaid leave comes off before the gross. */
const DEDUCTED = new Set([
  'unpaid_leave',
  'deduction',
  'benefit_pre_tax',
  'benefit_post_tax',
  'tax',
]);
const EMPLOYER = new Set(['employer_benefit', 'employer_contribution']);

/** The lines payroll names itself, in plain words; a salary component keeps the company's name. */
function lineLabel(line: PayslipLine): string {
  switch (line.type) {
    case 'base':
      return 'Base pay';
    case 'tax':
      return 'Income tax';
    case 'benefit_pre_tax':
      return 'Benefits (pre-tax)';
    case 'benefit_post_tax':
      return 'Benefits';
    case 'employer_benefit':
      return 'Employer benefit contribution';
    default:
      return line.name || 'Line';
  }
}

type PayslipSection = 'earnings' | 'deductions' | 'employer';

/** The statement's section headings, on screen and in print. */
export const PAYSLIP_SECTION_TITLES: Readonly<Record<PayslipSection, string>> = {
  earnings: 'Earnings',
  deductions: 'Deductions',
  employer: 'Paid by the employer',
};

export interface PayslipRow {
  readonly key: string;
  readonly section: PayslipSection;
  readonly label: string;
  /** Signed: what comes off is negative. */
  readonly amount: number;
  /** The gross and net totals. */
  readonly total: boolean;
}

/**
 * The statement's rows from the payslip's lines, in the order payroll wrote
 * them. Gross and net are the payslip's own totals, not re-added lines.
 */
export function payslipRows(
  payslip: { readonly gross: number; readonly net: number },
  lines: readonly PayslipLine[],
): PayslipRow[] {
  const ordered = [...lines].sort((a, b) => a.order - b.order);
  const pay = ordered.filter((l) => !EMPLOYER.has(l.type));
  const rows: PayslipRow[] = [];
  for (const line of pay) {
    if (DEDUCTED.has(line.type) && line.type !== 'unpaid_leave') continue;
    rows.push({
      key: line.id,
      section: 'earnings',
      label: lineLabel(line),
      amount: line.type === 'unpaid_leave' ? -Math.abs(line.amount) : line.amount,
      total: false,
    });
  }
  rows.push({
    key: 'gross',
    section: 'earnings',
    label: 'Gross pay',
    amount: payslip.gross,
    total: true,
  });
  for (const line of pay) {
    if (!DEDUCTED.has(line.type) || line.type === 'unpaid_leave') continue;
    rows.push({
      key: line.id,
      section: 'deductions',
      label: lineLabel(line),
      amount: -Math.abs(line.amount),
      total: false,
    });
  }
  rows.push({
    key: 'net',
    section: 'deductions',
    label: 'Net pay',
    amount: payslip.net,
    total: true,
  });
  for (const line of ordered) {
    if (!EMPLOYER.has(line.type)) continue;
    rows.push({
      key: line.id,
      section: 'employer',
      label: lineLabel(line),
      amount: line.amount,
      total: false,
    });
  }
  return rows;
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
  const rows: PayslipRow[] = [];
  const add = (key: string, section: PayslipSection, label: string, amount: number) => {
    if (amount !== 0) rows.push({ key, section, label, amount, total: false });
  };
  add('base', 'earnings', 'Base pay', num(record['base_salary']));
  add('leave', 'earnings', 'Unpaid leave', -Math.abs(num(record['unpaid_leave_deduction'])));
  rows.push({
    key: 'gross',
    section: 'earnings',
    label: 'Gross pay',
    amount: num(record['gross_pay']),
    total: true,
  });
  add(
    'pre',
    'deductions',
    'Benefits (pre-tax)',
    -Math.abs(num(record['benefit_deduction_pre_tax'])),
  );
  add('post', 'deductions', 'Benefits', -Math.abs(num(record['benefit_deduction_post_tax'])));
  add('tax', 'deductions', 'Income tax', -Math.abs(num(record['tax_amount'])));
  rows.push({
    key: 'net',
    section: 'deductions',
    label: 'Net pay',
    amount: num(record['net_pay']),
    total: true,
  });
  add('employer', 'employer', 'Employer contributions', num(record['employer_contributions']));
  add(
    'employer-benefit',
    'employer',
    'Employer benefit contribution',
    num(record['employer_benefit_contribution']),
  );
  return rows;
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

/** What each sortable column of a run's payslips sorts by, for `sortRowsBy`. */
export const RUN_PAYSLIP_SORT: Readonly<Record<string, (slip: ErpRecord) => string | number>> = {
  employee: (slip) => text(slip['employee_name']),
  gross: (slip) => num(slip[SLIP_FIGURES.gross]),
  deductions: (slip) => num(slip[SLIP_FIGURES.deductions]),
  tax: (slip) => num(slip[SLIP_FIGURES.tax]),
  net: (slip) => num(slip[SLIP_FIGURES.net]),
};

/** The gross, deductions, tax, and net of `slips` added up. */
export function sumRunPayslips(slips: readonly ErpRecord[]): Readonly<Record<SlipFigure, number>> {
  const totals: Record<SlipFigure, number> = { gross: 0, deductions: 0, tax: 0, net: 0 };
  for (const slip of slips) {
    for (const key of Object.keys(SLIP_FIGURES) as SlipFigure[])
      totals[key] += num(slip[SLIP_FIGURES[key]]);
  }
  return totals;
}

/** What a run costs the employer on top of gross pay. */
export function runEmployerCost(run: ErpRecord): number {
  return num(run['total_employer_contributions']) + num(run['total_employer_benefits']);
}

export interface BankTransfer {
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

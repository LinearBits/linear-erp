import { matchesQuery, num } from './values';

/**
 * `getPayrollYearSummary`: each employee's issued (finalized or paid)
 * payslips whose period ends in the year, summed; the company's totals too.
 * The figures behind year-end tax statements.
 */

export const FIRST_PAYROLL_YEAR = 2000;
const LAST_PAYROLL_YEAR = 2100;

interface PayTotals {
  readonly gross: number;
  readonly taxable: number;
  readonly tax: number;
  readonly deductions: number;
  readonly net: number;
  readonly employer_contributions: number;
}

type PayTotalKey = keyof PayTotals;

export interface YearEmployee {
  readonly employeeId: string;
  readonly name: string;
  readonly payslips: number;
  readonly totals: PayTotals;
}

export interface YearSummary {
  readonly year: number;
  readonly employees: readonly YearEmployee[];
  readonly totals: PayTotals;
  readonly payslips: number;
}

export const PAY_COLUMNS: readonly { readonly key: PayTotalKey; readonly label: string }[] = [
  { key: 'gross', label: 'Gross' },
  { key: 'taxable', label: 'Taxable' },
  { key: 'tax', label: 'Tax withheld' },
  { key: 'deductions', label: 'Deductions' },
  { key: 'net', label: 'Net' },
  { key: 'employer_contributions', label: 'Employer contributions' },
];

const ZERO: PayTotals = {
  gross: 0,
  taxable: 0,
  tax: 0,
  deductions: 0,
  net: 0,
  employer_contributions: 0,
};

function readTotals(raw: unknown): PayTotals {
  if (!raw || typeof raw !== 'object') return ZERO;
  const row = raw as Record<string, unknown>;
  return {
    gross: num(row['gross']),
    taxable: num(row['taxable']),
    tax: num(row['tax']),
    deductions: num(row['deductions']),
    net: num(row['net']),
    employer_contributions: num(row['employer_contributions']),
  };
}

export function readYearSummary(raw: unknown, year: number): YearSummary {
  const body = raw && typeof raw === 'object' ? (raw as Record<string, unknown>) : {};
  const list = Array.isArray(body['employees']) ? (body['employees'] as unknown[]) : [];
  const employees = list
    .filter((e): e is Record<string, unknown> => !!e && typeof e === 'object')
    .map((e) => {
      const employeeId = typeof e['employee_id'] === 'string' ? e['employee_id'] : '';
      const name = typeof e['employee_name'] === 'string' ? e['employee_name'].trim() : '';
      return {
        employeeId,
        name: name || employeeId || 'Unknown employee',
        payslips: Math.max(0, Math.round(num(e['payslips']))),
        totals: readTotals(e['totals']),
      };
    });
  return {
    year: num(body['year']) || year,
    employees,
    totals: readTotals(body['totals']),
    payslips: employees.reduce((sum, e) => sum + e.payslips, 0),
  };
}

/** What the year cost the company: gross pay plus the employer's own contributions. */
export function employerCost(totals: PayTotals): number {
  return totals.gross + totals.employer_contributions;
}

/** Tax withheld as a share of gross (0–1). */
export function effectiveTaxRate(totals: PayTotals): number {
  return totals.gross > 0 ? totals.tax / totals.gross : 0;
}

type YearSort = 'name' | 'payslips' | PayTotalKey;

const YEAR_SORTS: readonly string[] = ['name', 'payslips', ...PAY_COLUMNS.map((c) => c.key)];

function isYearSort(value: string): value is YearSort {
  return YEAR_SORTS.includes(value);
}

/** A table sort (`gross`, `-net`) as a column and direction; an unknown column sorts by gross. */
export function readYearSort(sort: string): { readonly key: YearSort; readonly desc: boolean } {
  const column = sort.replace(/^-/, '');
  return { key: isYearSort(column) ? column : 'gross', desc: sort.startsWith('-') };
}

/** Rows ordered by a column; `desc` puts the largest (or Z) first. Ties fall back to the name. */
export function sortYearEmployees(
  rows: readonly YearEmployee[],
  key: YearSort,
  desc: boolean,
): YearEmployee[] {
  const dir = desc ? -1 : 1;
  return [...rows].sort((a, b) => {
    const diff =
      key === 'name'
        ? a.name.localeCompare(b.name)
        : key === 'payslips'
          ? a.payslips - b.payslips
          : a.totals[key] - b.totals[key];
    return diff * dir || a.name.localeCompare(b.name);
  });
}

/** A year the payroll screens accept, clamped to the server's range and this year. */
export function clampPayrollYear(value: unknown, currentYear: number): number {
  const n = Math.trunc(num(value));
  const last = Math.min(LAST_PAYROLL_YEAR, currentYear);
  if (!n) return last;
  return Math.min(last, Math.max(FIRST_PAYROLL_YEAR, n));
}

/** Employees whose name or ID holds `query` (any case); every one for a blank query. */
export function filterYearEmployees(
  rows: readonly YearEmployee[],
  query: string,
): readonly YearEmployee[] {
  return query.trim()
    ? rows.filter((row) => matchesQuery(row.name, query) || matchesQuery(row.employeeId, query))
    : rows;
}

/** The payslips and pay totals of `rows` added up. */
export function sumYearEmployees(
  rows: readonly YearEmployee[],
  decimals = 2,
): {
  readonly payslips: number;
  readonly totals: PayTotals;
} {
  const totals: Record<PayTotalKey, number> = { ...ZERO };
  const scale = 10 ** decimals;
  let payslips = 0;
  for (const row of rows) {
    payslips += row.payslips;
    for (const { key } of PAY_COLUMNS) totals[key] += Math.round(row.totals[key] * scale);
  }
  for (const { key } of PAY_COLUMNS) totals[key] /= scale;
  return { payslips, totals };
}

export const YEAR_SUMMARY_CSV_HEADER: readonly string[] = [
  'Employee',
  'Payslips',
  ...PAY_COLUMNS.map((c) => c.label),
];

/** One CSV row per employee, in the table's columns. */
export function yearSummaryCsvRows(rows: readonly YearEmployee[]): (string | number)[][] {
  return rows.map((row) => [row.name, row.payslips, ...PAY_COLUMNS.map((c) => row.totals[c.key])]);
}

import { matchesQuery, num, text } from './values';
import { statutoryLabel } from './statutoryCodes';
import { sortRowsBy } from '@erp/kit/sort';

/**
 * `getPayrollRegister`: what every employee was paid in a month (or by one
 * run) with their tax and insurance numbers and a column per salary
 * component, read from the stored payslips.
 */

type ColumnKind = 'pay' | 'pay_cut' | 'deduction' | 'employer';

export interface RegisterColumn {
  readonly key: string;
  readonly label: string;
  readonly kind: ColumnKind;
  readonly code: string;
}

export interface RegisterTotals {
  readonly gross: number;
  readonly taxable: number;
  readonly tax: number;
  readonly deductions: number;
  readonly net: number;
  readonly employer: number;
}

export interface RegisterEmployee {
  readonly id: string;
  readonly name: string;
  readonly number: string;
  readonly taxId: string;
  readonly socialSecurityNumber: string;
  readonly nationality: string;
  readonly hired: string;
  readonly lastDay: string;
  readonly payslips: number;
  readonly totals: RegisterTotals;
  readonly amounts: Readonly<Record<string, number>>;
  readonly missing: readonly string[];
}

export interface RegisterRun {
  readonly id: string;
  readonly number: string;
  readonly status: string;
}

export interface PayrollRegister {
  readonly from: string;
  readonly to: string;
  readonly currency: string;
  readonly columns: readonly RegisterColumn[];
  readonly employees: readonly RegisterEmployee[];
  readonly totals: RegisterTotals;
  readonly schemes: readonly string[];
  readonly owed: Readonly<Record<string, number>>;
  readonly runs: readonly RegisterRun[];
  readonly differences: readonly string[];
}

const KINDS: readonly string[] = ['pay', 'pay_cut', 'deduction', 'employer'];

function record(raw: unknown): Record<string, unknown> {
  return raw && typeof raw === 'object' && !Array.isArray(raw)
    ? (raw as Record<string, unknown>)
    : {};
}

function records(raw: unknown): Record<string, unknown>[] {
  return Array.isArray(raw) ? raw.map(record) : [];
}

function texts(raw: unknown): string[] {
  return Array.isArray(raw) ? raw.map(text).filter(Boolean) : [];
}

function amounts(raw: unknown): Record<string, number> {
  return Object.fromEntries(Object.entries(record(raw)).map(([key, value]) => [key, num(value)]));
}

function totalsOf(raw: unknown): RegisterTotals {
  const t = record(raw);
  return {
    gross: num(t['gross']),
    taxable: num(t['taxable']),
    tax: num(t['tax']),
    deductions: num(t['deductions']),
    net: num(t['net']),
    employer: num(t['employer_contributions']),
  };
}

export function readPayrollRegister(raw: unknown): PayrollRegister {
  const body = record(raw);
  return {
    from: text(body['period_from']),
    to: text(body['period_to']),
    currency: text(body['currency']),
    columns: records(body['columns']).map((c) => ({
      key: text(c['key']),
      label: text(c['label']),
      kind: KINDS.includes(text(c['kind'])) ? (text(c['kind']) as ColumnKind) : 'pay',
      code: text(c['statutory_code']),
    })),
    employees: records(body['employees']).map((e) => ({
      id: text(e['employee_id']),
      name: text(e['employee_name']) || 'Unknown employee',
      number: text(e['employee_number']),
      taxId: text(e['tax_id']),
      socialSecurityNumber: text(e['social_security_number']),
      nationality: text(e['nationality']),
      hired: text(e['hire_date']),
      lastDay: text(e['last_day']),
      payslips: num(e['payslips']),
      totals: totalsOf(e['totals']),
      amounts: amounts(e['amounts']),
      missing: texts(e['missing']),
    })),
    totals: totalsOf(body['totals']),
    schemes: records(body['statutory'])
      .map((s) => text(s['code']))
      .filter(Boolean),
    owed: amounts(body['owed']),
    runs: records(body['runs']).map((r) => ({
      id: text(r['id']),
      number: text(r['run_number']) || 'Run',
      status: text(r['status']),
    })),
    differences: texts(body['differences']),
  };
}

export const REGISTER_VIEWS = [
  { value: 'full', label: 'Full register' },
  { value: 'tax', label: 'Tax return' },
  { value: 'insurance', label: 'Social insurance return' },
] as const;

export type RegisterView = (typeof REGISTER_VIEWS)[number]['value'];

export function readRegisterView(value: string): RegisterView {
  return REGISTER_VIEWS.find((v) => v.value === value)?.value ?? 'full';
}

/** A column of the table and of the CSV file. Money is added up in the footer. */
export interface RegisterField {
  readonly key: string;
  readonly label: string;
  readonly type: 'text' | 'day' | 'money';
  readonly value: (row: RegisterEmployee) => string | number;
}

const field = (
  key: string,
  label: string,
  type: RegisterField['type'],
  value: RegisterField['value'],
): RegisterField => ({ key, label, type, value });

const CODE = field('number', 'Employee code', 'text', (r) => r.number);
const GROSS = field('gross', 'Gross pay', 'money', (r) => r.totals.gross);
const TAXABLE = field('taxable', 'Taxable pay', 'money', (r) => r.totals.taxable);
const TAX = field('tax', 'Tax withheld', 'money', (r) => r.totals.tax);

function shareOf(row: RegisterEmployee, columns: readonly RegisterColumn[]): number {
  return columns.reduce((sum, c) => sum + (row.amounts[c.key] ?? 0), 0);
}

/** The columns of a view, besides the employee's name. */
export function registerFields(register: PayrollRegister, view: RegisterView): RegisterField[] {
  if (view === 'tax')
    return [
      CODE,
      field('tax_id', 'Tax number', 'text', (r) => r.taxId),
      field('nationality', 'Nationality', 'text', (r) => r.nationality),
      GROSS,
      TAXABLE,
      TAX,
    ];
  if (view === 'insurance')
    return [
      CODE,
      field('insurance_number', 'Insurance number', 'text', (r) => r.socialSecurityNumber),
      field('hired', 'Hired', 'day', (r) => r.hired),
      field('last_day', 'Last day', 'day', (r) => r.lastDay),
      GROSS,
      ...register.schemes.flatMap((code) => {
        const columns = register.columns.filter((c) => c.code === code);
        const label = statutoryLabel(code);
        const staff = columns.filter((c) => c.kind === 'deduction');
        const company = columns.filter((c) => c.kind === 'employer');
        return [
          field(`${code}:staff`, `${label}, employee`, 'money', (r) => shareOf(r, staff)),
          field(`${code}:company`, `${label}, employer`, 'money', (r) => shareOf(r, company)),
          field(`${code}:both`, `${label}, total`, 'money', (r) =>
            shareOf(r, [...staff, ...company]),
          ),
        ];
      }),
    ];
  const of = (...kinds: ColumnKind[]) =>
    register.columns
      .filter((c) => kinds.includes(c.kind))
      .map((c) =>
        field(
          c.key,
          c.label,
          'money',
          (r) => (r.amounts[c.key] ?? 0) * (c.kind === 'pay_cut' ? -1 : 1),
        ),
      );
  return [
    CODE,
    ...of('pay', 'pay_cut'),
    GROSS,
    TAXABLE,
    TAX,
    ...of('deduction'),
    field('deductions', 'Deductions', 'money', (r) => r.totals.deductions),
    field('net', 'Net pay', 'money', (r) => r.totals.net),
    ...of('employer'),
    field('employer', 'Employer contributions', 'money', (r) => r.totals.employer),
  ];
}

export function registerCsvHeader(fields: readonly RegisterField[]): string[] {
  return ['Employee', ...fields.map((f) => f.label)];
}

export function registerCsvRows(
  rows: readonly RegisterEmployee[],
  fields: readonly RegisterField[],
): (string | number)[][] {
  return rows.map((row) => [row.name, ...fields.map((f) => f.value(row))]);
}

export function sumField(rows: readonly RegisterEmployee[], f: RegisterField): number {
  return rows.reduce((sum, row) => sum + num(f.value(row)), 0);
}

export function filterRegister(
  rows: readonly RegisterEmployee[],
  query: string,
  filter = '',
): readonly RegisterEmployee[] {
  return rows.filter((row) => {
    if (filter === 'multiple' && row.payslips < 2) return false;
    if (filter === 'tax' && !row.missing.includes('tax_id')) return false;
    if (filter === 'insurance' && !row.missing.includes('social_security_number')) return false;
    return [row.name, row.number, row.taxId, row.socialSecurityNumber].some((v) =>
      matchesQuery(v, query),
    );
  });
}

export function sortRegister(
  rows: readonly RegisterEmployee[],
  fields: readonly RegisterField[],
  sort: string,
): readonly RegisterEmployee[] {
  const readers = Object.fromEntries(fields.map((field) => [field.key, field.value]));
  return sortRowsBy(rows, sort, { ...readers, name: (row) => row.name });
}

/** Who was paid without a number the return asks for, by which one. */
export function missingNumbers(register: PayrollRegister): {
  readonly taxId: readonly RegisterEmployee[];
  readonly insurance: readonly RegisterEmployee[];
} {
  const lacking = (key: string) => register.employees.filter((e) => e.missing.includes(key));
  return { taxId: lacking('tax_id'), insurance: lacking('social_security_number') };
}

/** `2026-06` as its first and last day. */
export function monthSpan(month: string): { readonly from: string; readonly to: string } {
  const [year = 0, m = 1] = month.split('-').map(Number);
  const last = new Date(Date.UTC(year, m, 0)).getUTCDate();
  return { from: `${month}-01`, to: `${month}-${String(last).padStart(2, '0')}` };
}

export function stepMonth(month: string, step: number): string {
  const [year = 0, m = 1] = month.split('-').map(Number);
  return new Date(Date.UTC(year, m - 1 + step, 1)).toISOString().slice(0, 7);
}

/** A month from the address bar, no later than this one. */
export function readMonth(value: string, thisMonth: string): string {
  return /^20\d\d-(0[1-9]|1[0-2])$/.test(value) && value <= thisMonth ? value : thisMonth;
}

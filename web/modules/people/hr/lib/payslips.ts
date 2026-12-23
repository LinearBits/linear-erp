import { isoDayOf } from '@erp/kit/days';
import { buildPayslipStatement, type StatementRow } from '@erp/kit/payslipStatement';
import { list, num, obj, text } from './raw';

export type { StatementRow } from '@erp/kit/payslipStatement';

/** The caller's payslips (`getMyPayslips`) and a payslip read as a statement. Pure and tested. */

interface PayTotals {
  readonly gross: number;
  readonly tax: number;
  readonly deductions: number;
  readonly net: number;
  readonly employer: number;
}

interface PayLine {
  readonly type: string;
  readonly name: string;
  readonly amount: number;
}

export interface MyPayslip {
  readonly id: string;
  readonly runId: string;
  readonly start: string;
  readonly end: string;
  readonly status: string;
  readonly currency: string;
  readonly totals: PayTotals;
  readonly lines: readonly PayLine[];
}

function totalsOf(value: unknown): PayTotals {
  const t = obj(value);
  return {
    gross: num(t?.['gross']),
    tax: num(t?.['tax']),
    deductions: num(t?.['deductions']),
    net: num(t?.['net']),
    employer: num(t?.['employer_contributions']),
  };
}

export function readMyPayslips(payload: unknown): {
  readonly year: number;
  readonly payslips: readonly MyPayslip[];
  readonly yearToDate: PayTotals;
} {
  const root = obj(payload);
  const payslips = list(root?.['payslips']).flatMap((p) => {
    const id = text(p['id']);
    if (!id) return [];
    return [
      {
        id,
        runId: text(p['payroll_run_id']),
        start: isoDayOf(p['period_start']) ?? '',
        end: isoDayOf(p['period_end']) ?? '',
        status: text(p['status']),
        currency: text(p['currency']),
        totals: totalsOf(p['totals']),
        lines: list(p['lines']).map((l) => ({
          type: text(l['line_type']),
          name: text(l['name']),
          amount: num(l['amount']),
        })),
      },
    ];
  });
  return { year: num(root?.['year']), payslips, yearToDate: totalsOf(root?.['year_to_date']) };
}

/** Whether a payslip was issued to the employee: approved or paid, as payroll counts it. */
export function isIssuedPayslip(row: Readonly<Record<string, unknown>>): boolean {
  return row['status'] === 'finalized' || row['status'] === 'paid';
}

/**
 * The year's gross, tax and net over the issued payslips of `rows` (newest
 * first, at most `limit` read). `partial` when the read stopped at `limit`
 * while still inside the year, so older payslips of the year are missing.
 */
export function yearPayTotals(
  rows: readonly Readonly<Record<string, unknown>>[],
  year: string,
  limit: number,
) {
  const issued = rows.filter((r) => isIssuedPayslip(r) && text(r['period_end']).startsWith(year));
  const sum = (key: string) => issued.reduce((s, r) => s + num(r[key]), 0);
  const oldest = rows[rows.length - 1];
  return {
    issued: issued.length,
    gross: sum('gross_pay'),
    tax: sum('tax_amount'),
    net: sum('net_pay'),
    partial:
      rows.length >= limit &&
      oldest !== undefined &&
      text(oldest['period_end']).slice(0, 4) >= year,
  };
}

/** The first issued payslip of `rows` (newest first): a draft's figures can still change. */
export function latestIssuedPayslip<T extends Readonly<Record<string, unknown>>>(
  rows: readonly T[],
): T | undefined {
  return rows.find(isIssuedPayslip);
}

/** A payslip read top to bottom: earnings to gross, what comes off to net, then the employer's share. */
export function statementRows(slip: Pick<MyPayslip, 'lines' | 'totals'>): StatementRow[] {
  const lines = slip.lines.map((line) =>
    line.type === 'unpaid_leave' ? { ...line, name: line.name || 'Unpaid leave' } : line,
  );
  return buildPayslipStatement(
    slip.totals,
    lines,
    [
      { id: 'tax', type: 'tax', amount: slip.totals.tax },
      { id: 'ded', type: 'deduction', name: 'Deductions', amount: slip.totals.deductions },
    ].filter((line) => line.amount !== 0),
  );
}

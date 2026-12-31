import type { ErpFieldOption } from '@erp/kit/entity';
import { currencyDecimals } from './liabilities';
import { escapeHtml, statementPageHtml } from './payslipPrint';
import { num, text } from './values';

/** The final settlement of somebody who leaves, as `getFinalSettlement` answers it. */

export interface SettlementLine {
  readonly type: string;
  readonly name: string;
  readonly detail: string;
  readonly amount: number;
  readonly taxable: boolean;
  readonly deduction: boolean;
}

interface SettlementRun {
  readonly id: string;
  readonly number: string;
  readonly payslipId: string;
  readonly status: string;
}

export interface Settlement {
  readonly id: string;
  readonly employeeId: string;
  readonly employee: string;
  readonly employeeNumber: string;
  readonly jobTitle: string;
  readonly serviceStart: string;
  readonly lastDay: string;
  readonly leavingAs: string;
  readonly status: string;
  readonly serviceYears: number;
  readonly monthPay: number;
  readonly dayPay: number;
  readonly currency: string;
  readonly lines: readonly SettlementLine[];
  readonly totalPay: number;
  readonly totalDeductions: number;
  readonly notes: string;
  readonly preparedBy: string;
  readonly preparedAt: string;
  readonly approvedAt: string;
  readonly cancelledAt: string;
  readonly cancelReason: string;
  readonly runs: readonly SettlementRun[];
  /** Lines no payroll run has taken yet. */
  readonly waiting: number;
  readonly loansOwed: number;
  /** Approved commission not paid yet. */
  readonly commissionOwed: number;
  readonly commissionWithPayroll: boolean;
  readonly changed: boolean;
}

const row = (value: unknown): Record<string, unknown> =>
  value && typeof value === 'object' ? (value as Record<string, unknown>) : {};
const list = (value: unknown): readonly unknown[] => (Array.isArray(value) ? value : []);

export function readSettlement(value: unknown): Settlement | null {
  const s = row(value);
  if (!text(s['id'])) return null;
  return {
    id: text(s['id']),
    employeeId: text(s['employee_id']),
    employee: text(s['employee_name']) || 'Employee',
    employeeNumber: text(s['employee_number']),
    jobTitle: text(s['job_title']),
    serviceStart: text(s['service_start']),
    lastDay: text(s['last_day']),
    leavingAs: text(s['leaving_as']),
    status: text(s['status']),
    serviceYears: num(s['service_years']),
    monthPay: num(s['month_pay']),
    dayPay: num(s['day_pay']),
    currency: text(s['currency']),
    lines: list(s['lines']).map((entry) => {
      const l = row(entry);
      return {
        type: text(l['line_type']),
        name: text(l['name']),
        detail: text(l['detail']),
        amount: num(l['amount']),
        taxable: l['is_taxable'] === true,
        deduction: l['deduction'] === true,
      };
    }),
    totalPay: num(s['total_pay']),
    totalDeductions: num(s['total_deductions']),
    notes: text(s['notes']),
    preparedBy: text(s['prepared_by']),
    preparedAt: text(s['prepared_at']),
    approvedAt: text(s['approved_at']),
    cancelledAt: text(s['cancelled_at']),
    cancelReason: text(s['cancel_reason']),
    runs: list(s['runs']).map((entry) => {
      const r = row(entry);
      return {
        id: text(r['id']),
        number: text(r['run_number']),
        payslipId: text(r['payslip_id']),
        status: text(r['status']),
      };
    }),
    waiting: num(s['waiting']),
    loansOwed: num(s['loans_owed']),
    commissionOwed: num(s['commission_owed']),
    commissionWithPayroll: s['commission_with_payroll'] === true,
    changed: s['changed'] === true,
  };
}

/** Years of service without needless zeros: "2.5 years". */
export function serviceLabel(years: number): string {
  const shown = Math.round(years * 100) / 100;
  return `${shown} ${shown === 1 ? 'year' : 'years'}`;
}

export const SETTLEMENT_STATUS: readonly ErpFieldOption[] = [
  { value: 'draft', label: 'To approve', tone: 'warn' },
  { value: 'approved', label: 'Approved', tone: 'good' },
  { value: 'cancelled', label: 'Cancelled', tone: 'neutral' },
];

export const LEAVING_AS: readonly ErpFieldOption[] = [
  { value: 'terminated', label: 'Employment ended' },
  { value: 'resigned', label: 'Resigned' },
];

/** Whether a settlement's lines are on their way to the bank: '' while it is a draft. */
export function settlementProgress(settlement: Settlement): string {
  if (settlement.status !== 'approved') return '';
  if (settlement.runs.length === 0) return 'Waiting for the final pay run';
  return settlement.waiting > 0 ? 'Partly on a payroll run' : 'On a payroll run';
}

export type TypedLineType = 'other_pay' | 'equipment' | 'other_deduction';
export const MAX_TYPED_LINES = 50;

export const TYPED_LINES: readonly {
  readonly value: TypedLineType;
  readonly label: string;
  readonly placeholder: string;
}[] = [
  { value: 'other_pay', label: 'Other pay', placeholder: 'Notice pay' },
  { value: 'equipment', label: 'Equipment not returned', placeholder: 'Phone' },
  { value: 'other_deduction', label: 'Other deduction', placeholder: 'What it is for' },
];

/** A line being typed; the amount stays text until it is saved. */
export interface TypedLine {
  readonly key: string;
  readonly type: TypedLineType;
  readonly name: string;
  readonly amount: string;
  readonly taxable: boolean;
}

const isTyped = (type: string): type is TypedLineType => TYPED_LINES.some((t) => t.value === type);

export function typedLinesOf(settlement: Settlement | null): readonly TypedLine[] {
  return (settlement?.lines ?? []).flatMap((line, index) =>
    isTyped(line.type)
      ? [
          {
            key: String(index),
            type: line.type,
            name: line.name,
            amount: String(line.amount),
            taxable: line.taxable,
          },
        ]
      : [],
  );
}

export interface TypedLineErrors {
  readonly name?: string | undefined;
  readonly amount?: string | undefined;
}

/** What is wrong with each field of a typed line. */
export function typedLineProblem(line: TypedLine, currency: string | undefined): TypedLineErrors {
  const errors: { name?: string; amount?: string } = {};
  if (!line.name.trim()) errors.name = 'Say what it is.';
  const amount = Number(line.amount);
  if (!Number.isFinite(amount) || !(amount > 0)) {
    errors.amount = 'Enter an amount above zero.';
  } else if (amount > 1e9) {
    errors.amount = 'Use an amount of no more than 1,000,000,000.';
  } else {
    const decimals = currencyDecimals(currency);
    if (amount !== Number(amount.toFixed(decimals))) {
      errors.amount = decimals === 0 ? 'Use whole amounts.' : `Use at most ${decimals} decimals.`;
    }
  }
  return errors;
}

/** Only the lines entered here are known before the server recalculates leave and service. */
export function adjustmentTotals(lines: readonly TypedLine[], currency: string | undefined) {
  const scale = 10 ** currencyDecimals(currency);
  let pay = 0;
  let deductions = 0;
  for (const line of lines) {
    const problem = typedLineProblem(line, currency);
    if (problem.name || problem.amount) return null;
    const amount = Math.round(Number(line.amount) * scale);
    if (line.type === 'other_pay') pay += amount;
    else deductions += amount;
  }
  return {
    pay: pay / scale,
    deductions: deductions / scale,
    difference: (pay - deductions) / scale,
  };
}

export function settlementNet(settlement: Settlement): number {
  const scale = 10 ** currencyDecimals(settlement.currency);
  return (
    (Math.round(settlement.totalPay * scale) - Math.round(settlement.totalDeductions * scale)) /
    scale
  );
}

/** What `prepareFinalSettlement` takes. */
export function settlementPayload(
  employeeId: string,
  lines: readonly TypedLine[],
  notes: string,
): Record<string, unknown> {
  return {
    employee_id: employeeId,
    notes: notes.trim(),
    lines: lines.map((line) => ({
      line_type: line.type,
      name: line.name.trim(),
      amount: Number(line.amount),
      is_taxable: line.taxable,
    })),
  };
}

/** The printed settlement, with room for both signatures. */
export function buildSettlementHtml(
  settlement: Settlement,
  words: {
    readonly company: string;
    readonly money: (amount: number) => string;
    readonly day: (iso: string) => string;
    readonly status: string;
    readonly issued: string;
  },
): string {
  const e = escapeHtml;
  const lineRow = (label: string, amount: number, total = false) =>
    `<tr${total ? ' class="total"' : ''}><td>${label}</td><td class="amount">${e(words.money(amount))}</td></tr>`;
  const section = (title: string, lines: readonly SettlementLine[], sign: number) =>
    lines.length === 0
      ? ''
      : `<tr class="section"><th colspan="2">${e(title)}</th></tr>${lines
          .map((l) =>
            lineRow(
              `${e(l.name)}${l.detail ? `<div class="sub">${e(l.detail)}</div>` : ''}`,
              sign * l.amount,
            ),
          )
          .join('')}`;
  const pay = settlement.lines.filter((l) => !l.deduction);
  const taken = settlement.lines.filter((l) => l.deduction);
  return statementPageHtml({
    kind: 'Final settlement',
    company: words.company,
    employee: settlement.employee,
    period: `${words.day(settlement.serviceStart)} to ${words.day(settlement.lastDay)}`,
    meta: [
      ['Employee', settlement.employee],
      ...(settlement.employeeNumber ? [['Employee code', settlement.employeeNumber] as const] : []),
      ...(settlement.jobTitle ? [['Job', settlement.jobTitle] as const] : []),
      ['Service', serviceLabel(settlement.serviceYears)],
      ['Status', words.status],
    ],
    rowsHtml: `${section('Pay', pay, 1)}${section('Taken off', taken, -1)}${lineRow(
      'Settlement before tax and loans',
      settlementNet(settlement),
      true,
    )}`,
    afterHtml: `<p class="sub">The last salary, tax and what is left of any loan are on the final payslip.</p>${
      settlement.notes ? `<p>${e(settlement.notes)}</p>` : ''
    }<table style="margin-top:48px"><tbody><tr><td>Employee signature</td><td>For the company</td></tr></tbody></table>`,
    issued: words.issued,
  });
}

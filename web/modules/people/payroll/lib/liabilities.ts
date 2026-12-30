import type { ErpRecord } from '@erp/kit/entity';
import { countOf } from '@erp/kit/format';
import { num } from './values';
import { FIRST_PAYROLL_YEAR } from './yearSummary';

/**
 * What payroll owes others (linear-erp `payrollLiabilityPolicy`). Approving a
 * run adds its withholdings and employer contributions to the four
 * liabilities; remitting pays them over. The server keeps only the
 * outstanding amount per liability (no due dates), so the calendar dates each
 * accrual by its run's approval and assumes remittances pay the oldest first.
 */

export const LIABILITY_OPTIONS = [
  { value: 'income_tax', label: 'Income tax withheld' },
  { value: 'deductions', label: 'Other deductions withheld' },
  { value: 'benefits', label: 'Benefit contributions' },
  { value: 'employer_contributions', label: 'Employer contributions' },
] as const;

export type LiabilityKey = (typeof LIABILITY_OPTIONS)[number]['value'];

export function liabilityLabel(key: string): string {
  return LIABILITY_OPTIONS.find((o) => o.value === key)?.label ?? key;
}

function round(value: number, decimals: number): number {
  const scale = 10 ** decimals;
  return Math.round(value * scale) / scale;
}

/** Outstanding per liability; one never accrued is 0. */
export function outstandingByLiability(rows: readonly ErpRecord[]): Record<LiabilityKey, number> {
  const out: Record<LiabilityKey, number> = {
    income_tax: 0,
    deductions: 0,
    benefits: 0,
    employer_contributions: 0,
  };
  for (const row of rows) {
    const key = row['liability'];
    if (typeof key === 'string' && key in out) out[key as LiabilityKey] = num(row['outstanding']);
  }
  return out;
}

/** What payroll owes across the four liabilities together. */
export function totalOutstanding(owed: Readonly<Record<LiabilityKey, number>>): number {
  return LIABILITY_OPTIONS.reduce((sum, { value }) => sum + owed[value], 0);
}

/**
 * What an approved run added to the four liabilities together: tax, the
 * deductions withheld (employee benefits included), and the employer's
 * benefit and statutory contributions (backend `runLiabilities`).
 */
export function runAccrual(run: ErpRecord): number {
  return (
    num(run['total_tax']) +
    num(run['total_deductions']) +
    num(run['total_employer_benefits']) +
    num(run['total_employer_contributions'])
  );
}

const MONTH = /^(\d{4}-(?:0[1-9]|1[0-2]))(?:$|-)/;

function monthOf(value: unknown): string | null {
  return typeof value === 'string' ? (MONTH.exec(value)?.[1] ?? null) : null;
}

/** The month a run's liabilities were booked: its approval, else its pay date. */
export function accrualMonth(run: ErpRecord): string | null {
  return monthOf(run['approved_at']) ?? monthOf(run['pay_date']);
}

export function remittanceMonth(remittance: ErpRecord): string | null {
  return monthOf(remittance['payment_date']);
}

/** Amounts summed per `YYYY-MM`; items without a month are left out. */
export function sumByMonth<T>(
  items: readonly T[],
  monthOfItem: (item: T) => string | null,
  amountOf: (item: T) => number,
): Map<string, number> {
  const out = new Map<string, number>();
  for (const item of items) {
    const month = monthOfItem(item);
    if (!month) continue;
    out.set(month, (out.get(month) ?? 0) + amountOf(item));
  }
  return out;
}

export function yearMonths(year: number): string[] {
  return Array.from({ length: 12 }, (_, i) => `${year}-${String(i + 1).padStart(2, '0')}`);
}

/** Whether a `YYYY-MM` falls in the picked month, or in the year when none is picked. */
export function inMonthScope(month: string | null, year: number, selected: string): boolean {
  if (!month) return false;
  return selected ? month === selected : month.startsWith(`${year}-`);
}

/** open: part of it is still owed · settled: accrued and paid over · quiet: nothing accrued. */
export type MonthState = 'open' | 'settled' | 'quiet' | 'unknown';

export interface LiabilityMonth {
  readonly month: string;
  readonly added: number;
  readonly remitted: number;
  readonly stillOwed: number;
  readonly state: MonthState;
}

/** Each month's accruals, remittances and what is still owed of it. */
export function liabilityMonths(
  months: readonly string[],
  accrued: ReadonlyMap<string, number>,
  remitted: ReadonlyMap<string, number>,
  open: ReadonlyMap<string, number> | undefined,
): LiabilityMonth[] {
  return months.map((month) => {
    const added = accrued.get(month) ?? 0;
    const stillOwed = open?.get(month) ?? 0;
    return {
      month,
      added,
      remitted: remitted.get(month) ?? 0,
      stillOwed,
      state: stillOwed > 0 ? 'open' : added === 0 ? 'quiet' : open ? 'settled' : 'unknown',
    };
  });
}

/** A run of months added up: what was added, remitted, and is still owed. */
export function sumMonths(rows: readonly LiabilityMonth[]): {
  readonly added: number;
  readonly remitted: number;
  readonly stillOwed: number;
} {
  let added = 0;
  let remitted = 0;
  let stillOwed = 0;
  for (const row of rows) {
    added += row.added;
    remitted += row.remitted;
    stillOwed += row.stillOwed;
  }
  return { added, remitted, stillOwed };
}

/** The calendar's `?year=`: a whole year from the first payroll year to next year; this year otherwise. */
export function calendarYear(param: string | null, thisYear: number): number {
  const year = Number(param);
  return Number.isInteger(year) && year >= FIRST_PAYROLL_YEAR && year <= thisYear + 1
    ? year
    : thisYear;
}

/** The calendar's `?month=` as `YYYY-MM`; '' when none (or a malformed one) is given. */
export function calendarMonth(param: string | null): string {
  return param && /^\d{4}-(0[1-9]|1[0-2])$/.test(param) ? param : '';
}

/** A year `step` years away, kept between the first payroll year and next year. */
export function stepCalendarYear(year: number, step: number, thisYear: number): number {
  return Math.min(thisYear + 1, Math.max(FIRST_PAYROLL_YEAR, year + step));
}

export interface OpenBalances {
  /** Of each month's accruals, what is still owed. */
  readonly open: ReadonlyMap<string, number>;
  /** Owed beyond every accrual read (runs older than the ones read). */
  readonly unattributed: number;
  /** The oldest month still holding an open amount. */
  readonly since: string | null;
}

/**
 * Attributes the total outstanding to the newest accruals first, which is
 * what is left when every remittance paid off the oldest accruals first.
 */
export function openByMonth(
  accruals: ReadonlyMap<string, number>,
  outstanding: number,
  decimals = 2,
): OpenBalances {
  const open = new Map<string, number>();
  let remaining = Math.max(0, round(outstanding, decimals));
  let since: string | null = null;
  const months = [...accruals.keys()].sort().reverse();
  for (const month of months) {
    if (remaining <= 0) break;
    const accrued = Math.max(0, round(accruals.get(month) ?? 0, decimals));
    const take = Math.min(accrued, remaining);
    if (take <= 0) continue;
    open.set(month, round(take, decimals));
    remaining = round(remaining - take, decimals);
    since = month;
  }
  return { open, unattributed: remaining, since };
}

/** Minor-unit digits of a currency (2 for EGP, 3 for KWD, 0 for JPY). */
export function currencyDecimals(currency: string | undefined): number {
  if (!currency || !/^[A-Z]{3}$/.test(currency)) return 2;
  try {
    return (
      new Intl.NumberFormat('en', { style: 'currency', currency }).resolvedOptions()
        .maximumFractionDigits ?? 2
    );
  } catch {
    return 2;
  }
}

/** An amount in minor units, or null when it is not a non-negative amount of at most `decimals` places. */
function moneyMinor(value: string, decimals: number): number | null {
  const match = /^(\d+)(?:\.(\d+))?$/.exec(value.trim());
  if (!match || (match[2] ?? '').length > decimals) return null;
  const minor =
    Number(match[1]) * 10 ** decimals + Number((match[2] ?? '').padEnd(decimals, '0') || 0);
  return Number.isSafeInteger(minor) ? minor : null;
}

interface RemitForm {
  readonly amount: string;
  readonly accountId: string;
  readonly date: string;
  readonly reference: string;
}

interface RemitPayload {
  readonly remittance_id: string;
  readonly liability: LiabilityKey;
  readonly amount: number;
  readonly payment_account_id: string;
  readonly payment_date: string;
  readonly reference: string;
}

/** The Remit form field a check failed on. */
export type RemitField = keyof RemitForm;

/**
 * Checks the Remit form and builds the `remitPayrollLiability` payload, or
 * says which field to fix. The remittance id is chosen when the form opens,
 * so a retried save is recorded once.
 */
export function buildRemitPayload(
  remittanceId: string,
  liability: LiabilityKey,
  outstanding: number,
  form: RemitForm,
  decimals = 2,
): { readonly payload: RemitPayload } | { readonly error: string; readonly field: RemitField } {
  const minor = moneyMinor(form.amount, decimals);
  if (minor === null || minor <= 0)
    return {
      field: 'amount',
      error:
        decimals > 0
          ? `Enter an amount above zero with at most ${countOf(decimals, 'decimal place')}.`
          : 'Enter a whole amount above zero.',
    };
  const owed = Math.round(outstanding * 10 ** decimals);
  if (owed <= 0)
    return {
      field: 'amount',
      error: 'Nothing is owed on this liability. Refresh before remitting.',
    };
  if (minor > owed) return { field: 'amount', error: 'The amount is more than payroll owes.' };
  if (!form.accountId.trim())
    return { field: 'accountId', error: 'Pick the bank or cash account paid from.' };
  if (!/^\d{4}-\d{2}-\d{2}$/.test(form.date) || Number.isNaN(Date.parse(form.date)))
    return { field: 'date', error: 'Enter the payment date.' };
  if (!form.reference.trim()) return { field: 'reference', error: 'Enter the payment reference.' };
  return {
    payload: {
      remittance_id: remittanceId,
      liability,
      amount: minor / 10 ** decimals,
      payment_account_id: form.accountId.trim(),
      payment_date: form.date,
      reference: form.reference.trim(),
    },
  };
}

/**
 * The tax filing calendar: the company files a return for every month or
 * quarter (Settings › Tax `filing_frequency`, quarterly unless saved). Each
 * finished period needs a return generated from the ledger, filed, and
 * accepted; the period in progress closes on its last day.
 */
import { addDays } from '@erp/kit/days';
import { monthLabel } from '@erp/kit/format';
import { addMonths, monthStart, quarterStart } from './periods';

export type FilingFrequency = 'quarterly' | 'monthly';

export const FILING_FREQUENCIES: readonly {
  readonly value: FilingFrequency;
  readonly label: string;
}[] = [
  { value: 'quarterly', label: 'Quarterly' },
  { value: 'monthly', label: 'Monthly' },
];

export function filingFrequencyOrDefault(value: unknown): FilingFrequency {
  const text = typeof value === 'string' ? value.replace(/^"|"$/g, '').trim() : '';
  return text === 'monthly' ? 'monthly' : 'quarterly';
}

export type TaxReturnType = 'vat_return' | 'sales_tax' | 'withholding';

export const TAX_RETURN_TYPES: readonly {
  readonly value: TaxReturnType;
  readonly label: string;
}[] = [
  { value: 'vat_return', label: 'VAT return' },
  { value: 'sales_tax', label: 'Sales tax' },
  { value: 'withholding', label: 'Withholding tax' },
];

/** The return a link asks for (`?type=`), a VAT return unless it names another. */
export function taxReturnType(value: string | null): TaxReturnType {
  return TAX_RETURN_TYPES.find((type) => type.value === value)?.value ?? 'vat_return';
}

export interface TaxReturn {
  readonly id: string;
  readonly report_code?: string | undefined;
  readonly report_type?: string | undefined;
  readonly period_start?: string | undefined;
  readonly period_end?: string | undefined;
  readonly net_tax?: number | string | undefined;
  readonly status?: string | undefined;
  /** What filing booked and payments cleared (see `taxDue`). */
  readonly amount_due?: number | string | null | undefined;
  readonly amount_paid?: number | string | null | undefined;
  readonly due_date?: string | null | undefined;
  readonly submitted_at?: string | null | undefined;
}

export interface FilingPeriod {
  readonly key: string;
  readonly label: string;
  readonly start: string;
  readonly end: string;
  /** The period has ended: its return can be generated. */
  readonly closed: boolean;
}

function periodLabel(start: string, frequency: FilingFrequency): string {
  const [y = '', m = '1'] = start.split('-');
  return frequency === 'monthly'
    ? monthLabel(start)
    : `Q${Math.floor((Number(m) - 1) / 3) + 1} ${y}`;
}

/** The period in progress, then the `past` finished ones, newest first. */
export function filingPeriods(
  frequency: FilingFrequency,
  today: string,
  past: number,
): FilingPeriod[] {
  const step = frequency === 'monthly' ? 1 : 3;
  const current = frequency === 'monthly' ? monthStart(today) : quarterStart(today);
  const periods: FilingPeriod[] = [];
  for (let i = 0; i <= past; i += 1) {
    const start = addMonths(current, -i * step);
    const end = addDays(addMonths(start, step), -1);
    periods.push({
      key: start,
      label: periodLabel(start, frequency),
      start,
      end,
      closed: end < today,
    });
  }
  return periods;
}

export type FilingState = 'open' | 'to-generate' | 'draft' | 'submitted' | 'approved';

export const FILING_STATE_LABELS: Readonly<Record<FilingState, string>> = {
  open: 'In progress',
  'to-generate': 'Not generated',
  draft: 'Generated, not filed',
  submitted: 'Filed',
  approved: 'Accepted',
};

/** The return of `type` covering exactly `period`, if one was generated. */
function returnFor(
  period: Pick<FilingPeriod, 'start' | 'end'>,
  returns: readonly TaxReturn[],
  type: TaxReturnType,
): TaxReturn | undefined {
  return returns.find(
    (r) =>
      (r.report_type ?? '') === type &&
      (r.period_start ?? '').slice(0, 10) === period.start &&
      (r.period_end ?? '').slice(0, 10) === period.end,
  );
}

function filingState(period: FilingPeriod, taxReturn: TaxReturn | undefined): FilingState {
  const status = taxReturn?.status ?? '';
  if (status === 'approved' || status === 'submitted' || status === 'draft') return status;
  return period.closed ? 'to-generate' : 'open';
}

const DAY_MS = 86_400_000;

/** Whole days from `from` to `to` (negative when `to` is earlier). */
export function dayDiff(from: string, to: string): number {
  return Math.round((Date.parse(`${to}T00:00:00Z`) - Date.parse(`${from}T00:00:00Z`)) / DAY_MS);
}

export interface FilingRow extends FilingPeriod {
  readonly state: FilingState;
  readonly taxReturn: TaxReturn | undefined;
  /** For a finished period not yet filed: days since it ended. For the open one: days left. */
  readonly days: number;
}

export function filingRows(
  periods: readonly FilingPeriod[],
  returns: readonly TaxReturn[],
  type: TaxReturnType,
  today: string,
): FilingRow[] {
  return periods.map((period) => {
    const taxReturn = returnFor(period, returns, type);
    const state = filingState(period, taxReturn);
    return {
      ...period,
      state,
      taxReturn,
      days: period.closed ? dayDiff(period.end, today) : dayDiff(today, period.end),
    };
  });
}

export interface FilingSummary {
  readonly toGenerate: number;
  readonly toFile: number;
  readonly awaitingAcceptance: number;
  /** Net tax on the returns filed or accepted with a period ending this year. */
  readonly filedThisYear: number;
}

export function filingSummary(
  rows: readonly FilingRow[],
  returns: readonly TaxReturn[],
  type: TaxReturnType,
  today: string,
): FilingSummary {
  const year = today.slice(0, 4);
  let filedThisYear = 0;
  for (const r of returns) {
    if ((r.report_type ?? '') !== type) continue;
    if (r.status !== 'submitted' && r.status !== 'approved') continue;
    if ((r.period_end ?? '').slice(0, 4) !== year) continue;
    const n = Number(r.net_tax);
    if (Number.isFinite(n)) filedThisYear += n;
  }
  return {
    toGenerate: rows.filter((r) => r.state === 'to-generate').length,
    toFile: rows.filter((r) => r.state === 'draft').length,
    awaitingAcceptance: rows.filter((r) => r.state === 'submitted').length,
    filedThisYear,
  };
}

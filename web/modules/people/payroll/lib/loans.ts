import type { ErpFieldOption, ErpRecord } from '@erp/kit/entity';
import { countOf } from '@erp/kit/format';
import { num } from './values';

export const LOAN_KIND: readonly ErpFieldOption[] = [
  { value: 'advance', label: 'Salary advance', tone: 'neutral' },
  { value: 'loan', label: 'Loan', tone: 'neutral' },
];

export const LOAN_STATUS: readonly ErpFieldOption[] = [
  { value: 'requested', label: 'Asked for', tone: 'warn', selectable: false },
  { value: 'approved', label: 'Ready to pay out', tone: 'accent', selectable: false },
  { value: 'active', label: 'Being repaid', tone: 'accent', selectable: false },
  { value: 'settled', label: 'Repaid', tone: 'good', selectable: false },
  { value: 'written_off', label: 'Written off', tone: 'neutral', selectable: false },
  { value: 'rejected', label: 'Turned down', tone: 'bad', selectable: false },
  { value: 'cancelled', label: 'Cancelled', tone: 'neutral', selectable: false },
];

const LOAN_ENTRY: readonly ErpFieldOption[] = [
  { value: 'paid_out', label: 'Paid out', tone: 'neutral' },
  { value: 'payroll', label: 'Taken from pay', tone: 'good' },
  { value: 'repayment', label: 'Paid back', tone: 'good' },
  { value: 'write_off', label: 'Written off', tone: 'warn' },
  { value: 'reversal', label: 'Undone', tone: 'warn' },
];

function optionOf(options: readonly ErpFieldOption[], value: unknown): ErpFieldOption {
  return (
    options.find((option) => option.value === value) ?? { value: '', label: String(value ?? '—') }
  );
}

export const loanKind = (value: unknown) => optionOf(LOAN_KIND, value);
export const loanStatus = (value: unknown) => optionOf(LOAN_STATUS, value);
export const loanEntryKind = (value: unknown) => optionOf(LOAN_ENTRY, value);

/** "4 months": how long repaying `amount` takes at `monthly`; '' when it cannot be told. */
export function monthsToRepay(amount: number, monthly: number): string {
  if (!(amount > 0) || !(monthly > 0)) return '';
  // A cent's worth of floating-point dust is not another month.
  return countOf(Math.ceil(Number((amount / monthly).toFixed(6))), 'month');
}

/** The repayments and write-offs that can still be undone: not yet, and not by payroll. */
export function undoableEntries(entries: readonly ErpRecord[]): ReadonlySet<string> {
  const undone = new Set(entries.map((e) => String(e['reverses_entry_id'] ?? '')));
  return new Set(
    entries
      .filter((e) => e['entry_type'] === 'repayment' || e['entry_type'] === 'write_off')
      .map((e) => String(e.id ?? ''))
      .filter((id) => id !== '' && !undone.has(id)),
  );
}

function minorUnits(value: unknown, decimals: number): number {
  const factor = 10 ** Math.max(0, Math.floor(decimals));
  return Math.round(num(value) * factor);
}

/** Subtracts two money amounts in integer minor units of `decimals`. */
export function subtractMoney(total: unknown, part: unknown, decimals = 2): number {
  const factor = 10 ** Math.max(0, Math.floor(decimals));
  const diff = minorUnits(total, decimals) - minorUnits(part, decimals);
  return diff > 0 ? diff / factor : 0;
}

/** What unapproved payroll runs hold of a loan: owed, and no longer planned. */
export function onUnapprovedRuns(
  outstanding: unknown,
  planned: readonly ErpRecord[],
  decimals = 2,
): number {
  const factor = 10 ** Math.max(0, Math.floor(decimals));
  const waiting = planned.reduce((sum, item) => sum + minorUnits(item['amount'], decimals), 0);
  const held = minorUnits(outstanding, decimals) - waiting;
  return held > 0 ? held / factor : 0;
}

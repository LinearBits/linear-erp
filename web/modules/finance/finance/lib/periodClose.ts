import { countOf, formatDecimal } from '@erp/kit/format';
import type { ScheduleReview } from './journalSchedule';
import { rangeTitle } from './periods';

/**
 * The month-end close of a fiscal period: what still has to happen before
 * the books for the period are closed (and later locked). Closing does not
 * refuse a period with loose ends, so this list is the review a finance lead
 * does first; each check says what is wrong and where to fix it.
 */

export interface FiscalPeriodRow {
  readonly id: string;
  readonly name: string;
  readonly start: string;
  readonly end: string;
  readonly status: string;
}

const text = (value: unknown): string => (typeof value === 'string' ? value.trim() : '');

export function readPeriods(
  items: readonly Readonly<Record<string, unknown>>[] | undefined,
): FiscalPeriodRow[] {
  return (items ?? [])
    .filter((r) => typeof r['id'] === 'string')
    .map((r) => ({
      id: String(r['id']),
      name:
        text(r['name']) ||
        rangeTitle(text(r['start_date']).slice(0, 10), text(r['end_date']).slice(0, 10)) ||
        'Unnamed period',
      start: text(r['start_date']).slice(0, 10),
      end: text(r['end_date']).slice(0, 10),
      status: text(r['status']).toLowerCase() || 'open',
    }))
    .sort((a, b) => b.start.localeCompare(a.start));
}

/**
 * The period to review first: the oldest open period that has ended, else the
 * open period `today` falls in, else the latest period.
 */
export function defaultClosePeriod(
  periods: readonly FiscalPeriodRow[],
  today: string,
): FiscalPeriodRow | null {
  const open = periods.filter((p) => p.status === 'open');
  const ended = open
    .filter((p) => p.end && p.end < today)
    .sort((a, b) => a.end.localeCompare(b.end));
  if (ended[0]) return ended[0];
  const current = open.find((p) => p.start <= today && today <= p.end);
  return current ?? periods[0] ?? null;
}

export type CheckState = 'ok' | 'warn' | 'bad' | 'unknown';

export interface CloseCheck {
  readonly key: string;
  readonly title: string;
  readonly detail: string;
  readonly state: CheckState;
  /** Where to fix it. */
  readonly to?: string | undefined;
  readonly count?: number | undefined;
}

/** What the close review read; `undefined` = not read (no access, or it failed). */
export interface CloseInputs {
  readonly period: FiscalPeriodRow;
  readonly today: string;
  /** Draft or pending journals dated in the period. */
  readonly unpostedJournals?: number | undefined;
  /** Copies and reversals the period still waits for. */
  readonly schedules?: ScheduleReview | undefined;
  /** POS sale journals waiting to post (any date). */
  readonly pendingSaleJournals?: number | undefined;
  /** Expenses in the period waiting for approval, and approved but unpaid. */
  readonly pendingExpenses?: number | undefined;
  readonly unpaidExpenses?: number | undefined;
  /** Supplier credit notes still in draft (any date), as a return to a supplier leaves one. */
  readonly draftSupplierCredits?: number | undefined;
  readonly trialBalanced?: boolean | undefined;
  readonly trialDifference?: number | undefined;
  /** Receivables/payables subledger against their control accounts at the period end. */
  readonly subledgerBalanced?: boolean | undefined;
  /** Active depreciation schedules, and the last month depreciation was posted for (`YYYY-MM`). */
  readonly activeSchedules?: number | undefined;
  readonly lastDepreciationMonth?: string | undefined;
  /** The day each account's statements are signed off to, for accounts that have a sign-off. */
  readonly signedOffTo?: readonly string[] | undefined;
  /** Filed tax returns with tax still to pay by the period end, and what is left on them. */
  readonly unpaidTaxReturns?: number | undefined;
  readonly unpaidTax?: string | undefined;
  readonly links: {
    readonly journals: string;
    readonly schedules: string;
    readonly saleJournals: string;
    readonly expenses: string;
    readonly supplierCredits: string;
    readonly trialBalance: string;
    readonly subledger: string;
    readonly depreciation: string;
    readonly tax: string;
    readonly bank: string;
  };
}

/** The day each account is signed off to, from completed sign-offs, latest first. */
export function latestSignOffs(
  items: readonly Readonly<Record<string, unknown>>[],
): readonly string[] {
  const latest = new Map<string, string>();
  for (const row of items) {
    const account = text(row['account_id']);
    if (!latest.has(account)) latest.set(account, text(row['statement_date']).slice(0, 10));
  }
  return [...latest.values()];
}

export function closeChecklist(input: CloseInputs): CloseCheck[] {
  const { period, links } = input;
  const checks: CloseCheck[] = [];

  checks.push(
    input.unpostedJournals === undefined
      ? {
          key: 'journals',
          title: 'Unposted journals',
          detail: 'Could not check the journals.',
          state: 'unknown',
          to: links.journals,
        }
      : input.unpostedJournals > 0
        ? {
            key: 'journals',
            title: 'Unposted journals',
            detail: `${countOf(input.unpostedJournals, 'journal is', 'journals are')} dated in the period but not posted. Post or cancel them; after closing only administrators can post into it.`,
            state: 'warn',
            to: links.journals,
            count: input.unpostedJournals,
          }
        : {
            key: 'journals',
            title: 'Unposted journals',
            detail: 'Every journal dated in the period is posted.',
            state: 'ok',
          },
  );

  if (input.schedules) {
    const { unposted, unwritten, unreversed } = input.schedules;
    const open = [
      unposted > 0 && `${countOf(unposted, 'copy', 'copies')} to post`,
      unwritten > 0 && `${countOf(unwritten, 'journal')} still to be copied`,
      unreversed > 0 && `${countOf(unreversed, 'accrual')} not reversed`,
    ].filter((part): part is string => Boolean(part));
    checks.push(
      open.length > 0
        ? {
            key: 'schedules',
            title: 'Repeating journals',
            detail: `The period still waits for ${open.join(', ')}.`,
            state: 'warn',
            to: links.schedules,
            count: unposted + unwritten + unreversed,
          }
        : {
            key: 'schedules',
            title: 'Repeating journals',
            detail: 'Every copy and reversal due in the period is posted.',
            state: 'ok',
            to: links.schedules,
          },
    );
  }

  if (input.pendingSaleJournals !== undefined) {
    checks.push(
      input.pendingSaleJournals > 0
        ? {
            key: 'sale-journals',
            title: 'Till sales waiting to post',
            detail: `${countOf(input.pendingSaleJournals, 'sale journal', 'sale journals')} could not post (an account or period was missing). Fix the cause and retry them.`,
            state: 'bad',
            to: links.saleJournals,
            count: input.pendingSaleJournals,
          }
        : {
            key: 'sale-journals',
            title: 'Till sales waiting to post',
            detail: 'No till sale is waiting for its journal.',
            state: 'ok',
          },
    );
  }

  if (input.pendingExpenses !== undefined || input.unpaidExpenses !== undefined) {
    const pending = input.pendingExpenses ?? 0;
    const unpaid = input.unpaidExpenses ?? 0;
    checks.push(
      pending > 0
        ? {
            key: 'expenses',
            title: 'Expenses waiting for approval',
            detail: `${countOf(pending, 'expense', 'expenses')} in the period ${pending === 1 ? 'is' : 'are'} not approved, so ${pending === 1 ? 'it is' : 'they are'} not in the books yet.${unpaid > 0 ? ` ${countOf(unpaid, 'approved expense is', 'approved expenses are')} still unpaid.` : ''}`,
            state: 'warn',
            to: links.expenses,
            count: pending,
          }
        : {
            key: 'expenses',
            title: 'Expenses waiting for approval',
            detail:
              unpaid > 0
                ? `Every expense is approved; ${countOf(unpaid, 'approved expense is', 'approved expenses are')} owed until paid.`
                : 'Every expense in the period is approved.',
            state: 'ok',
            to: unpaid > 0 ? links.expenses : undefined,
          },
    );
  }

  if (input.draftSupplierCredits) {
    checks.push({
      key: 'supplier-credits',
      title: 'Draft supplier credit notes',
      detail: `${countOf(input.draftSupplierCredits, 'supplier credit note is', 'supplier credit notes are')} not issued, so what is owed to those suppliers is shown too high. Issue or cancel them.`,
      state: 'warn',
      to: links.supplierCredits,
      count: input.draftSupplierCredits,
    });
  }

  checks.push(
    input.trialBalanced === undefined
      ? {
          key: 'trial',
          title: 'Trial balance',
          detail: 'Could not read the trial balance.',
          state: 'unknown',
          to: links.trialBalance,
        }
      : input.trialBalanced
        ? {
            key: 'trial',
            title: 'Trial balance',
            detail: 'Debits equal credits at the period end.',
            state: 'ok',
            to: links.trialBalance,
          }
        : {
            key: 'trial',
            title: 'Trial balance',
            detail: `Debits and credits differ by ${formatDecimal(Math.abs(input.trialDifference ?? 0))} at the period end.`,
            state: 'bad',
            to: links.trialBalance,
          },
  );

  if (input.subledgerBalanced !== undefined) {
    checks.push(
      input.subledgerBalanced
        ? {
            key: 'subledger',
            title: 'Receivables and payables',
            detail: 'Open invoices and bills agree with their control accounts.',
            state: 'ok',
          }
        : {
            key: 'subledger',
            title: 'Receivables and payables',
            detail:
              'Open invoices or bills do not add up to their control account. Look for journals posted straight to receivables or payables.',
            state: 'warn',
            to: links.subledger,
          },
    );
  }

  if (input.activeSchedules !== undefined && input.activeSchedules > 0) {
    const due = period.end.slice(0, 7);
    const posted = input.lastDepreciationMonth ?? '';
    checks.push(
      posted >= due
        ? {
            key: 'depreciation',
            title: 'Depreciation',
            detail: `Posted through ${posted}.`,
            state: 'ok',
            to: links.depreciation,
          }
        : {
            key: 'depreciation',
            title: 'Depreciation',
            detail: `${countOf(input.activeSchedules, 'asset depreciates', 'assets depreciate')}, but depreciation is posted only through ${posted || 'no month yet'}. Run depreciation for ${due}.`,
            state: 'warn',
            to: links.depreciation,
          },
    );
  }

  const signedOff = input.signedOffTo ?? [];
  const behind = signedOff.filter((day) => day < period.end).sort();
  checks.push(
    signedOff.length === 0
      ? {
          key: 'bank',
          title: 'Bank reconciliation',
          detail: 'Match the bank statement for the period to the ledger, then sign it off.',
          state: 'unknown',
          to: links.bank,
        }
      : behind.length > 0
        ? {
            key: 'bank',
            title: 'Bank reconciliation',
            detail: `${countOf(behind.length, 'account is', 'accounts are')} not signed off to the period end; the oldest stops at ${behind[0]}.`,
            state: 'warn',
            to: links.bank,
            count: behind.length,
          }
        : {
            key: 'bank',
            title: 'Bank reconciliation',
            detail: `${countOf(signedOff.length, 'account is', 'accounts are')} signed off through the period.`,
            state: 'ok',
            to: links.bank,
          },
  );

  if (input.unpaidTaxReturns !== undefined) {
    checks.push(
      input.unpaidTaxReturns > 0
        ? {
            key: 'tax',
            title: 'Unpaid tax returns',
            detail: `${countOf(input.unpaidTaxReturns, 'filed return has', 'filed returns have')} ${input.unpaidTax ?? 'tax'} left to pay. Record the payment if you have made it; otherwise it stays in the books as owed.`,
            state: 'warn',
            to: links.tax,
            count: input.unpaidTaxReturns,
          }
        : {
            key: 'tax',
            title: 'Unpaid tax returns',
            detail: 'No filed return was due by the period end and is still unpaid.',
            state: 'ok',
            to: links.tax,
          },
    );
  }


  if (period.end && period.end >= input.today) {
    checks.unshift({
      key: 'ended',
      title: 'Period end',
      detail: `The period runs until ${period.end}; closing it early stops postings into the rest of it.`,
      state: 'warn',
    });
  }
  return checks;
}

export interface CloseSummary {
  readonly done: number;
  readonly total: number;
  readonly blockers: number;
  readonly warnings: number;
}

export function closeSummary(checks: readonly CloseCheck[]): CloseSummary {
  return {
    done: checks.filter((c) => c.state === 'ok').length,
    total: checks.length,
    blockers: checks.filter((c) => c.state === 'bad').length,
    warnings: checks.filter((c) => c.state === 'warn').length,
  };
}

/** The lifecycle step a period can take next, by status. */
export function periodActions(status: string): readonly ('close' | 'reopen' | 'lock')[] {
  switch (status) {
    case 'open':
      return ['close'];
    case 'closed':
      return ['reopen', 'lock'];
    default:
      return [];
  }
}

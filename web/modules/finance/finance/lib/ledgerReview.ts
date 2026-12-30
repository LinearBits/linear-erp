import { callErpFunction } from '@erp-platform/api/client';
import { matchTerms } from '@erp/kit/termSearch';

/**
 * The ledger review (`getLedgerAnomalies`): the posted journals of a window
 * that are worth a second look, and a first-digit test of the window's
 * amounts. A journal listed here is a question, not an error.
 */

type AnomalyKind =
  | 'duplicate'
  | 'unusual_amount'
  | 'new_pairing'
  | 'backdated'
  | 'postdated'
  | 'round_amount';

type Severity = 'high' | 'medium' | 'low';

export interface AnomalyReason {
  readonly kind: string;
  readonly severity: Severity;
  readonly detail: string;
  readonly account_id?: string | undefined;
  readonly account_name?: string | undefined;
  readonly other_account_id?: string | undefined;
  readonly other_account_name?: string | undefined;
  /** The journal a duplicate repeats. */
  readonly twin_id?: string | undefined;
  readonly amount?: number | undefined;
  /** The account's usual amount an unusual one is held against. */
  readonly typical?: number | undefined;
}

export interface LedgerFlag {
  readonly journal_id: string;
  readonly number: string;
  readonly description: string;
  readonly date: string;
  readonly posted: string;
  readonly posted_by: string;
  /** Entered by a person, not written by a sale, a bill or a run. */
  readonly manual: boolean;
  readonly amount: number;
  readonly reasons: readonly AnomalyReason[];
  readonly severity: Severity;
  readonly score: number;
}

export interface DigitShare {
  readonly digit: number;
  readonly count: number;
  /** How often the digit leads, and how often Benford's law says it should (0 to 100). */
  readonly share: number;
  readonly expected: number;
}

type Conformity = 'close' | 'acceptable' | 'marginal' | 'nonconforming';

export interface BenfordTest {
  readonly lines: number;
  readonly deviation: number;
  readonly conformity: Conformity;
  readonly digits: readonly DigitShare[];
}

export interface LedgerReview {
  readonly as_of: string;
  readonly from: string;
  readonly days: number;
  readonly summary: {
    readonly journals: number;
    readonly manual: number;
    readonly flagged: number;
    readonly by_kind: Readonly<Record<string, number>>;
  };
  readonly flags: readonly LedgerFlag[];
  /** Null when the window holds too few amounts to test. */
  readonly benford: BenfordTest | null;
  readonly truncated: boolean;
  /** The ledger holds more than one review reads. */
  readonly incomplete: boolean;
}

/** The windows the page offers, in days. */
export const REVIEW_WINDOWS = ['30', '90', '180', '365'] as const;
export type ReviewWindow = (typeof REVIEW_WINDOWS)[number];

export function reviewWindowLabel(days: ReviewWindow): string {
  if (days === '30') return '30 days';
  return days === '365' ? '12 months' : `${Number(days) / 30} months`;
}

export function fetchLedgerReview(days: number, signal?: AbortSignal): Promise<LedgerReview> {
  return callErpFunction<LedgerReview>('getLedgerAnomalies', { days }, signal);
}

const KIND_LABELS: Readonly<Record<AnomalyKind, string>> = {
  duplicate: 'Posted twice',
  unusual_amount: 'Unusual amount',
  new_pairing: 'New pairing of accounts',
  backdated: 'Entered late',
  postdated: 'Dated ahead',
  round_amount: 'Round sum',
};

/** A reason's name; one this page does not know yet keeps its own. */
export function kindLabel(kind: string): string {
  return KIND_LABELS[kind as AnomalyKind] ?? kind;
}

type Tone = 'good' | 'accent' | 'warn' | 'bad' | 'muted';

const SEVERITY: Readonly<Record<Severity, { readonly label: string; readonly tone: Tone }>> = {
  high: { label: 'Look first', tone: 'bad' },
  medium: { label: 'Worth a look', tone: 'warn' },
  low: { label: 'Minor', tone: 'muted' },
};

export function severityCopy(severity: string) {
  return SEVERITY[severity as Severity] ?? SEVERITY.low;
}

/** The journal's name in a list: its number, or that it has none. */
export function journalName(flag: Pick<LedgerFlag, 'number'>): string {
  return flag.number || 'Unnumbered journal';
}

export function filterFlags(
  flags: readonly LedgerFlag[],
  query: string,
  kind: string,
  priority: string,
): readonly LedgerFlag[] {
  const matches = matchTerms(query);
  return flags.filter((flag) => {
    if (priority && flag.severity !== priority) return false;
    if (kind && !flag.reasons.some((reason) => reason.kind === kind)) return false;
    return matches(
      journalName(flag),
      flag.description,
      flag.date,
      flag.posted,
      flag.manual ? 'By hand' : 'By the system',
      ...flag.reasons.flatMap((reason) => [
        kindLabel(reason.kind),
        reason.detail,
        reason.account_name ?? '',
        reason.other_account_name ?? '',
      ]),
    );
  });
}

export function reviewExport(flags: readonly LedgerFlag[], currency: string, decimals: number) {
  return flags.map((flag) => [
    journalName(flag),
    flag.date,
    flag.posted,
    flag.manual ? 'By hand' : 'By the system',
    severityCopy(flag.severity).label,
    flag.amount.toFixed(decimals),
    currency,
    flag.description,
    flag.reasons.map((reason) => kindLabel(reason.kind)).join(' · '),
    flag.reasons
      .flatMap((reason) => [reason.account_name, reason.other_account_name])
      .filter(Boolean)
      .join(' · '),
    flag.reasons.map((reason) => reason.detail).join(' · '),
  ]);
}

/** The summary's counts by reason, the most frequent first. */
export function kindCounts(
  byKind: Readonly<Record<string, number>>,
): readonly { readonly kind: string; readonly count: number }[] {
  return Object.entries(byKind)
    .filter(([, count]) => count > 0)
    .map(([kind, count]) => ({ kind, count }))
    .sort((a, b) => b.count - a.count || a.kind.localeCompare(b.kind));
}

const CONFORMITY: Readonly<
  Record<Conformity, { readonly label: string; readonly tone: Tone; readonly hint: string }>
> = {
  close: {
    label: 'As expected',
    tone: 'good',
    hint: 'The amounts lead with the digits trade usually gives.',
  },
  acceptable: {
    label: 'Near expected',
    tone: 'good',
    hint: 'A small drift from what trade usually gives.',
  },
  marginal: {
    label: 'Drifting',
    tone: 'warn',
    hint: 'Some first digits appear more often than they should.',
  },
  nonconforming: {
    label: 'Unusual',
    tone: 'bad',
    hint: 'First digits are far from what trade usually gives: look at the digits that stand out.',
  },
};

/** How the first-digit test came out, in words; null test: too few amounts. */
export function conformityCopy(test: BenfordTest | null): {
  readonly label: string;
  readonly tone: Tone;
  readonly hint: string;
} {
  if (!test)
    return {
      label: 'Too few amounts',
      tone: 'muted',
      hint: 'The test needs at least a thousand amounts.',
    };
  return CONFORMITY[test.conformity] ?? CONFORMITY.acceptable;
}

/** The digits that lead more often than expected by two points or more, the furthest first. */
export function digitsThatStandOut(test: BenfordTest | null): readonly DigitShare[] {
  if (!test) return [];
  return test.digits
    .filter((digit) => digit.share - digit.expected >= 2)
    .sort((a, b) => b.share - b.expected - (a.share - a.expected));
}

/** "4", "4 and 9", "4, 9 and 8". */
export function digitList(digits: readonly DigitShare[]): string {
  const names = digits.map((digit) => String(digit.digit));
  const last = names.pop();
  if (last === undefined) return '';
  return names.length ? `${names.join(', ')} and ${last}` : last;
}

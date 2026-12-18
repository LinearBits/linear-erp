import { callErpFunction } from '@erp-platform/api/client';
import { recordPath } from './links';

/**
 * Three-way matching (`getBillMatching`): each open supplier bill held against
 * the goods receipt it is for. Quantities are compared with what was received
 * and prices with the purchase order's.
 */

type MatchVerdict =
  | 'matched'
  | 'price'
  | 'quantity'
  | 'price_and_quantity'
  | 'currency'
  | 'no_receipt';

type MatchIssue =
  | 'over_billed'
  | 'under_billed'
  | 'price_above'
  | 'price_below'
  | 'not_received'
  | 'not_billed';

export interface MatchTolerance {
  readonly price_percent: number;
  readonly quantity_percent: number;
}

export interface LineMatch {
  readonly product_id?: string | undefined;
  readonly description: string;
  readonly ordered: number;
  readonly received: number;
  readonly billed: number;
  readonly ordered_price: number;
  readonly billed_price: number;
  /** What the bill charges beyond the received quantity at the ordered price. */
  readonly variance: number;
  readonly issues: readonly string[];
  readonly exception: boolean;
}

export interface BillMatch {
  readonly bill_id: string;
  readonly number: string;
  readonly supplier_id: string;
  readonly supplier_name: string;
  readonly supplier_ref: string;
  readonly status: string;
  readonly currency: string;
  readonly date: string;
  readonly total: number;
  readonly receipt_id: string;
  readonly receipt_number: string;
  readonly purchase_order_id: string;
  readonly purchase_order_number: string;
  /** Days a draft bill has waited since its goods were received. */
  readonly days_waiting: number;
  /** Other bills on the same receipt taken off what was received before this one was held against the rest. */
  readonly earlier_bills: number;
  readonly verdict: string;
  readonly lines: readonly LineMatch[];
  readonly billed: number;
  readonly expected: number;
  readonly variance: number;
}

export interface BillMatching {
  readonly as_of: string;
  readonly tolerance: MatchTolerance;
  readonly summary: {
    readonly bills: number;
    readonly matched: number;
    readonly exceptions: number;
    readonly no_receipt: number;
    readonly awaiting_bill: number;
  };
  readonly bills: readonly BillMatch[];
  readonly truncated: boolean;
}

/** The price tolerances offered, in percent of the ordered price. */
export const PRICE_TOLERANCES = ['0', '1', '2', '5'] as const;
export type PriceTolerance = (typeof PRICE_TOLERANCES)[number];
/** The over-billing allowances offered, in percent of the received quantity. */
export const QUANTITY_TOLERANCES = ['0', '2', '5'] as const;
export type QuantityTolerance = (typeof QUANTITY_TOLERANCES)[number];

export function fetchBillMatching(
  tolerance: MatchTolerance,
  signal?: AbortSignal,
): Promise<BillMatching> {
  return callErpFunction<BillMatching>('getBillMatching', { tolerance }, signal);
}

type Tone = 'muted' | 'good' | 'warn' | 'bad';

const VERDICTS: Readonly<Record<MatchVerdict, { readonly label: string; readonly tone: Tone }>> = {
  matched: { label: 'Matches', tone: 'good' },
  price: { label: 'Price differs', tone: 'bad' },
  quantity: { label: 'Quantity differs', tone: 'bad' },
  price_and_quantity: { label: 'Price and quantity differ', tone: 'bad' },
  currency: { label: 'Another currency', tone: 'bad' },
  no_receipt: { label: 'No goods receipt', tone: 'warn' },
};

export function verdictCopy(verdict: string): { readonly label: string; readonly tone: Tone } {
  return (
    VERDICTS[verdict as MatchVerdict] ?? { label: verdict.replaceAll('_', ' '), tone: 'muted' }
  );
}

const ISSUES: Readonly<Record<MatchIssue, string>> = {
  over_billed: 'Billed more than received',
  under_billed: 'Billed less than received',
  price_above: 'Above the ordered price',
  price_below: 'Below the ordered price',
  not_received: 'Not on the receipt',
  not_billed: 'Not on the bill',
};

export function issueLabel(issue: string): string {
  return ISSUES[issue as MatchIssue] ?? issue.replaceAll('_', ' ');
}

/** True for a bill a person has to settle: every verdict but a match and a missing receipt. */
export function isException(match: Pick<BillMatch, 'verdict'>): boolean {
  return match.verdict !== 'matched' && match.verdict !== 'no_receipt';
}

/** True when the bill's figures were held against a receipt's: not for a missing receipt or another currency. */
export function isCompared(match: Pick<BillMatch, 'verdict'>): boolean {
  return match.verdict !== 'no_receipt' && match.verdict !== 'currency';
}

/** The issues of a bill's exception lines, each once, in the order they appear. */
function exceptionIssues(match: BillMatch): string[] {
  const seen = new Set<string>();
  for (const line of match.lines) {
    if (!line.exception) continue;
    for (const issue of line.issues) seen.add(issueLabel(issue).toLowerCase());
  }
  return [...seen];
}

/** What to do about a bill, in a sentence. `money` formats in the bill's currency. */
export function nextStep(match: BillMatch, money: (value: number) => string): string {
  switch (match.verdict) {
    case 'matched': {
      // A match is not always to the cent: a bill may charge for less than
      // was received, or differ by less than the tolerance chosen.
      const said =
        match.variance === 0
          ? 'It says what was received at the ordered prices.'
          : match.variance < 0
            ? `It charges ${money(-match.variance)} less than what was received at the ordered prices, which is not held against it.`
            : `It charges ${money(match.variance)} more than what was received at the ordered prices, inside the tolerance chosen.`;
      return match.status === 'draft'
        ? `${said} Check it against the supplier’s invoice and issue it.`
        : said;
    }
    case 'no_receipt':
      return 'No goods receipt is linked to this bill, so there is nothing to hold it against. Check it was not also entered from a receipt.';
    case 'currency':
      return 'The bill is in another currency than its goods receipt. Its prices cannot be compared until one of them is corrected.';
    default: {
      // Lead with what is wrong on the lines: an over-priced line and a line
      // billed short can net to nothing, or to less than was received.
      const issues = exceptionIssues(match);
      const what = issues.length ? `Lines are ${issues.join(', ')}. ` : '';
      const net =
        match.variance > 0
          ? `In all it charges ${money(match.variance)} more than what was received at the ordered prices.`
          : match.variance < 0
            ? `In all it charges ${money(-match.variance)} less than what was received at the ordered prices.`
            : 'In all it comes to what was received at the ordered prices.';
      return `${what}${net} Agree the difference with the supplier or correct the bill before it is paid.`;
    }
  }
}

/** Says when other bills on the receipt came first; empty when this is the only one so far. */
export function earlierBillsNote(match: Pick<BillMatch, 'earlier_bills'>): string {
  if (match.earlier_bills <= 0) return '';
  return match.earlier_bills === 1
    ? 'Another bill on this receipt comes before this one: what it charges for was taken off what was received.'
    : `${match.earlier_bills} other bills on this receipt come before this one: what they charge for was taken off what was received.`;
}

export function billPath(billId: string): string {
  return recordPath('finance', 'bills', billId);
}

export function daysLabel(days: number): string {
  return days === 1 ? '1 day' : `${days} days`;
}

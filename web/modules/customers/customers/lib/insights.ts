import { erpModulePath } from '@erp/erpPaths';

/**
 * The customer base scored on how recently, how often and how much each
 * customer bought (`getCustomerInsights`).
 */

type ValueSegment =
  | 'champions'
  | 'loyal'
  | 'new'
  | 'promising'
  | 'needs_attention'
  | 'at_risk'
  | 'lost';

export type ChurnRisk = 'low' | 'medium' | 'high';

export interface CustomerScore {
  readonly customer_id: string;
  readonly name: string;
  readonly email: string;
  readonly phone: string;
  readonly orders: number;
  readonly spent: number;
  readonly average_order: number;
  readonly first_order: string;
  readonly last_order: string;
  readonly recency_days: number;
  /** 1 to 5 against the other customers who bought in the window. */
  readonly recency: number;
  readonly frequency: number;
  readonly monetary: number;
  readonly segment: ValueSegment;
  /** The customer's own average days between purchases. */
  readonly usual_gap_days: number;
  readonly expected_next: string;
  /** Days since the last purchase over the usual gap: above 1 is late. */
  readonly overdue_ratio: number;
  readonly churn_risk: ChurnRisk;
}

export interface SegmentSummary {
  readonly segment: ValueSegment;
  readonly customers: number;
  readonly spent: number;
  /** Part of all the takings, 0 to 100. */
  readonly share: number;
}

export interface InsightSummary {
  readonly customers: number;
  readonly repeat: number;
  readonly spent: number;
  readonly repeat_rate: number;
  readonly average_order: number;
  /** The part of the takings the best-spending fifth of customers brought. */
  readonly top_fifth_share: number;
  readonly typical_gap_days: number;
  readonly at_risk_spent: number;
  readonly at_risk_customers: number;
  readonly segments: readonly SegmentSummary[];
}

export interface CustomerInsights {
  readonly as_of: string;
  readonly days: number;
  readonly summary: InsightSummary;
  readonly best: readonly CustomerScore[];
  readonly win_back: readonly CustomerScore[];
  readonly truncated: boolean;
}

export const WINDOW_CHOICES = ['90', '180', '365'] as const;
export type WindowChoice = (typeof WINDOW_CHOICES)[number];

export const WINDOW_LABELS: Readonly<Record<WindowChoice, string>> = {
  '90': '90 days',
  '180': '6 months',
  '365': '12 months',
};

type Tone = 'good' | 'accent' | 'warn' | 'bad' | 'muted';

const SEGMENTS: Readonly<
  Record<ValueSegment, { readonly label: string; readonly hint: string; readonly tone: Tone }>
> = {
  champions: { label: 'Champions', hint: 'Bought lately, often, and a lot.', tone: 'good' },
  loyal: { label: 'Loyal', hint: 'Buy often or a lot, and still do.', tone: 'good' },
  new: { label: 'New', hint: 'First purchase lately.', tone: 'accent' },
  promising: { label: 'Promising', hint: 'Bought lately, little so far.', tone: 'accent' },
  needs_attention: {
    label: 'Needs attention',
    hint: 'Starting to slip: later than usual, or middling all round.',
    tone: 'warn',
  },
  at_risk: {
    label: 'At risk',
    hint: 'Used to buy often or a lot, and has stopped.',
    tone: 'bad',
  },
  lost: { label: 'Lost', hint: 'Bought little, long ago.', tone: 'muted' },
};

export function segmentCopy(segment: string) {
  return SEGMENTS[segment as ValueSegment] ?? { label: segment, hint: '', tone: 'muted' as const };
}

export const RISK: Readonly<
  Record<ChurnRisk, { readonly label: string; readonly tone: 'good' | 'warn' | 'bad' }>
> = {
  low: { label: 'On rhythm', tone: 'good' },
  medium: { label: 'Late', tone: 'warn' },
  high: { label: 'Long overdue', tone: 'bad' },
};

/** "6 days ago", "today". */
export function daysAgo(days: number): string {
  if (days <= 0) return 'today';
  return days === 1 ? '1 day ago' : `${days} days ago`;
}

/** "every 31 days" for a customer's own rhythm; whole days. */
export function rhythmLabel(gapDays: number): string {
  const days = Math.max(1, Math.round(gapDays));
  return days === 1 ? 'every day' : `every ${days} days`;
}

/** How late the next purchase is against the customer's rhythm: "3.5× their usual gap". */
export function overdueLabel(score: Pick<CustomerScore, 'overdue_ratio' | 'churn_risk'>): string {
  if (score.churn_risk === 'low') return 'Within their usual gap';
  return `${score.overdue_ratio.toFixed(1)}× their usual gap`;
}

/** The customer's profile screen. */
export function profilePath(customerId: string): string {
  return `${erpModulePath('customers', 'profile')}?id=${encodeURIComponent(customerId)}`;
}

/** How concentrated the takings are, in a planner's words. */
export function concentrationNote(summary: InsightSummary): string {
  if (summary.customers === 0) return 'No purchases in this window';
  if (summary.top_fifth_share >= 80) return 'A few customers carry the business';
  if (summary.top_fifth_share >= 50) return 'The best fifth brings more than half';
  return 'Takings are spread across customers';
}

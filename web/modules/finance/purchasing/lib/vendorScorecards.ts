import { erpModulePath } from '@erp/erpPaths';
import { callErpFunction } from '@erp-platform/api/client';

/**
 * Supplier scorecards (`getVendorScorecards`): each supplier scored on whether
 * goods came by the promised day and in full, whether bills charged the
 * ordered prices, and what receiving recorded about quality.
 */

type Grade = 'A' | 'B' | 'C' | 'D';

export interface ScoreWeights {
  readonly on_time: number;
  readonly in_full: number;
  readonly price: number;
  readonly quality: number;
}

export interface VendorScorecard {
  readonly supplier_id: string;
  readonly name: string;
  readonly code: string;
  readonly status: string;
  /** Orders placed in the window and their total in the company currency. */
  readonly orders: number;
  readonly spend: number;
  /** Orders promised for a day in the window that has passed: what delivery is measured on. */
  readonly orders_due: number;
  /** Rates are 0 to 100; null when the window holds nothing to measure them from. */
  readonly on_time_rate: number | null;
  readonly in_full_rate: number | null;
  readonly late_days: number | null;
  readonly lead_time_days: number | null;
  readonly overdue_orders: number;
  readonly overdue_quantity: number;
  readonly price_rate: number | null;
  readonly billed_lines: number;
  readonly quality_rate: number | null;
  readonly receipts: number;
  readonly score: number | null;
  /** Empty when nothing could be measured. */
  readonly grade: Grade | '';
  /** The score rests on fewer than three orders due. */
  readonly thin: boolean;
}

interface ScorecardSummary {
  readonly suppliers: number;
  readonly scored: number;
  readonly spend: number;
  readonly grades: Readonly<Partial<Record<Grade, number>>>;
  readonly overdue_orders: number;
}

export interface VendorScorecards {
  readonly as_of: string;
  readonly from: string;
  readonly days: number;
  readonly weights: ScoreWeights;
  readonly summary: ScorecardSummary;
  readonly suppliers: readonly VendorScorecard[];
  readonly truncated: boolean;
}

/** The windows the page offers, in days. */
export const SCORE_WINDOWS = ['90', '180', '365'] as const;
export type ScoreWindow = (typeof SCORE_WINDOWS)[number];

export function windowLabel(days: ScoreWindow): string {
  return days === '365' ? '12 months' : `${Number(days) / 30} months`;
}

export function fetchVendorScorecards(
  days: number,
  signal?: AbortSignal,
): Promise<VendorScorecards> {
  return callErpFunction<VendorScorecards>('getVendorScorecards', { days, limit: 200 }, signal);
}

type Tone = 'good' | 'accent' | 'warn' | 'bad' | 'muted';

const GRADE_TONES: Readonly<Record<Grade, Tone>> = { A: 'good', B: 'accent', C: 'warn', D: 'bad' };

/** The chip for a supplier's grade; one that could not be scored says so. */
export function gradeCopy(card: Pick<VendorScorecard, 'grade' | 'score'>): {
  readonly label: string;
  readonly tone: Tone;
} {
  if (!card.grade || card.score === null) return { label: 'Not scored', tone: 'muted' };
  // Rounded down: a 59.6 is a D, and must not read as the 60 a C starts at.
  return { label: `${card.grade} · ${Math.floor(card.score)}`, tone: GRADE_TONES[card.grade] };
}

/** Keep the report's one decimal place, including rates just below 100%. */
export function rateText(rate: number | null): string {
  return rate === null ? '—' : `${Math.round(rate * 10) / 10}%`;
}

export function weightedMeasures(card: VendorScorecard, weights: ScoreWeights) {
  const parts = [
    { label: 'Units on time', rate: card.on_time_rate, weight: weights.on_time },
    { label: 'Units received', rate: card.in_full_rate, weight: weights.in_full },
    { label: 'Price within tolerance', rate: card.price_rate, weight: weights.price },
    { label: 'Problem-free receipts', rate: card.quality_rate, weight: weights.quality },
  ];
  const total = parts.reduce(
    (sum, part) => sum + (part.rate !== null && part.weight > 0 ? part.weight : 0),
    0,
  );
  return parts.map((part) => ({
    label: part.label,
    rate: part.rate,
    share: total > 0 && part.rate !== null && part.weight > 0 ? (100 * part.weight) / total : null,
  }));
}

/** The tone of one rate: good from 95, a warning under 85, bad under 70. */
export function rateTone(rate: number | null): Tone {
  if (rate === null) return 'muted';
  if (rate >= 95) return 'good';
  if (rate >= 85) return 'accent';
  return rate >= 70 ? 'warn' : 'bad';
}

/** "3 days", "1 day", "10.5 days". */
export function daysText(days: number | null): string {
  if (days === null) return '—';
  const shown = Number.isInteger(days) ? String(days) : days.toFixed(1);
  return days === 1 ? '1 day' : `${shown} days`;
}

/** The supplier's own page. */
export function supplierPath(supplierId: string): string {
  return erpModulePath('purchasing', `suppliers/${encodeURIComponent(supplierId)}`);
}

/** What the score rests on and what stands out, most pressing first. */
export function cardNotes(card: VendorScorecard): string[] {
  const out: string[] = [];
  if (card.overdue_orders > 0)
    out.push(
      card.overdue_orders === 1
        ? '1 order is past its promised day and still short.'
        : `${card.overdue_orders} orders are past their promised day and still short.`,
    );
  if (card.late_days !== null)
    out.push(`What came late came ${daysText(card.late_days)} late on average.`);
  if (card.price_rate !== null && card.price_rate < 100) {
    out.push(
      `${rateText(card.price_rate)} of ${card.billed_lines} compared ${card.billed_lines === 1 ? 'line was' : 'lines were'} within price tolerance.`,
    );
  }
  if (card.score === null)
    out.push(
      'Nothing to score yet: no order was due in this window, and no bill or inspection was recorded.',
    );
  else if (card.orders_due === 0)
    out.push(
      'No order was due in this window, so delivery could not be measured: the score rests on price and quality alone.',
    );
  else if (card.thin)
    out.push(
      card.orders_due === 1
        ? 'The score rests on 1 order due: a first impression.'
        : `The score rests on ${card.orders_due} orders due: a first impression.`,
    );
  if (card.quality_rate === null && card.receipts > 0)
    out.push('Receiving recorded no inspection result, so quality is not part of the score.');
  if (card.price_rate === null && card.receipts > 0)
    out.push('No billed lines could be compared, so price is not part of the score.');
  return out;
}

/** How the score is put together, for the page's footnote. */
export function weightsNote(weights: ScoreWeights): string {
  return `The score weighs on-time delivery ${weights.on_time}, delivery in full ${weights.in_full}, price ${weights.price} and quality ${weights.quality}; a measure with nothing to go on is left out and the others share its weight.`;
}

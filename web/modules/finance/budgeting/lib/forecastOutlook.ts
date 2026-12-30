import { niceTicks } from '@erp/kit/trendChart';
import type { ErpRecord } from '@erp/kit/entity';

/**
 * A demand forecast model against what happened (`getForecastOutlook`): what
 * training measured (the model's `fit_summary`), the predictions with the
 * range each should fall in, and the demand recorded since.
 */

/** Forecasts measured against the demand that followed, in the product's units. */
interface FitMetrics {
  readonly forecasts: number;
  readonly mae: number;
  readonly rmse: number;
  /** Mean of forecast − demand: positive over-forecasts. */
  readonly bias: number;
  /** Total absolute error as a percentage of total demand. */
  readonly wape: number | null;
  /** Error against repeating the previous period: below 1 beats that. */
  readonly mase: number | null;
}

interface HistoryPeriod {
  readonly period_start: string;
  readonly label: string;
  readonly demand: number;
  /** The forecast made for this period from the ones before it. */
  readonly fitted: number | null;
}

export interface CandidateSummary {
  readonly method: string;
  readonly parameters: Readonly<Record<string, number>>;
  readonly replay: FitMetrics;
  readonly selected: boolean;
}

export interface DemandProfile {
  readonly class: string;
  readonly adi: number;
  readonly cv2: number;
  readonly zero_share: number;
}

export interface FitSummary {
  readonly method: string;
  readonly parameters: Readonly<Record<string, number>>;
  readonly coverage_percent: number;
  readonly sigma: number;
  readonly in_sample: FitMetrics;
  /** Forecasts of periods the method had not seen; null on a history too short to hold any back. */
  readonly replay: FitMetrics | null;
  readonly profile: DemandProfile;
  /** The methods an automatic model compared, best first. */
  readonly candidates: readonly CandidateSummary[];
  readonly history: readonly HistoryPeriod[];
}

export interface OutlookPeriod {
  readonly period_start: string;
  readonly period_end: string;
  readonly label: string;
  readonly predicted: number;
  readonly lower: number | null;
  readonly upper: number | null;
  /** Demand so far in a period that has started; null for one still ahead. */
  readonly actual: number | null;
  /** The period has ended, so `actual` is final. */
  readonly closed: boolean;
}

export interface Tracking {
  readonly periods: number;
  readonly mae: number;
  readonly bias: number;
  readonly within_range: number;
  /** Closed periods whose demand came in over, and under, their predicted range. */
  readonly above: number;
  readonly below: number;
  /** Sum of the errors over their mean absolute size; it cannot pass the periods compared. */
  readonly signal: number | null;
  /** The forecast keeps missing to one side: by its signal, or by leaving its range twice. */
  readonly drifting: boolean;
}

export interface ForecastOutlook {
  readonly model: ErpRecord;
  readonly periods: readonly OutlookPeriod[];
  readonly tracking: Tracking | null;
}

const METHOD_LABELS: Readonly<Record<string, string>> = {
  auto: 'Automatic',
  exponential_smoothing: 'Exponential smoothing',
  moving_average: 'Moving average',
  holt_linear: 'Trend',
  holt_winters: 'Trend and season',
  croston: 'Occasional demand',
};

export function methodLabel(method: unknown): string {
  return typeof method === 'string' && method ? (METHOD_LABELS[method] ?? method) : '—';
}

/** How a product sells, in a planner's words. */
const PROFILE_COPY: Readonly<Record<string, { readonly label: string; readonly hint: string }>> = {
  smooth: { label: 'Steady', hint: 'Sells most periods in similar quantities.' },
  erratic: { label: 'Erratic', hint: 'Sells most periods, in quantities that vary a lot.' },
  intermittent: { label: 'Occasional', hint: 'Sells in some periods only, in similar quantities.' },
  lumpy: { label: 'Lumpy', hint: 'Sells in some periods only, in quantities that vary a lot.' },
  none: { label: 'No demand', hint: 'Nothing sold in the periods the model looked at.' },
};

export function profileCopy(profile: DemandProfile | undefined): {
  readonly label: string;
  readonly hint: string;
} {
  return PROFILE_COPY[profile?.class ?? ''] ?? { label: '—', hint: '' };
}

const isRecord = (value: unknown): value is Record<string, unknown> =>
  typeof value === 'object' && value !== null && !Array.isArray(value);

/** The model's stored fit summary, or null for a model not trained since summaries were kept. */
export function fitSummaryOf(model: ErpRecord | undefined): FitSummary | null {
  const raw = model?.fit_summary;
  if (!isRecord(raw) || typeof raw.method !== 'string' || !Array.isArray(raw.history)) return null;
  return {
    ...(raw as unknown as FitSummary),
    candidates: Array.isArray(raw.candidates) ? (raw.candidates as CandidateSummary[]) : [],
  };
}

export type PeriodState = 'ahead' | 'open' | 'closed';

export function periodState(period: OutlookPeriod): PeriodState {
  if (period.actual === null) return 'ahead';
  return period.closed ? 'closed' : 'open';
}

/** Whether a closed period's demand landed inside its range; null while it cannot be judged. */
export function landedInRange(period: OutlookPeriod): boolean | null {
  if (!period.closed || period.actual === null || period.lower === null || period.upper === null)
    return null;
  return period.actual >= period.lower && period.actual <= period.upper;
}

/** The server's tracking convention is forecast minus actual, positive for over-forecasting. */
export function forecastError(period: OutlookPeriod): number | null {
  if (!period.closed || period.actual === null) return null;
  return Math.round((period.predicted - period.actual) * 10_000) / 10_000;
}

export function periodLabel(period: OutlookPeriod): string {
  const state = periodState(period);
  if (state === 'ahead') return 'Ahead';
  if (state === 'open') return 'In progress';
  const landed = landedInRange(period);
  if (landed === null) return 'Closed';
  if (landed) return 'Inside the range';
  return period.actual! > period.upper! ? 'Above the range' : 'Below the range';
}

export type DriftTone = 'good' | 'warn' | 'bad';

/** The tracking signal at which a forecast is taken to be drifting. */
const DRIFT_SIGNAL = 4;

/**
 * Bad once the ERP calls the forecast drifting; a warning when it leans one
 * way (a signal past 60% of the mark) or one period has left its range.
 */
export function driftTone(tracking: Tracking | null): DriftTone {
  if (!tracking) return 'good';
  if (tracking.drifting) return 'bad';
  const leaning = Math.abs(tracking.signal ?? 0) > DRIFT_SIGNAL * 0.6;
  return leaning || tracking.above + tracking.below > 0 ? 'warn' : 'good';
}

/** The state of a forecast since it was trained, in two words. */
export function trackingLabel(tracking: Tracking | null): string {
  if (!tracking) return 'Too early';
  if (tracking.drifting) return 'Drifting';
  return tracking.signal === null ? 'On target' : 'Tracking';
}

export function driftHint(tracking: Tracking | null, periods?: readonly OutlookPeriod[]): string {
  if (!tracking) return 'Compared once a predicted period has closed.';
  if (!tracking.drifting)
    return `${tracking.within_range} of ${tracking.periods} closed ${tracking.periods === 1 ? 'period' : 'periods'} inside the range`;
  // The backend checks the two latest closed periods, not the lifetime miss counts.
  const latest = periods?.filter((period) => period.closed && period.actual !== null).slice(-2);
  const repeated =
    latest?.length === 2 && latest.every((p) => periodLabel(p) === periodLabel(latest[0]!))
      ? periodLabel(latest[0]!)
      : null;
  const tooHigh =
    repeated === 'Below the range'
      ? true
      : repeated === 'Above the range'
        ? false
        : !periods && tracking.below >= 2 && tracking.above === 0
          ? true
          : !periods && tracking.above >= 2 && tracking.below === 0
            ? false
            : tracking.bias > 0;
  return tooHigh
    ? 'Forecasting too high period after period: retrain.'
    : 'Forecasting too low period after period: retrain.';
}

/** One column of the chart: a period the model was fitted on, or one it predicts. */
export interface ChartPoint {
  readonly key: string;
  readonly label: string;
  readonly future: boolean;
  readonly demand: number | null;
  readonly fitted: number | null;
  readonly predicted: number | null;
  readonly lower: number | null;
  readonly upper: number | null;
  /** Demand so far in a predicted period that has started. */
  readonly actual: number | null;
}

/** The fitted history followed by the predicted periods, oldest first. */
export function chartPoints(
  summary: FitSummary | null,
  periods: readonly OutlookPeriod[],
): ChartPoint[] {
  const past = (summary?.history ?? []).map((h): ChartPoint => ({
    key: h.period_start,
    label: h.label,
    future: false,
    demand: h.demand,
    fitted: h.fitted,
    predicted: null,
    lower: null,
    upper: null,
    actual: null,
  }));
  const ahead = periods.map((p): ChartPoint => ({
    key: p.period_start,
    label: p.label,
    future: true,
    demand: null,
    fitted: null,
    predicted: p.predicted,
    lower: p.lower,
    upper: p.upper,
    actual: p.actual,
  }));
  return [...past, ...ahead];
}

interface Tick {
  readonly value: number;
  /** Percent from the top. */
  readonly y: number;
}

export interface ChartGeometry {
  /** Percent from the left, one per point. */
  readonly xs: readonly number[];
  readonly ticks: readonly Tick[];
  readonly yOf: (value: number) => number;
  readonly demandLine: string;
  readonly fittedLine: string;
  /** From the last period with demand through the predictions. */
  readonly forecastLine: string;
  /** The predictions' range, closed into a shape; empty without ranges. */
  readonly band: string;
  /** Where the predictions begin, percent from the left; null without both sides. */
  readonly divider: number | null;
}

const round = (n: number) => Math.round(n * 100) / 100;

function path(points: readonly (readonly [number, number])[]): string {
  return points.map(([x, y], i) => `${i ? 'L' : 'M'}${x},${y}`).join('');
}

/** Geometry on a 0–100 square the SVG stretches over its box (see `trendGeometry`). */
export function chartGeometry(points: readonly ChartPoint[]): ChartGeometry {
  const values = points.flatMap((p) =>
    [p.demand, p.fitted, p.predicted, p.upper, p.actual].filter((v): v is number => v !== null),
  );
  const tickValues = niceTicks(0, Math.max(0, ...values));
  const lo = tickValues[0] ?? 0;
  const hi = tickValues[tickValues.length - 1] ?? 1;
  const span = hi - lo || 1;
  const yOf = (value: number) => round((1 - (value - lo) / span) * 100);
  const xs = points.map((_, i) =>
    points.length === 1 ? 50 : round((i / (points.length - 1)) * 100),
  );
  const at = (i: number, value: number) => [xs[i] ?? 0, yOf(value)] as const;
  const series = (pick: (p: ChartPoint) => number | null) =>
    points.flatMap((p, i) => {
      const value = pick(p);
      return value === null ? [] : [at(i, value)];
    });

  const firstFuture = points.findIndex((p) => p.future);
  const lastPast = firstFuture < 0 ? points.length - 1 : firstFuture - 1;
  const anchor = lastPast >= 0 ? points[lastPast] : undefined;
  const forecast = series((p) => p.predicted);
  // The forecast leaves from the last period it was fitted on, so the two read as one line.
  const forecastLine =
    forecast.length > 0 && anchor?.demand !== null && anchor !== undefined
      ? path([at(lastPast, anchor.demand), ...forecast])
      : path(forecast);

  const bands: string[] = [];
  let upper: (readonly [number, number])[] = [];
  let lower: (readonly [number, number])[] = [];
  const closeBand = () => {
    if (upper.length) bands.push(`${path([...upper, ...lower.reverse()])}Z`);
    upper = [];
    lower = [];
  };
  points.forEach((p, i) => {
    if (p.upper === null || p.lower === null) {
      closeBand();
      return;
    }
    upper.push(at(i, p.upper));
    lower.push(at(i, p.lower));
  });
  closeBand();

  return {
    xs,
    ticks: tickValues.map((value) => ({ value, y: yOf(value) })),
    yOf,
    demandLine: path(series((p) => p.demand)),
    fittedLine: path(series((p) => p.fitted)),
    forecastLine,
    band: bands.join(''),
    divider:
      firstFuture > 0 ? round(((xs[firstFuture - 1] ?? 0) + (xs[firstFuture] ?? 0)) / 2) : null,
  };
}

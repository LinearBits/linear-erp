/**
 * Geometry for the inline SVG trend: a 0–100 square the SVG stretches over
 * its box (`preserveAspectRatio="none"`), so the axis labels, drawn in HTML at
 * the same percentages, stay crisp at any width.
 */

export interface TrendPoint {
  /** `YYYY-MM-DD`. */
  readonly date: string;
  readonly label: string;
  readonly value: number;
  readonly count: number;
}

interface TrendTick {
  readonly value: number;
  /** Percent from the top. */
  readonly y: number;
}

export interface TrendGeometry {
  /** Percent from the left, one per point. */
  readonly xs: readonly number[];
  /** Percent from the top, one per point. */
  readonly ys: readonly number[];
  readonly baseline: number;
  readonly line: string;
  readonly area: string;
  readonly ticks: readonly TrendTick[];
}

const round = (n: number) => Math.round(n * 100) / 100;

/** Evenly stepped axis values (1, 2, 2.5 or 5 × 10ⁿ) covering `min`–`max` and zero. */
export function niceTicks(min: number, max: number, count = 4): number[] {
  const lo = Math.min(0, Number.isFinite(min) ? min : 0);
  const hi = Math.max(0, Number.isFinite(max) ? max : 0);
  if (lo === hi) return [0, 1];
  const rough = (hi - lo) / Math.max(1, count);
  const power = 10 ** Math.floor(Math.log10(rough));
  const step = ([1, 2, 2.5, 5, 10].find((f) => f * power >= rough) ?? 10) * power;
  const start = Math.floor(lo / step) * step;
  const end = Math.ceil(hi / step) * step;
  const ticks: number[] = [];
  for (let value = start; value <= end + step / 2; value += step)
    ticks.push(round(value) === 0 ? 0 : round(value));
  return ticks;
}

export function trendGeometry(points: readonly TrendPoint[]): TrendGeometry {
  const values = points.map((p) => (Number.isFinite(p.value) ? p.value : 0));
  const tickValues = niceTicks(Math.min(0, ...values), Math.max(0, ...values));
  const lo = tickValues[0] ?? 0;
  const hi = tickValues[tickValues.length - 1] ?? 1;
  const span = hi - lo || 1;
  const yOf = (value: number) => round((1 - (value - lo) / span) * 100);
  const xs = points.map((_, i) =>
    points.length === 1 ? 50 : round((i / (points.length - 1)) * 100),
  );
  const ys = values.map(yOf);
  const baseline = yOf(0);
  const line = xs.map((x, i) => `${i === 0 ? 'M' : 'L'}${x} ${ys[i] ?? baseline}`).join(' ');
  const first = xs[0];
  const last = xs[xs.length - 1];
  const area =
    first === undefined || last === undefined
      ? ''
      : `M${first} ${baseline} ${line.replace(/^M/, 'L')} L${last} ${baseline} Z`;
  return {
    xs,
    ys,
    baseline,
    line,
    area,
    ticks: tickValues.map((value) => ({ value, y: yOf(value) })),
  };
}

/** Which points get an x-axis label: at most `max`, evenly spread, first and last included. */
export function labelIndices(count: number, max = 6): number[] {
  if (count <= 0) return [];
  if (count <= max) return Array.from({ length: count }, (_, i) => i);
  const stride = (count - 1) / (max - 1);
  return [...new Set(Array.from({ length: max }, (_, i) => Math.round(i * stride)))];
}

/** The point nearest a pointer at `fraction` (0–1) of the plot's width. */
export function nearestIndex(count: number, fraction: number): number {
  if (count <= 1) return 0;
  const clamped = Math.min(1, Math.max(0, fraction));
  return Math.round(clamped * (count - 1));
}

import { describe, expect, it } from 'vitest';
import {
  chartGeometry,
  chartPoints,
  driftHint,
  driftTone,
  fitSummaryOf,
  forecastError,
  landedInRange,
  methodLabel,
  periodState,
  periodLabel,
  profileCopy,
  trackingLabel,
  type FitSummary,
  type OutlookPeriod,
  type Tracking,
} from './forecastOutlook';

const metrics = { forecasts: 3, mae: 2, rmse: 2.5, bias: 0.5, wape: 12, mase: 0.8 };

const summary: FitSummary = {
  method: 'holt_linear',
  parameters: { alpha: 0.3, beta: 0.1, phi: 0.98 },
  coverage_percent: 80,
  sigma: 2.5,
  in_sample: metrics,
  replay: metrics,
  profile: { class: 'smooth', adi: 1, cv2: 0.1, zero_share: 0 },
  candidates: [],
  history: [
    { period_start: '2026-06-01', label: '2026-06', demand: 10, fitted: null },
    { period_start: '2026-07-01', label: '2026-07', demand: 20, fitted: 12 },
    { period_start: '2026-08-01', label: '2026-08', demand: 30, fitted: 24 },
  ],
};

const period = (patch: Partial<OutlookPeriod>): OutlookPeriod => ({
  period_start: '2026-09-01',
  period_end: '2026-09-30',
  label: '2026-09',
  predicted: 40,
  lower: 30,
  upper: 50,
  actual: null,
  closed: false,
  ...patch,
});

const tracking = (patch: Partial<Tracking>): Tracking => ({
  periods: 3,
  mae: 2,
  bias: 0.5,
  within_range: 2,
  above: 0,
  below: 0,
  signal: 1,
  drifting: false,
  ...patch,
});

describe('fitSummaryOf', () => {
  it('reads the summary a trained model stores', () => {
    expect(fitSummaryOf({ id: 'm1', fit_summary: summary })?.method).toBe('holt_linear');
  });

  it('is null for a model trained before summaries, or with a malformed one', () => {
    expect(fitSummaryOf(undefined)).toBeNull();
    expect(fitSummaryOf({ id: 'm1' })).toBeNull();
    expect(fitSummaryOf({ id: 'm1', fit_summary: null })).toBeNull();
    expect(fitSummaryOf({ id: 'm1', fit_summary: { method: 'croston' } })).toBeNull();
    expect(fitSummaryOf({ id: 'm1', fit_summary: [summary] })).toBeNull();
  });

  it('treats missing candidates as none compared', () => {
    const { candidates: _dropped, ...withoutCandidates } = summary;
    expect(fitSummaryOf({ id: 'm1', fit_summary: withoutCandidates })?.candidates).toEqual([]);
  });
});

describe('labels', () => {
  it('names the methods and falls back to the stored value', () => {
    expect(methodLabel('auto')).toBe('Automatic');
    expect(methodLabel('holt_winters')).toBe('Trend and season');
    expect(methodLabel('a_future_method')).toBe('a_future_method');
    expect(methodLabel(undefined)).toBe('—');
  });

  it('describes how the product sells', () => {
    expect(profileCopy(summary.profile).label).toBe('Steady');
    expect(profileCopy({ ...summary.profile, class: 'lumpy' }).label).toBe('Lumpy');
    expect(profileCopy(undefined)).toEqual({ label: '—', hint: '' });
  });
});

describe('predicted periods', () => {
  it('is ahead until it starts, open until it ends, then closed', () => {
    expect(periodState(period({}))).toBe('ahead');
    expect(periodState(period({ actual: 5 }))).toBe('open');
    expect(periodState(period({ actual: 5, closed: true }))).toBe('closed');
  });

  it('judges the range only once the period has closed', () => {
    expect(landedInRange(period({ actual: 35 }))).toBeNull();
    expect(landedInRange(period({ actual: 35, closed: true }))).toBe(true);
    expect(landedInRange(period({ actual: 30, closed: true }))).toBe(true);
    expect(landedInRange(period({ actual: 51, closed: true }))).toBe(false);
    expect(
      landedInRange(period({ actual: 35, closed: true, lower: null, upper: null })),
    ).toBeNull();
  });

  it('uses signed errors only after a period closes, including zero demand', () => {
    expect(forecastError(period({ actual: 12 }))).toBeNull();
    expect(forecastError(period({ closed: true, actual: 0 }))).toBe(40);
    expect(forecastError(period({ closed: true, actual: 53.125 }))).toBe(-13.125);
    expect(periodLabel(period({ closed: true, actual: 0 }))).toBe('Below the range');
    expect(periodLabel(period({ closed: true, actual: 53.125 }))).toBe('Above the range');
  });
});

describe('tracking', () => {
  it('reads the state the ERP gives: on target, tracking, drifting', () => {
    expect(trackingLabel(null)).toBe('Too early');
    expect(trackingLabel(tracking({ signal: null }))).toBe('On target');
    expect(trackingLabel(tracking({ signal: -3.9 }))).toBe('Tracking');
    expect(trackingLabel(tracking({ signal: 4.1, drifting: true }))).toBe('Drifting');
    // Three periods cannot reach a signal of four: two outside the range say it.
    expect(trackingLabel(tracking({ signal: -3, above: 2, drifting: true }))).toBe('Drifting');
    expect(driftTone(null)).toBe('good');
    expect(driftTone(tracking({ signal: 1 }))).toBe('good');
    expect(driftTone(tracking({ signal: -3 }))).toBe('warn');
    expect(driftTone(tracking({ signal: 1, below: 1 }))).toBe('warn');
    expect(driftTone(tracking({ signal: 2, above: 2, drifting: true }))).toBe('bad');
  });

  it('says which way a drifting forecast leans', () => {
    expect(driftHint(null)).toMatch(/once a predicted period has closed/);
    expect(driftHint(tracking({}))).toBe('2 of 3 closed periods inside the range');
    expect(driftHint(tracking({ periods: 1, within_range: 1, signal: null }))).toBe(
      '1 of 1 closed period inside the range',
    );
    expect(driftHint(tracking({ signal: 5, bias: 3, drifting: true }))).toMatch(/too high/);
    expect(driftHint(tracking({ signal: -3, bias: -4, above: 2, drifting: true }))).toMatch(
      /too low/,
    );
    // Demand beat its range twice: too low, even if the mean error leans the other way.
    expect(driftHint(tracking({ signal: 0.5, bias: 0.4, above: 2, drifting: true }))).toMatch(
      /too low/,
    );
    expect(driftHint(tracking({ signal: -0.5, bias: -0.4, below: 2, drifting: true }))).toMatch(
      /too high/,
    );
  });

  it('uses the two most recent closed periods for a run of misses on one side', () => {
    const mixed = tracking({ above: 1, below: 2, bias: -1, drifting: true });
    const periods = [60, 20, 15].map((actual) => period({ actual, closed: true }));
    expect(driftHint(mixed, periods)).toMatch(/too high/);
    expect(driftHint(mixed, [...periods, period({ actual: 60 })])).toMatch(/too high/);
  });
});

describe('chart', () => {
  const periods = [
    period({ actual: 12 }),
    period({ period_start: '2026-10-01', label: '2026-10', predicted: 50, lower: 35, upper: 65 }),
  ];
  const points = chartPoints(summary, periods);

  it('lists the fitted history, then the predictions', () => {
    expect(points.map((p) => p.label)).toEqual([
      '2026-06',
      '2026-07',
      '2026-08',
      '2026-09',
      '2026-10',
    ]);
    expect(points.map((p) => p.future)).toEqual([false, false, false, true, true]);
    expect(points[1]).toMatchObject({ demand: 20, fitted: 12, predicted: null, actual: null });
    expect(points[3]).toMatchObject({
      demand: null,
      predicted: 40,
      lower: 30,
      upper: 50,
      actual: 12,
    });
    expect(chartPoints(null, periods)).toHaveLength(2);
  });

  it('scales every series to one axis that starts at zero', () => {
    const g = chartGeometry(points);
    expect(g.xs).toEqual([0, 25, 50, 75, 100]);
    expect(g.ticks[0]).toEqual({ value: 0, y: 100 });
    // The axis must reach the top of the widest range (65), not just the forecast.
    expect(g.ticks[g.ticks.length - 1]?.value).toBeGreaterThanOrEqual(65);
    expect(g.yOf(0)).toBe(100);
    expect(g.yOf(65)).toBeGreaterThanOrEqual(0);
  });

  it('draws demand over the history and leads the forecast out of its last period', () => {
    const g = chartGeometry(points);
    expect(g.demandLine.split('L')).toHaveLength(3);
    // No forecast was made for the first period: the fitted line starts at the second.
    expect(g.fittedLine.startsWith(`M25,${g.yOf(12)}`)).toBe(true);
    expect(g.forecastLine.startsWith(`M50,${g.yOf(30)}`)).toBe(true);
    expect(g.forecastLine.split('L')).toHaveLength(3);
    expect(g.band.endsWith('Z')).toBe(true);
    expect(g.band.startsWith(`M75,${g.yOf(50)}`)).toBe(true);
    // The predictions begin halfway between the last past period and the first one ahead.
    expect(g.divider).toBe(62.5);
  });

  it('copes with a model that has no history, no range, or nothing at all', () => {
    const ahead = chartGeometry(chartPoints(null, [period({ lower: null, upper: null })]));
    expect(ahead.xs).toEqual([50]);
    expect(ahead.band).toBe('');
    expect(ahead.divider).toBeNull();
    expect(ahead.demandLine).toBe('');
    expect(ahead.forecastLine.startsWith('M50,')).toBe(true);

    const empty = chartGeometry([]);
    expect(empty.xs).toEqual([]);
    expect(empty.forecastLine).toBe('');
    expect(empty.ticks.length).toBeGreaterThan(0);
  });

  it('does not draw an interval through a period with missing bounds', () => {
    const g = chartGeometry(chartPoints(null, [period({}), period({ upper: null }), period({})]));
    expect(g.band.split('Z')).toHaveLength(3);
    expect(g.band).not.toContain('L50,');
  });
});

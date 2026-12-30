import { describe, expect, it } from 'vitest';
import {
  customWindowProblem,
  fallbackRangeForGranularity,
  fillDaily,
  fillHourly,
  fillWeekly,
  granularityForRange,
  isReportRange,
  presetWindow,
  rangeFitsGranularity,
  salesComparison,
  shapeSalesReport,
} from './salesReport';

describe('report windows', () => {
  const today = '2026-03-15';

  it('counts presets from today', () => {
    expect(presetWindow('today', today)).toEqual({ from: today, to: today });
    expect(presetWindow('7d', today)).toEqual({ from: '2026-03-09', to: today });
    expect(presetWindow('30d', today)).toEqual({ from: '2026-02-14', to: today });
    expect(presetWindow('this_month', today)).toEqual({ from: '2026-03-01', to: today });
    expect(presetWindow('last_month', today)).toEqual({ from: '2026-02-01', to: '2026-02-28' });
    expect(presetWindow('last_month', '2026-01-10')).toEqual({
      from: '2025-12-01',
      to: '2025-12-31',
    });
    expect(presetWindow('this_year', today)).toEqual({ from: '2026-01-01', to: today });
  });

  it('rejects custom windows the server would refuse', () => {
    expect(customWindowProblem('2026-03-01', '2026-03-15')).toBeNull();
    expect(customWindowProblem('', '2026-03-15')).toMatch(/start/);
    expect(customWindowProblem('2026-03-16', '2026-03-15')).toMatch(/after/);
    expect(customWindowProblem('2025-01-01', '2026-03-15')).toMatch(/366/);
    expect(customWindowProblem('2025-03-15', '2026-03-15')).toBeNull();
    expect(isReportRange('custom')).toBe(true);
    expect(isReportRange('1y')).toBe(false);
  });
});

describe('shapeSalesReport', () => {
  it('fills quiet days and ranks the breakdowns', () => {
    expect(
      fillDaily([{ date: '2026-03-02', net: 5, transactions: 1 }], '2026-03-01', '2026-03-03').map(
        (p) => p.value,
      ),
    ).toEqual([0, 5, 0]);
    const view = shapeSalesReport(
      {
        date_from: '2026-03-01',
        date_to: '2026-03-02',
        timezone: 'Africa/Cairo',
        sales: 100,
        returns: 10,
        net: 90,
        transactions: 4,
        average_sale: 25,
        daily: [{ date: '2026-03-01', net: 90, transactions: 4 }],
        by_cashier: [
          { cashier_id: 'a', cashier_name: 'Ana', net: 20, transactions: 1 },
          { cashier_id: 'b', cashier_name: '', net: 70, transactions: 3 },
        ],
        by_category: [{ category_id: 'c', name: '', revenue: 90, quantity: 6 }],
        by_product: [{ product_id: 'p', name: 'Mug', revenue: 90, quantity: 6 }],
        by_tender: [{ method: 'card', net: 90 }],
      },
      { from: '2026-02-01', to: '2026-03-02' },
    );
    expect(view).toMatchObject({
      from: '2026-03-01',
      to: '2026-03-02',
      days: 2,
      net: 90,
      active: true,
      timezone: 'Africa/Cairo',
    });
    expect(view.cashiers.map((c) => c.name)).toEqual(['Unknown cashier', 'Ana']);
    expect(view.categories[0]?.name).toBe('Uncategorised');
    expect(view.tenders).toEqual([{ method: 'card', label: 'Card', net: 90 }]);
  });

  it('treats an empty answer as an inactive window', () => {
    const view = shapeSalesReport({}, { from: '2026-03-01', to: '2026-03-07' });
    expect(view).toMatchObject({ days: 7, net: 0, active: false });
  });

  it('supports hourly and multi-year weekly granularity, locations, registers, and previous-period deltas', () => {
    expect(presetWindow('12w', '2026-03-15')).toEqual({ from: '2025-12-22', to: '2026-03-15' });
    expect(presetWindow('last_year', '2026-03-15')).toEqual({
      from: '2025-01-01',
      to: '2025-12-31',
    });
    expect(presetWindow('3y', '2026-03-15')).toEqual({ from: '2023-03-17', to: '2026-03-15' });
    expect(customWindowProblem('2026-01-01', '2026-03-01', 'hourly')).toMatch(/31/);
    expect(customWindowProblem('2023-01-01', '2026-03-15', 'weekly')).toBeNull();
    expect(customWindowProblem('2020-01-01', '2026-03-15', 'weekly')).toMatch(/1826/);
    expect(rangeFitsGranularity('30d', 'hourly', '2026-03-15')).toBe(true);
    expect(rangeFitsGranularity('12w', 'hourly', '2026-03-15')).toBe(false);
    expect(rangeFitsGranularity('3y', 'daily', '2026-03-15')).toBe(false);
    expect(rangeFitsGranularity('3y', 'weekly', '2026-03-15')).toBe(true);
    expect(granularityForRange('this_year', 'hourly', '2026-03-15')).toBe('daily');
    expect(granularityForRange('3y', 'hourly', '2026-03-15')).toBe('weekly');
    expect(granularityForRange('3y', 'daily', '2026-03-15')).toBe('weekly');
    expect(fallbackRangeForGranularity('hourly')).toBe('30d');
    expect(fallbackRangeForGranularity('daily')).toBe('this_year');

    const hourly = fillHourly(
      [{ hour: '2026-03-15 09:00', date: '2026-03-15', hour_of_day: 9, net: 120, transactions: 3 }],
      '2026-03-15',
      '2026-03-15',
    );
    expect(hourly).toHaveLength(24);
    expect(hourly[9]?.value).toBe(120);

    const weekly = fillWeekly(
      [{ week_start: '2026-03-02', net: 450, transactions: 12 }],
      '2026-03-01',
      '2026-03-15',
    );
    expect(weekly.some((p) => p.value === 450)).toBe(true);

    const view = shapeSalesReport(
      {
        date_from: '2026-03-15',
        date_to: '2026-03-15',
        timezone: 'UTC',
        granularity: 'hourly',
        sales: 200,
        returns: 20,
        net: 180,
        transactions: 6,
        average_sale: 33.33,
        hourly: [
          {
            hour: '2026-03-15 09:00',
            date: '2026-03-15',
            hour_of_day: 9,
            net: 180,
            transactions: 6,
          },
        ],
        by_location: [
          { warehouse_id: 'wh-1', warehouse_name: 'Downtown Shop', net: 180, transactions: 6 },
        ],
        by_register: [
          {
            register_id: 'reg-1',
            register_name: 'Downtown Till 1',
            warehouse_id: 'wh-1',
            warehouse_name: 'Downtown Shop',
            net: 180,
            transactions: 6,
          },
        ],
        previous_period: {
          date_from: '2026-03-14',
          date_to: '2026-03-14',
          sales: 100,
          returns: 0,
          net: 100,
          transactions: 4,
          average_sale: 25,
          net_delta_pct: 80,
          sales_delta_pct: 100,
          transactions_delta_pct: 50,
        },
      },
      { from: '2026-03-15', to: '2026-03-15' },
    );

    expect(view.granularity).toBe('hourly');
    expect(view.days).toBe(1);
    expect(view.trend).toHaveLength(24);
    expect(view.locations).toEqual([
      { id: 'wh-1', name: 'Downtown Shop', sales: 0, returns: 0, net: 180, transactions: 6 },
    ]);
    expect(view.registers[0]).toMatchObject({
      id: 'reg-1',
      name: 'Downtown Till 1',
      warehouseName: 'Downtown Shop',
      net: 180,
    });
    expect(view.previous?.netDeltaPct).toBe(80);
  });

  it('uses minor units for the difference and omits percentage changes from a nonpositive base', () => {
    const view = shapeSalesReport(
      {
        sales: 0.3,
        returns: 0.1,
        net: 0.2,
        transactions: 1,
        previous_period: { sales: 0.1, returns: 0.2, net: -0.1, transactions: 0 },
      },
      { from: '2026-03-15', to: '2026-03-15' },
    );
    expect(salesComparison(view, 2)).toMatchObject([
      { change: 0.3, percent: null },
      { change: 0.2, percent: 200 },
      { change: -0.1, percent: -50 },
      { change: 1, percent: null },
      { change: 0, percent: null },
    ]);
  });
});

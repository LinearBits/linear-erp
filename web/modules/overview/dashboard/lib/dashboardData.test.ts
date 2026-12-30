import { describe, expect, it } from 'vitest';
import {
  comparePeriods,
  COVER_PERIOD,
  buildTrend,
  growthPercent,
  isDashboardPeriod,
  longerPeriod,
  mapRecentSales,
  serverComparison,
  shapeDashboard,
  trendAnchor,
} from './dashboardData';
import { mapTenders, mapTopProducts, shareOfMax } from '@erp/kit/salesAnalytics';
import { addDays, daysBetween, isoDayOf, localIsoDay } from '@erp/kit/days';
import { formatChange, formatMoney } from '@erp/kit/format';
import { labelIndices, nearestIndex, niceTicks, trendGeometry } from '@erp/kit/trendChart';

describe('days', () => {
  it('steps calendar days without timezone drift', () => {
    expect(addDays('2026-03-01', -1)).toBe('2026-02-28');
    expect(addDays('2026-12-31', 1)).toBe('2027-01-01');
    expect(daysBetween('2026-11-27', '2026-11-29')).toEqual([
      '2026-11-27',
      '2026-11-28',
      '2026-11-29',
    ]);
    expect(daysBetween('2026-11-29', '2026-11-27')).toEqual([]);
    expect(isoDayOf('2026-11-28T23:30:00Z')).toBe('2026-11-28');
    expect(isoDayOf('nope')).toBeNull();
    expect(localIsoDay(new Date(2026, 0, 5, 23, 59))).toBe('2026-01-05');
  });
});

describe('buildTrend', () => {
  it('fills every day of the window ending today and sums rows into their day', () => {
    const trend = buildTrend(
      [
        { date: '2026-11-26', net: 120.5, transactions: 3 },
        { date: '2026-11-28', net: '80', transactions: 2 },
        { date: '2026-11-21', net: 999, transactions: 9 },
      ],
      3,
      '2026-11-28',
    );
    expect(trend.map((p) => [p.date, p.value, p.count])).toEqual([
      ['2026-11-26', 120.5, 3],
      ['2026-11-27', 0, 0],
      ['2026-11-28', 80, 2],
    ]);
  });

  it('anchors on a later day the server already booked', () => {
    expect(trendAnchor([{ date: '2026-11-29' }], '2026-11-28')).toBe('2026-11-29');
    expect(trendAnchor([{ date: '2026-11-20' }], '2026-11-28')).toBe('2026-11-28');
  });
});

describe('mappers', () => {
  it('ranks products and tenders, dropping empty tenders', () => {
    expect(
      mapTopProducts([
        { product_id: 'a', name: 'Tea', quantity: 2, revenue: 10 },
        { product_id: 'b', name: '', quantity: 1, revenue: 40, sku: 'C-1' },
      ]).map((p) => [p.id, p.name, p.revenue, p.sku]),
    ).toEqual([
      ['b', 'Unnamed product', 40, 'C-1'],
      ['a', 'Tea', 10, ''],
    ]);
    expect(
      mapTenders([
        { method: 'cash', net: 5 },
        { method: 'gift_card', net: 9 },
        { method: 'card', net: 0 },
      ]),
    ).toEqual([
      { method: 'gift_card', label: 'Gift card', net: 9 },
      { method: 'cash', label: 'Cash', net: 5 },
    ]);
  });

  it('labels recent sales with a number and a customer', () => {
    const [sale] = mapRecentSales([
      { id: 'abcdef123456', total: 12, created_at: '2026-11-28T10:00:00Z', status: 'completed' },
    ]);
    expect(sale).toMatchObject({
      number: 'abcdef12',
      customer: 'Walk-in customer',
      total: 12,
      status: 'completed',
    });
  });

  it('measures shares and growth', () => {
    expect(shareOfMax(5, [5, 10])).toBe(0.5);
    expect(shareOfMax(5, [])).toBe(0);
    expect(growthPercent(150, 100)).toBe(50);
    expect(growthPercent(150, 0)).toBeNull();
  });
});

describe('shapeDashboard', () => {
  const today = '2026-11-28';

  it('does not combine incompatible windows or mark a KPI-only value as net revenue', () => {
    const window = { from: '2026-11-22', to: today, timezone: 'UTC' };
    const earlier = { ...window, from: '2026-11-21' };
    const view = shapeDashboard(
      {
        data: { window: earlier, top_products: [{ name: 'Old total', revenue: 1 }] },
        sales: { window, series_available: false, total_sales: 90 },
        kpi: { window: earlier, average_order: 12, orders_count: 3 },
      },
      '7d',
      today,
    );
    expect(view).toMatchObject({
      inconsistentWindows: true,
      salesStatsVisible: false,
      salesBreakdownVisible: false,
      topProducts: [],
    });
    expect(
      shapeDashboard({ data: null, sales: null, kpi: { revenue: 50 } }, '7d', today)
        .netRevenueAvailable,
    ).toBe(false);
  });

  it('combines the three function answers', () => {
    const view = shapeDashboard(
      {
        data: {
          metrics: { total_customers: 4, pending_orders: 2, low_stock_count: 1, total_sales: 7 },
          top_products: [{ product_id: 'p', name: 'Mug', quantity: 3, revenue: 30 }],
          sales_by_tender: [{ method: 'cash', net: 30 }],
          recent_sales: [{ id: 's1', sale_number: 'S-1', total: 30 }],
        },
        sales: {
          daily_sales: [{ date: today, net: 30, transactions: 3 }],
          total_sales: 30,
          prior_total_sales: 20,
        },
        kpi: { orders_count: 3, average_order: 10 },
      },
      '7d',
      today,
    );
    expect(view).toMatchObject({
      salesVisible: true,
      countsVisible: true,
      revenue: 30,
      growth: 50,
      salesCount: 3,
      averageSale: 10,
      customers: 4,
      pendingOrders: 2,
      lowStock: 1,
      periodActive: true,
      neverSold: false,
    });
    expect(view.trend).toHaveLength(7);
    expect(view.trend[6]).toMatchObject({ date: today, value: 30, count: 3 });
  });

  it('marks a workspace that never sold, but not a quiet period', () => {
    const empty = {
      metrics: { total_sales: 0 },
      recent_sales: [],
      top_products: [],
      sales_by_tender: [],
    };
    const sales = { daily_sales: [], total_sales: 0 };
    expect(shapeDashboard({ data: empty, sales, kpi: {} }, '30d', today).neverSold).toBe(true);
    const quiet = { ...empty, metrics: { total_sales: 12 } };
    expect(shapeDashboard({ data: quiet, sales, kpi: {} }, '30d', today)).toMatchObject({
      neverSold: false,
      periodActive: false,
    });
  });

  it('leaves sales figures out when the sales functions were refused', () => {
    const view = shapeDashboard(
      { data: { metrics: { total_customers: 2 } }, sales: null, kpi: null },
      'today',
      today,
    );
    expect(view).toMatchObject({
      salesVisible: false,
      countsVisible: true,
      growth: null,
      neverSold: false,
      customers: 2,
    });
  });

  it('falls back to the daily rows without getKPIMetrics', () => {
    const view = shapeDashboard(
      {
        data: null,
        sales: {
          daily_sales: [{ date: today, net: 50, sales: 80, transactions: 4 }],
          total_sales: 50,
        },
        kpi: null,
      },
      'today',
      today,
    );
    expect(view).toMatchObject({
      salesCount: 4,
      averageSale: 20,
      growth: null,
      countsVisible: false,
    });
  });

  it('anchors empty company days in the server calendar and hides figures unavailable to the role', () => {
    const window = { from: '2026-11-21', to: '2026-11-27', timezone: 'America/Los_Angeles' };
    const data = {
      window,
      metrics: { total_sales: 0 },
      availability: {
        customers: true,
        open_orders: false,
        low_stock: false,
        recent_sales: false,
        sales_breakdown: false,
      },
    };
    const view = shapeDashboard(
      { data, sales: { window, daily_sales: [], total_sales: 0 }, kpi: null },
      '7d',
      today,
    );
    expect(view.trend[0]?.date).toBe(window.from);
    expect(view.trend.at(-1)?.date).toBe(window.to);
    expect(view).toMatchObject({
      customersVisible: true,
      ordersVisible: false,
      stockVisible: false,
      recentSalesVisible: false,
      salesBreakdownVisible: false,
      neverSold: false,
    });

    const unavailable = shapeDashboard(
      { data, sales: { window, series_available: false }, kpi: null },
      '7d',
      today,
    );
    expect(unavailable).toMatchObject({ trend: [], trendVisible: false, salesStatsVisible: false });
  });

  it('has no chart when only the sales summary responded', () => {
    const view = shapeDashboard(
      { data: null, sales: null, kpi: { revenue: 50, orders_count: 3, average_order: 20 } },
      '7d',
      today,
    );
    expect(view).toMatchObject({
      revenue: 50,
      trend: [],
      trendVisible: false,
      salesStatsVisible: true,
    });
  });

  it('validates periods', () => {
    expect(isDashboardPeriod('90d')).toBe(true);
    expect(isDashboardPeriod('1y')).toBe(false);
  });
});

describe('trend chart geometry', () => {
  it('picks round ticks that include zero', () => {
    expect(niceTicks(0, 87)).toEqual([0, 25, 50, 75, 100]);
    expect(niceTicks(-12, 40)).toEqual([-20, 0, 20, 40]);
    expect(niceTicks(0, 0)).toEqual([0, 1]);
  });

  it('maps points into the 0–100 plot with the area closed on the baseline', () => {
    const geometry = trendGeometry([
      { date: 'a', label: '', value: 0, count: 0 },
      { date: 'b', label: '', value: 50, count: 0 },
      { date: 'c', label: '', value: 100, count: 0 },
    ]);
    expect(geometry.xs).toEqual([0, 50, 100]);
    expect(geometry.ys).toEqual([100, 50, 0]);
    expect(geometry.baseline).toBe(100);
    expect(geometry.line).toBe('M0 100 L50 50 L100 0');
    expect(geometry.area).toBe('M0 100 L0 100 L50 50 L100 0 L100 100 Z');
  });

  it('spreads axis labels and finds the nearest point', () => {
    expect(labelIndices(3)).toEqual([0, 1, 2]);
    expect(labelIndices(30, 6)).toEqual([0, 6, 12, 17, 23, 29]);
    expect(nearestIndex(7, 0.49)).toBe(3);
    expect(nearestIndex(7, 2)).toBe(6);
  });
});

describe('longerPeriod', () => {
  it('steps to the next period and stops after the longest', () => {
    expect(longerPeriod('today')).toBe('7d');
    expect(longerPeriod('30d')).toBe('90d');
    expect(longerPeriod('90d')).toBeNull();
  });
});

describe('format', () => {
  it('formats money with and without a currency', () => {
    expect(formatMoney(1234.5, 'USD')).toMatch(/1,234\.50/);
    expect(formatMoney(1234.5, undefined)).toMatch(/1,234\.5/);
    expect(formatChange(12.345)).toMatch(/^\+12\.3%$/);
  });
});

describe('comparePeriods', () => {
  it('uses the server’s matching count and gross average for the selected period', () => {
    const compare = serverComparison({
      comparison: {
        gross_sales: 120,
        prior_gross_sales: 80,
        transactions: 4,
        prior_transactions: 2,
      },
    });
    expect(compare).toMatchObject({ countChange: 100, averageChange: -25 });
  });

  const row = (date: string, transactions: number, sales: number) => ({
    date,
    transactions,
    sales,
  });

  it('compares the last days with the same number of days before them', () => {
    const rows = [
      row('2026-11-28', 4, 100),
      row('2026-11-22', 2, 60),
      row('2026-11-21', 3, 30),
      row('2026-11-15', 2, 20),
      // Before both windows.
      row('2026-11-14', 50, 5000),
    ];
    const compare = comparePeriods(rows, 7, '2026-11-28');
    expect(compare.current).toEqual({ count: 6, sales: 160 });
    expect(compare.prior).toEqual({ count: 5, sales: 50 });
    expect(compare.countChange).toBeCloseTo(20);
    // 160/6 against 50/5.
    expect(compare.averageChange).toBeCloseTo(((160 / 6 - 10) / 10) * 100);
  });

  it('has no change without a prior period, and anchors on a day booked ahead', () => {
    const compare = comparePeriods([row('2026-11-29', 2, 20)], 7, '2026-11-28');
    expect(compare.current.count).toBe(2);
    expect(compare.countChange).toBeNull();
    expect(compare.averageChange).toBeNull();
  });

  it('covers every period but today with a longer one', () => {
    expect(COVER_PERIOD.today).toBeNull();
    expect(COVER_PERIOD['7d']).toBe('30d');
    expect(COVER_PERIOD['90d']).toBe('1y');
  });
});

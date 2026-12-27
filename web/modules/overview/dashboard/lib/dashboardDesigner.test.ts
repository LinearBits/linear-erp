import { describe, expect, it, vi, afterEach } from 'vitest';
import * as erpClient from '@erp-platform/api/client';
import {
  DASHBOARD_SURFACES,
  WIDGET_TYPES_FALLBACK,
  isNavigationWidgetType,
  moduleCodeForSurface,
  queryRemoteWidgetsBatch,
  resolveRemoteDashboard,
} from './dashboardDesigner';
import {
  buildCustomTrendPoints,
  buildPivotRows,
  formatWidgetMetricValue,
  mapCustomWidgetSpan,
  pickEntityColumns,
  resolveCustomPageRoute,
  summarizeKpiGridRows,
} from '@erp/kit/customWidgetData';

describe('dashboardDesigner helpers', () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('maps dashboard surfaces to backend module codes', () => {
    expect(moduleCodeForSurface('main')).toBeUndefined();
    expect(moduleCodeForSurface('sales')).toBe('sales');
    expect(moduleCodeForSurface('finance')).toBe('accounting');
    expect(moduleCodeForSurface('pos')).toBe('pos');
  });

  it('distinguishes navigation widget types from query widgets', () => {
    expect(isNavigationWidgetType('quick-links')).toBe(true);
    expect(isNavigationWidgetType('nav-cards')).toBe(true);
    expect(isNavigationWidgetType('kpi-metric')).toBe(false);
    expect(isNavigationWidgetType('chart-timeseries')).toBe(false);
  });

  it('provides fallback widget types covering every designer surface', () => {
    expect(DASHBOARD_SURFACES.length).toBeGreaterThanOrEqual(8);
    expect(WIDGET_TYPES_FALLBACK.map((w) => w.type)).toEqual([
      'kpi-metric',
      'kpi-grid',
      'chart-timeseries',
      'entity-list',
      'pivot-chart',
      'alert-list',
      'quick-links',
      'nav-cards',
    ]);
  });

  it('calls resolveDashboardForUser and queryWidgetsData cleanly', async () => {
    const spy = vi
      .spyOn(erpClient, 'callErpFunction')
      .mockResolvedValueOnce({ instances: [{ id: 'w-1', widget_type_key: 'kpi-metric' }] })
      .mockResolvedValueOnce({ results: [{ data: { value: 42 } }] });

    const instances = await resolveRemoteDashboard({
      tenant_id: 't-1',
      company_id: 'c-1',
      dashboard_key: 'main',
    });
    expect(instances).toHaveLength(1);
    expect(spy).toHaveBeenNthCalledWith(
      1,
      'resolveDashboardForUser',
      { tenant_id: 't-1', company_id: 'c-1', dashboard_key: 'main' },
      undefined,
    );

    const results = await queryRemoteWidgetsBatch({
      tenant_id: 't-1',
      company_id: 'c-1',
      widgets: [
        {
          tenant_id: 't-1',
          company_id: 'c-1',
          widget_type_key: 'kpi-metric',
          config: { entity: 'Sale', field: 'total', agg: 'sum' },
          period: '30d',
        },
      ],
    });
    expect(results).toEqual([{ data: { value: 42 } }]);
    expect(spy).toHaveBeenNthCalledWith(
      2,
      'queryWidgetsData',
      expect.objectContaining({ tenant_id: 't-1', company_id: 'c-1' }),
      undefined,
    );
  });
});

describe('customWidgetData helpers', () => {
  it('maps widget default sizes and drill-down page keys', () => {
    expect(mapCustomWidgetSpan('full', 'entity-list')).toBe('full');
    expect(mapCustomWidgetSpan('md', 'kpi-metric')).toBe('narrow');
    expect(mapCustomWidgetSpan('md', 'chart-timeseries')).toBe('wide');
    expect(resolveCustomPageRoute('Invoices')).toBe('/erp/sales/invoices');
    expect(resolveCustomPageRoute('Reports')).toBe('/erp/reports');
  });

  it('builds timeseries points from both pre-aggregated series and raw entity rows', () => {
    const preAgg = buildCustomTrendPoints(
      [
        { date: '2026-11-20', value: 120 },
        { date: '2026-11-21', value: 80 },
      ],
      {},
      7,
    );
    expect(preAgg.map((p) => p.value)).toEqual([120, 80]);

    const rawAgg = buildCustomTrendPoints(
      [
        { id: '1', invoice_date: '2026-11-21', total: 50 },
        { id: '2', invoice_date: '2026-11-20', total: 30 },
        { id: '3', invoice_date: '2026-11-21', total: 75 },
      ],
      { date_field: 'invoice_date', value_field: 'total', agg: 'sum' },
      30,
    );
    expect(rawAgg.map((p) => [p.date, p.value])).toEqual([
      ['2026-11-20', 30],
      ['2026-11-21', 125],
    ]);
  });

  it('aggregates pivot rows, kpi-grid metrics, and columns safely', () => {
    const rows = [
      { id: '1', status: 'paid', total: 100, customer_id: 'c1' },
      { id: '2', status: 'paid', total: 50, customer_id: 'c2' },
      { id: '3', status: 'pending', total: 25, customer_id: 'c3' },
    ];
    const pivot = buildPivotRows(rows, { rows: ['status'], value_field: 'total', agg: 'sum' });
    expect(pivot[0]).toMatchObject({ label: 'paid', value: 150, count: 2 });

    const grid = summarizeKpiGridRows(
      rows,
      {
        metrics: [
          { label: 'Total', field: 'total', agg: 'sum', format: 'number' },
          { label: 'Count', field: '__count__', agg: 'count', format: 'number' },
        ],
      },
      'USD',
    );
    expect(grid.map((m) => m.formatted)).toEqual(['175', '3']);
    expect(pickEntityColumns(rows, {})).toEqual(['status', 'total']);
    expect(formatWidgetMetricValue(10, { agg: 'sum', field: 'total', currency: 'USD' })).toContain(
      '10',
    );
  });
});

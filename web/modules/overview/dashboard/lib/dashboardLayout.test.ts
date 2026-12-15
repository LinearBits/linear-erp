import { describe, expect, it } from 'vitest';
import {
  canResize,
  DASHBOARD_WIDGETS,
  dashboardLayoutKey,
  DEFAULT_DASHBOARD_LAYOUT,
  isDefaultLayout,
  moveWidget,
  parseDashboardLayout,
  placeWidget,
  resizeWidget,
  serializeDashboardLayout,
  toggleWidget,
  visibleWidgets,
  widgetSpan,
} from './dashboardLayout';
import { peakPoint, salesReportLink, shapeLowStock } from './dashboardWidgets';

const ALL = DASHBOARD_WIDGETS.map((w) => w.id);

describe('dashboard layout', () => {
  it('starts with every widget shown in catalog order', () => {
    expect(visibleWidgets(DEFAULT_DASHBOARD_LAYOUT)).toEqual(ALL);
    expect(isDefaultLayout(DEFAULT_DASHBOARD_LAYOUT)).toBe(true);
    expect(parseDashboardLayout(null)).toBe(DEFAULT_DASHBOARD_LAYOUT);
    expect(parseDashboardLayout('not json')).toBe(DEFAULT_DASHBOARD_LAYOUT);
  });

  it('keys the stored layout by workspace', () => {
    expect(dashboardLayoutKey('t-1')).not.toBe(dashboardLayoutKey('t-2'));
  });

  it('drops unknown and repeated ids and appends widgets added since', () => {
    const layout = parseDashboardLayout(
      JSON.stringify({
        order: ['revenue', 'ghost', 'revenue', 'kpis'],
        hidden: ['ghost', 'kpis', 'kpis'],
      }),
    );
    expect(layout.order.slice(0, 2)).toEqual(['revenue', 'kpis']);
    expect(layout.order).toHaveLength(ALL.length);
    expect(new Set(layout.order).size).toBe(ALL.length);
    expect(layout.hidden).toEqual(['kpis']);
    expect(visibleWidgets(layout)[0]).toBe('revenue');
  });

  it('round-trips through storage', () => {
    const changed = toggleWidget(moveWidget(DEFAULT_DASHBOARD_LAYOUT, 'shortcuts', -2), 'tenders');
    expect(parseDashboardLayout(serializeDashboardLayout(changed))).toEqual(changed);
    expect(isDefaultLayout(changed)).toBe(false);
  });

  it('toggles and moves within bounds', () => {
    const hidden = toggleWidget(DEFAULT_DASHBOARD_LAYOUT, 'revenue');
    expect(visibleWidgets(hidden)).not.toContain('revenue');
    expect(visibleWidgets(toggleWidget(hidden, 'revenue'))).toContain('revenue');
    const up = moveWidget(DEFAULT_DASHBOARD_LAYOUT, 'revenue', -1);
    expect(up.order.slice(0, 2)).toEqual(['revenue', 'kpis']);
    expect(moveWidget(DEFAULT_DASHBOARD_LAYOUT, 'kpis', -1)).toBe(DEFAULT_DASHBOARD_LAYOUT);
    expect(moveWidget(DEFAULT_DASHBOARD_LAYOUT, 'shortcuts', 1)).toBe(DEFAULT_DASHBOARD_LAYOUT);
  });
});

describe('dashboard layout sizes and drops', () => {
  it('resizes a widget, clearing the override at its default width', () => {
    const wide = resizeWidget(DEFAULT_DASHBOARD_LAYOUT, 'best-sellers', 'wide');
    expect(widgetSpan(wide, 'best-sellers')).toBe('wide');
    expect(wide.sizes).toEqual({ 'best-sellers': 'wide' });
    expect(isDefaultLayout(wide)).toBe(false);
    const back = resizeWidget(wide, 'best-sellers', 'narrow');
    expect(back.sizes).toEqual({});
    expect(isDefaultLayout(back)).toBe(true);
    expect(resizeWidget(wide, 'best-sellers', 'wide')).toBe(wide);
  });

  it('keeps the figures row full width', () => {
    expect(canResize('kpis')).toBe(false);
    expect(resizeWidget(DEFAULT_DASHBOARD_LAYOUT, 'kpis', 'narrow')).toBe(DEFAULT_DASHBOARD_LAYOUT);
    const stored = parseDashboardLayout(
      JSON.stringify({ order: ALL, sizes: { kpis: 'narrow', revenue: 'huge', ghost: 'wide' } }),
    );
    expect(stored.sizes).toEqual({});
  });

  it('round-trips sizes through storage', () => {
    const layout = resizeWidget(DEFAULT_DASHBOARD_LAYOUT, 'revenue', 'full');
    expect(parseDashboardLayout(serializeDashboardLayout(layout))).toEqual(layout);
  });

  it('places a dropped widget before its target', () => {
    const order = DEFAULT_DASHBOARD_LAYOUT.order;
    const last = order[order.length - 1]!;
    const toFront = placeWidget(DEFAULT_DASHBOARD_LAYOUT, last, 0);
    expect(toFront.order[0]).toBe(last);
    const down = placeWidget(DEFAULT_DASHBOARD_LAYOUT, 'kpis', 2);
    expect(down.order.slice(0, 2)).toEqual([order[1], 'kpis']);
    expect(placeWidget(DEFAULT_DASHBOARD_LAYOUT, 'kpis', 1)).toBe(DEFAULT_DASHBOARD_LAYOUT);
    const end = placeWidget(DEFAULT_DASHBOARD_LAYOUT, 'kpis', 999);
    expect(end.order[end.order.length - 1]).toBe('kpis');
    expect(new Set(end.order).size).toBe(order.length);
  });
});

describe('dashboard widgets', () => {
  it('shapes low stock with a fill against the reorder level', () => {
    const view = shapeLowStock({
      count: 9,
      items: [
        { product_id: 'p1', name: 'Beans', variant_name: '1kg', on_hand: 2, threshold: 8 },
        { product_id: 'p2', name: 'Cups', on_hand: -1, threshold: 0 },
      ],
    });
    expect(view.count).toBe(9);
    expect(view.rows[0]).toMatchObject({ name: 'Beans · 1kg', fill: 0.25 });
    expect(view.rows[1]?.fill).toBe(0);
  });

  it('finds the best day, if any sold', () => {
    const p = (date: string, value: number) => ({ date, label: date, value, count: 1 });
    expect(peakPoint([p('a', 0), p('b', 5), p('c', 3)])?.date).toBe('b');
    expect(peakPoint([p('a', 0)])).toBeNull();
  });

  it('opens the sales report on the same days', () => {
    expect(salesReportLink('today', '2026-11-28', '2026-11-28')).toBe(
      '/erp/reports/sales?range=today',
    );
    expect(salesReportLink('30d', 'x', 'y')).toBe('/erp/reports/sales');
    expect(salesReportLink('90d', '2026-08-31', '2026-11-28')).toBe(
      '/erp/reports/sales?range=custom&from=2026-08-31&to=2026-11-28',
    );
  });
});

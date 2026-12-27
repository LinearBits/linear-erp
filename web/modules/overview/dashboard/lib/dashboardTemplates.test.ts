import { describe, expect, it } from 'vitest';
import { isDashboardPeriod } from './dashboardData';
import { DASHBOARD_WIDGETS, DEFAULT_DASHBOARD_LAYOUT, visibleWidgets } from './dashboardLayout';
import {
  DASHBOARD_TEMPLATE_CATEGORIES,
  DASHBOARD_TEMPLATES,
  knownWidgets,
  layoutFromTemplate,
  sameBoard,
  templateWidgets,
  type DashboardTemplatePayload,
  type DashboardTemplateWidget,
} from './dashboardTemplates';
import { widgetBlock, type WidgetViewer } from './widgetAccess';
import { widgetPreset } from './widgetPresets';

const COLUMNS = { full: 3, wide: 2, narrow: 1 } as const;

/** Each row's widgets on the three-column board, filled the way the browser fills it. */
function boardRows(widgets: readonly DashboardTemplateWidget[]) {
  const rows: DashboardTemplateWidget[][] = [];
  let left = 0;
  for (const widget of widgets) {
    if (COLUMNS[widget.span] > left) {
      rows.push([]);
      left = 3;
    }
    rows.at(-1)?.push(widget);
    left -= COLUMNS[widget.span];
  }
  return rows;
}

const ids = DASHBOARD_WIDGETS.map((widget) => widget.id);

describe('ready dashboards', () => {
  it('covers each role, with no two alike', () => {
    expect(DASHBOARD_TEMPLATES.map((t) => t.id)).toEqual(
      expect.arrayContaining([
        'owner',
        'sales',
        'cashier-supervisor',
        'warehouse',
        'finance',
        'people',
        'purchasing',
        'support',
      ]),
    );
    const boards = DASHBOARD_TEMPLATES.map((t) => JSON.stringify(t.payload.widgets));
    expect(new Set(boards).size).toBe(DASHBOARD_TEMPLATES.length);
    expect(new Set(DASHBOARD_TEMPLATES.map((t) => t.title)).size).toBe(DASHBOARD_TEMPLATES.length);
  });

  it.each(DASHBOARD_TEMPLATES.map((item) => [item.id, item] as const))(
    '%s uses only widgets that exist and fills every row',
    (_, { category, payload }) => {
      const categories: readonly string[] = DASHBOARD_TEMPLATE_CATEGORIES.map((c) => c.id);
      expect(categories).toContain(category);
      expect(isDashboardPeriod(payload.period)).toBe(true);
      const used = payload.widgets.map((widget) => widget.id);
      expect(new Set(used).size).toBe(used.length);
      for (const id of used) expect(ids).toContain(id);
      // What is applied is what was drawn: no width was dropped on the way.
      expect(knownWidgets(payload)).toEqual(payload.widgets);
      for (const row of boardRows(payload.widgets)) {
        expect(row.reduce((sum, widget) => sum + COLUMNS[widget.span], 0)).toBe(3);
      }
      for (const id of payload.companyWidgets ?? []) expect(widgetPreset(id)).toBeDefined();
    },
  );

  it('hides what the template leaves out and keeps every widget to bring back', () => {
    const layout = layoutFromTemplate({ widgets: [{ id: 'low-stock', span: 'full' }] });
    expect(visibleWidgets(layout)).toEqual(['low-stock']);
    expect([...layout.order].sort()).toEqual([...ids].sort());
    expect(layout.sizes).toEqual({ 'low-stock': 'full' });
  });

  it('keeps a person’s own board as a template and brings back the same board', () => {
    const mine = {
      ...DEFAULT_DASHBOARD_LAYOUT,
      hidden: ['tenders', 'kpis'] as const,
      sizes: { attention: 'wide' } as const,
    };
    expect(sameBoard(layoutFromTemplate({ widgets: templateWidgets(mine) }), mine)).toBe(true);
    expect(sameBoard(DEFAULT_DASHBOARD_LAYOUT, mine)).toBe(false);
  });

  it('skips a widget this version no longer has', () => {
    const old = {
      widgets: [
        { id: 'weather', span: 'wide' },
        { id: 'kpis', span: 'full' },
      ],
    } as unknown as DashboardTemplatePayload;
    expect(knownWidgets(old)).toEqual([{ id: 'kpis', span: 'full' }]);
  });
});

describe('what a viewer cannot see', () => {
  const viewer = (over: Partial<WidgetViewer>): WidgetViewer => ({
    can: () => true,
    on: () => true,
    hasChecks: true,
    ...over,
  });

  it('is nothing for somebody who may open everything', () => {
    for (const id of ids) expect(widgetBlock(id, viewer({}))).toBeNull();
  });

  it('names the permission, the module or the checks that stand in the way', () => {
    expect(widgetBlock('revenue', viewer({ can: () => false }))).toBe(
      'Your role cannot see sales.',
    );
    expect(widgetBlock('low-stock', viewer({ on: () => false }))).toBe('Inventory is off.');
    expect(widgetBlock('receivables', viewer({ on: () => false }))).toBe('Accounting is off.');
    expect(widgetBlock('attention', viewer({ hasChecks: false }))).toMatch(/advisor checks/);
    expect(widgetBlock('shortcuts', viewer({ can: () => false }))).toMatch(/pages it links to/);
    expect(widgetBlock('kpis', viewer({ can: () => false, on: () => false }))).toBeNull();
  });
});

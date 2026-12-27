import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import {
  isNavigationWidgetType,
  WIDGET_ENTITY_OPTIONS,
  WIDGET_PAGE_OPTIONS,
  WIDGET_PERIOD_OPTIONS,
  WIDGET_SIZE_CHOICES,
  WIDGET_TYPES_FALLBACK,
} from './dashboardDesigner';
import {
  draftFromPreset,
  presetFromDraft,
  WIDGET_PRESET_CATEGORIES,
  WIDGET_PRESETS,
} from './widgetPresets';
import { buildWidgetConfig, newWidgetDraft, specFromConfig, splitList } from './widgetSpec';

interface FieldSchema {
  readonly enum?: readonly unknown[];
}
const schemas = (
  JSON.parse(
    readFileSync(
      new URL('../../../../../backend/docs/entity-schemas.json', import.meta.url),
      'utf8',
    ),
  ) as { schemas: Record<string, { properties?: Record<string, FieldSchema> }> }
).schemas;
const fieldsOf = (entity: string) =>
  schemas[`Entity_${entity.charAt(0)}${entity.slice(1).toLowerCase()}`]?.properties ?? {};

const values = (options: readonly { readonly value: string }[]) => options.map((o) => o.value);
const blank = newWidgetDraft('main', 'kpi-metric');

describe('ready widgets', () => {
  it('has unique ids and titles, each in a known category', () => {
    expect(new Set(WIDGET_PRESETS.map((p) => p.id)).size).toBe(WIDGET_PRESETS.length);
    expect(new Set(WIDGET_PRESETS.map((p) => p.title)).size).toBe(WIDGET_PRESETS.length);
    const categories: readonly string[] = WIDGET_PRESET_CATEGORIES.map((c) => c.id);
    for (const item of WIDGET_PRESETS) expect(categories).toContain(item.category);
  });

  it.each(WIDGET_PRESETS.map((item) => [item.id, item] as const))(
    '%s uses only types, records, fields and pages that exist',
    (_, item) => {
      const draft = draftFromPreset(item.payload, blank);
      const { spec } = draft;
      expect(WIDGET_TYPES_FALLBACK.map((t) => t.type)).toContain(draft.widgetType);
      expect(isNavigationWidgetType(draft.widgetType)).toBe(false);
      expect(values(WIDGET_ENTITY_OPTIONS)).toContain(spec.entity);
      expect(values(WIDGET_PERIOD_OPTIONS)).toContain(spec.period);
      expect(values(WIDGET_SIZE_CHOICES)).toContain(draft.defaultSize);
      expect(WIDGET_PAGE_OPTIONS.map((page) => page.key)).toContain(draft.drillDownPage);

      const fields = fieldsOf(spec.entity);
      const isList = draft.widgetType === 'entity-list' || draft.widgetType === 'alert-list';
      const read = [
        ...(isList || spec.agg === 'count' ? [] : [spec.field]),
        ...(draft.widgetType === 'entity-list' ? splitList(spec.columns) : []),
        ...(draft.widgetType === 'chart-timeseries' ? [spec.dateField] : []),
        ...(draft.widgetType === 'alert-list' ? [spec.titleField, spec.statusField] : []),
        ...(spec.groupBy ? [spec.groupBy] : []),
        ...(spec.onlyField ? [spec.onlyField] : []),
      ];
      expect(read.length).toBeGreaterThan(0);
      for (const field of read) expect(fields).toHaveProperty(field);
      const statuses = fields[spec.statusField]?.enum;
      if (draft.widgetType === 'alert-list' && statuses) {
        for (const value of splitList(spec.alertValues)) expect(statuses).toContain(value);
      }
    },
  );

  it('never mixes customer invoices with supplier bills', () => {
    for (const item of WIDGET_PRESETS) {
      if (item.payload.spec.entity !== 'Invoice') continue;
      const { widgetType, spec } = draftFromPreset(item.payload, blank);
      expect(buildWidgetConfig(widgetType, spec)['filters']).toEqual({
        invoice_type: expect.stringMatching(/^(sales|purchase)$/),
      });
    }
  });

  it('comes back from a saved widget with what it groups by and limits to', () => {
    for (const item of WIDGET_PRESETS) {
      const { widgetType, spec } = draftFromPreset(item.payload, blank);
      const back = specFromConfig(buildWidgetConfig(widgetType, spec));
      expect(back.onlyField).toBe(spec.onlyField);
      expect(back.onlyValue).toBe(spec.onlyValue);
      if (widgetType === 'pivot-chart') expect(back.groupBy).toBe(spec.groupBy);
    }
  });

  it('keeps the dashboard and visibility already picked in the form', () => {
    const picked = { ...newWidgetDraft('sales', 'kpi-metric'), visibleDefault: false };
    const first = WIDGET_PRESETS[0];
    if (!first) throw new Error('no presets');
    const draft = draftFromPreset(first.payload, picked);
    expect(draft).toMatchObject({ dashboardKey: 'sales', visibleDefault: false });
    expect(draftFromPreset(presetFromDraft(draft, draft.title), picked)).toEqual(draft);
  });
});

import { describe, expect, it } from 'vitest';
import { DEFAULT_PIVOT_PERIOD, isPivotPeriod, measureToken, parseMeasure } from './pivot';
import { PIVOT_ENTITIES } from './pivotCatalog';
import { PIVOT_PRESETS } from './pivotPresets';
import { pivotSearch, setupFromParams } from './savedPivots';

describe('ready pivots', () => {
  it('has unique ids and titles, and no two that open the same pivot', () => {
    for (const key of ['id', 'title'] as const)
      expect(new Set(PIVOT_PRESETS.map((p) => p[key])).size).toBe(PIVOT_PRESETS.length);
    expect(new Set(PIVOT_PRESETS.map((p) => pivotSearch(p.setup))).size).toBe(PIVOT_PRESETS.length);
  });

  it.each(PIVOT_PRESETS.map((preset) => [preset.id, preset] as const))(
    '%s groups and measures what its records have',
    (_, { setup }) => {
      const entity = PIVOT_ENTITIES.find((e) => e.id === setup.entity);
      if (!entity) throw new Error(`no records called ${setup.entity}`);
      const dimensions = entity.dimensions.map((d) => d.id);
      expect(dimensions).toContain(setup.rows);
      if (setup.cols) expect(dimensions).toContain(setup.cols);
      expect(setup.cols).not.toBe(setup.rows);
      if (setup.measure) {
        expect(measureToken(parseMeasure(setup.measure, entity))).toBe(setup.measure);
        expect(entity.measures.map((m) => m.field)).toContain(setup.measure.split(':')[1]);
      }
      if (setup.period) {
        expect(isPivotPeriod(setup.period)).toBe(true);
        expect(setup.period).not.toBe(DEFAULT_PIVOT_PERIOD);
      }
      expect(setupFromParams(new URLSearchParams(pivotSearch(setup)))).toEqual(setup);
    },
  );
});

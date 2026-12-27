import { describe, expect, it } from 'vitest';
import { WAREHOUSE_PRESETS, WAREHOUSE_STARTERS } from './warehousePresets';

describe('warehouse templates', () => {
  it('leave out the warehouse every company already has: the server refuses a second MAIN', () => {
    const offered = [
      ...WAREHOUSE_PRESETS.map((preset) => preset.values),
      ...WAREHOUSE_STARTERS.map((starter) => starter.payload),
    ];
    expect(offered.length).toBeGreaterThan(0);
    expect(offered.filter((w) => String(w.code).toUpperCase() === 'MAIN')).toEqual([]);
    expect(offered.filter((w) => String(w.name).toLowerCase() === 'main warehouse')).toEqual([]);
  });
});

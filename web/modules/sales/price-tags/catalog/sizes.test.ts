import { describe, it, expect } from 'vitest';
import { PAGE_SIZES } from '../lib/units';
import type { SheetPreset, SizeCategory, SizeDef } from '../lib/types';
import { findLabelStock, stockDesignSize } from './labelPrinters';
import { SHEET_PRESETS, getSheetPreset } from './sheetPresets';
import {
  CUSTOM_SIZE_LIMITS,
  DEFAULT_SIZE_ID,
  LABEL_SIZES,
  SIZE_CATEGORIES,
  getLabelSize,
  groupSizes,
  makeLabelSize,
  sizesByCategory,
} from './sizes';

const FIT_TOLERANCE_MM = 0.5;

function pageDimensions(preset: SheetPreset): {
  widthMm: number;
  heightMm: number;
} {
  const page = PAGE_SIZES[preset.pageSizeId];
  return preset.orientation === 'landscape'
    ? { widthMm: page.heightMm, heightMm: page.widthMm }
    : { widthMm: page.widthMm, heightMm: page.heightMm };
}

function usedWidth(preset: SheetPreset): number {
  return (
    preset.marginLeftMm +
    preset.columns * preset.labelWidthMm +
    (preset.columns - 1) * preset.gutterXMm
  );
}

function usedHeight(preset: SheetPreset): number {
  return (
    preset.marginTopMm + preset.rows * preset.labelHeightMm + (preset.rows - 1) * preset.gutterYMm
  );
}

describe('LABEL_SIZES catalog', () => {
  it('has unique ids', () => {
    const ids = LABEL_SIZES.map((size) => size.id);
    expect(new Set(ids).size).toBe(ids.length);
  });

  it('keeps every dimension inside CUSTOM_SIZE_LIMITS', () => {
    for (const size of LABEL_SIZES) {
      expect(size.widthMm).toBeGreaterThanOrEqual(CUSTOM_SIZE_LIMITS.minMm);
      expect(size.widthMm).toBeLessThanOrEqual(CUSTOM_SIZE_LIMITS.maxMm);
      expect(size.heightMm).toBeGreaterThanOrEqual(CUSTOM_SIZE_LIMITS.minMm);
      expect(size.heightMm).toBeLessThanOrEqual(CUSTOM_SIZE_LIMITS.maxMm);
    }
  });

  it('gives every entry a non-empty shop-facing description', () => {
    for (const size of LABEL_SIZES) {
      expect(size.name.length).toBeGreaterThan(0);
      expect(size.description.length).toBeGreaterThan(0);
    }
  });

  it('resolves DEFAULT_SIZE_ID', () => {
    const def = getLabelSize(DEFAULT_SIZE_ID);
    expect(def).not.toBeNull();
    expect(def?.category).toBe('grocery');
  });

  it('resolves every sheetPresetId to a real preset with matching label dimensions', () => {
    const sheetSizes = LABEL_SIZES.filter((size) => size.category === 'sheet');
    expect(sheetSizes.length).toBeGreaterThan(0);
    for (const size of sheetSizes) {
      expect(size.sheetPresetId).toBeTruthy();
      const preset = getSheetPreset(size.sheetPresetId ?? null);
      expect(preset, `missing preset for ${size.id}`).not.toBeNull();
      expect(preset?.labelWidthMm).toBeCloseTo(size.widthMm, 5);
      expect(preset?.labelHeightMm).toBeCloseTo(size.heightMm, 5);
    }
  });

  it('gives clothing hang tags a punch hole inside the tag', () => {
    const tags: SizeDef[] = LABEL_SIZES.filter((size) => size.id.startsWith('hangtag-'));
    expect(tags.length).toBeGreaterThan(0);
    for (const tag of tags) {
      expect(tag.punchHole).toBeDefined();
      const hole = tag.punchHole;
      if (!hole) continue;
      expect(hole.offsetMm).toBeGreaterThan(hole.diameterMm / 2);
      expect(hole.offsetMm).toBeLessThan(tag.heightMm);
    }
  });
});

describe('Label printer sizes', () => {
  it('matches every roll size to its label stock', () => {
    const rolls = sizesByCategory('roll');
    expect(rolls.length).toBeGreaterThan(20);
    for (const size of rolls) {
      const stock = findLabelStock(size.labelStockId ?? '');
      expect(stock, `missing stock for ${size.id}`).not.toBeNull();
      expect(stockDesignSize(stock!)).toEqual({
        widthMm: size.widthMm,
        heightMm: size.heightMm,
      });
      expect(size.group).toBeTruthy();
    }
    expect(getLabelSize('roll-dk-11209')).toMatchObject({
      name: 'DK-11209 · Small address labels · 62 × 29 mm',
      widthMm: 62,
      heightMm: 29,
    });
    expect(getLabelSize('roll-dk-22205')).toBeNull();
    expect(getLabelSize('roll-dk-11219')).toBeNull();
    // A dumbbell die is no rectangle to design in, however long it is.
    expect(getLabelSize('roll-dymo-11351')).toBeNull();
  });

  it("names each printer once in a roll size's description", () => {
    for (const size of sizesByCategory('roll')) {
      expect(size.description, size.id).not.toMatch(/printers? printers\./);
    }
    expect(getLabelSize('roll-thermal-50x30mm')?.description).toContain(
      'for 2-inch thermal, 3-inch thermal and 4-inch thermal printers.',
    );
    expect(getLabelSize('roll-dk-11209')?.description).toContain(
      'for Brother QL and Brother QL wide printers.',
    );
  });

  it('groups pickers by category, splitting label printers by roll line', () => {
    const groups = groupSizes(LABEL_SIZES);
    expect(groups.map((group) => group.name)).toEqual([
      'Grocery',
      'Clothing',
      'Sticker sheets',
      'Label printers · Brother DK rolls',
      'Label printers · DYMO LabelWriter labels',
      'Label printers · Thermal label rolls',
      'Signs',
      'Social & web',
    ]);
    expect(groups.reduce((sum, group) => sum + group.sizes.length, 0)).toBe(LABEL_SIZES.length);
  });
});

describe('Social & web sizes', () => {
  it('ships the post, story and banner proportions', () => {
    expect(
      sizesByCategory('social').map((size) => [size.id, size.name, size.widthMm, size.heightMm]),
    ).toEqual([
      ['social-1x1', 'Social post 1:1', 210, 210],
      ['social-4x5', 'Social post 4:5', 216, 270],
      ['story-9x16', 'Story 9:16', 180, 320],
      ['banner-3x1', 'Web banner 3:1', 300, 100],
      ['banner-5x2', 'Banner 5:2', 300, 120],
      ['leaderboard-5x1', 'Leaderboard 5:1', 400, 80],
      ['skyscraper-1x5', 'Skyscraper 1:5', 80, 400],
    ]);
    expect(SIZE_CATEGORIES.find((entry) => entry.id === 'social')?.name).toBe('Social & web');
  });

  it('keeps each size true to the ratio in its name', () => {
    const ratios: Record<string, number> = {
      'social-1x1': 1,
      'social-4x5': 4 / 5,
      'story-9x16': 9 / 16,
      'banner-3x1': 3,
      'banner-5x2': 5 / 2,
      'leaderboard-5x1': 5,
      'skyscraper-1x5': 1 / 5,
    };
    for (const [id, ratio] of Object.entries(ratios)) {
      const size = getLabelSize(id);
      expect(size ? size.widthMm / size.heightMm : 0).toBeCloseTo(ratio, 6);
    }
  });
});

describe('getLabelSize', () => {
  it('returns null for null and unknown ids', () => {
    expect(getLabelSize(null)).toBeNull();
    expect(getLabelSize('')).toBeNull();
    expect(getLabelSize('not-a-size')).toBeNull();
  });

  it('returns the matching definition', () => {
    expect(getLabelSize('shelf-60x30')?.widthMm).toBe(60);
    expect(getLabelSize('shelf-60x30')?.heightMm).toBe(30);
  });
});

describe('SIZE_CATEGORIES', () => {
  it('covers every category used by the catalog', () => {
    const declared = new Set<SizeCategory>(SIZE_CATEGORIES.map((entry) => entry.id));
    expect(declared).toEqual(
      new Set<SizeCategory>(['grocery', 'clothing', 'sheet', 'roll', 'sign', 'social', 'custom']),
    );
    for (const size of LABEL_SIZES) {
      expect(declared.has(size.category)).toBe(true);
    }
  });

  it('partitions the catalog through sizesByCategory', () => {
    const total = SIZE_CATEGORIES.reduce((sum, entry) => sum + sizesByCategory(entry.id).length, 0);
    expect(total).toBe(LABEL_SIZES.length);
    expect(sizesByCategory('custom')).toEqual([]);
    expect(sizesByCategory('grocery').every((size) => size.category === 'grocery')).toBe(true);
  });
});

describe('makeLabelSize', () => {
  it('takes dimensions from the catalog when the id is known', () => {
    expect(makeLabelSize('shelf-38x25')).toEqual({
      widthMm: 38,
      heightMm: 25,
      sizeId: 'shelf-38x25',
    });
  });

  it('ignores explicit dimensions when the id is known', () => {
    expect(makeLabelSize('shelf-38x25', 999, 999)).toEqual({
      widthMm: 38,
      heightMm: 25,
      sizeId: 'shelf-38x25',
    });
  });

  it('keeps custom dimensions inside the limits', () => {
    expect(makeLabelSize(null, 120, 80)).toEqual({
      widthMm: 120,
      heightMm: 80,
      sizeId: null,
    });
  });

  it('clamps custom dimensions below the minimum', () => {
    const result = makeLabelSize(null, 1, -40);
    expect(result.widthMm).toBe(CUSTOM_SIZE_LIMITS.minMm);
    expect(result.heightMm).toBe(CUSTOM_SIZE_LIMITS.minMm);
    expect(result.sizeId).toBeNull();
  });

  it('clamps custom dimensions above the maximum', () => {
    const result = makeLabelSize(null, 10_000, 451);
    expect(result.widthMm).toBe(CUSTOM_SIZE_LIMITS.maxMm);
    expect(result.heightMm).toBe(CUSTOM_SIZE_LIMITS.maxMm);
  });

  it('falls back to the default size for unknown ids with no dimensions', () => {
    const fallback = getLabelSize(DEFAULT_SIZE_ID);
    const result = makeLabelSize('not-a-size');
    expect(result.widthMm).toBe(fallback?.widthMm);
    expect(result.heightMm).toBe(fallback?.heightMm);
    expect(result.sizeId).toBeNull();
  });

  it('falls back rather than producing NaN', () => {
    const result = makeLabelSize(null, Number.NaN, Number.POSITIVE_INFINITY);
    expect(Number.isFinite(result.widthMm)).toBe(true);
    expect(Number.isFinite(result.heightMm)).toBe(true);
  });
});

describe('SHEET_PRESETS', () => {
  it('has unique ids', () => {
    const ids = SHEET_PRESETS.map((preset) => preset.id);
    expect(new Set(ids).size).toBe(ids.length);
  });

  it('uses positive grids and non-negative spacing', () => {
    for (const preset of SHEET_PRESETS) {
      expect(preset.columns).toBeGreaterThanOrEqual(1);
      expect(preset.rows).toBeGreaterThanOrEqual(1);
      expect(Number.isInteger(preset.columns)).toBe(true);
      expect(Number.isInteger(preset.rows)).toBe(true);
      expect(preset.labelWidthMm).toBeGreaterThan(0);
      expect(preset.labelHeightMm).toBeGreaterThan(0);
      expect(preset.marginTopMm).toBeGreaterThanOrEqual(0);
      expect(preset.marginLeftMm).toBeGreaterThanOrEqual(0);
      expect(preset.gutterXMm).toBeGreaterThanOrEqual(0);
      expect(preset.gutterYMm).toBeGreaterThanOrEqual(0);
      expect(preset.description.length).toBeGreaterThan(0);
    }
  });

  it('fits every preset grid on its page', () => {
    for (const preset of SHEET_PRESETS) {
      const page = pageDimensions(preset);
      expect(usedWidth(preset), `${preset.id} overflows page width`).toBeLessThanOrEqual(
        page.widthMm + FIT_TOLERANCE_MM,
      );
      expect(usedHeight(preset), `${preset.id} overflows page height`).toBeLessThanOrEqual(
        page.heightMm + FIT_TOLERANCE_MM,
      );
    }
  });

  it('includes the common label-stock grids', () => {
    const ids = SHEET_PRESETS.map((preset) => preset.id);
    for (const id of [
      'a4-3x7-63x38',
      'a4-3x8-63x33',
      'a4-2x7-99x38',
      'a4-2x4-99x67',
      'a4-5x13-38x21',
      'a4-4x10-45x25',
      'letter-3x10-66x25',
      'a4-2x3-99x93',
      'a4-1x1-a4',
      'a4-2x2-a6',
      'a4-3x2-a7',
      'a4-2x5-99x57',
    ]) {
      expect(ids).toContain(id);
    }
  });
});

describe('getSheetPreset', () => {
  it('returns null for null and unknown ids', () => {
    expect(getSheetPreset(null)).toBeNull();
    expect(getSheetPreset('')).toBeNull();
    expect(getSheetPreset('nope')).toBeNull();
  });

  it('returns the matching preset', () => {
    const preset = getSheetPreset('a4-3x7-63x38');
    expect(preset?.columns).toBe(3);
    expect(preset?.rows).toBe(7);
  });
});

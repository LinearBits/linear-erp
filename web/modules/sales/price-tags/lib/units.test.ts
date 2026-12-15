import { describe, it, expect } from 'vitest';
import {
  MM_TO_PX,
  PAGE_SIZES,
  PAGE_SIZE_OPTIONS,
  PX_TO_MM,
  mmToPx,
  mmToPxAtDpi,
  ptToMm,
  pxToMm,
  resolvePageSize,
  roundMm,
} from './units';

describe('pixel conversions', () => {
  it('uses the 96 dpi reference pixel', () => {
    expect(mmToPx(25.4)).toBeCloseTo(96, 9);
    expect(pxToMm(96)).toBeCloseTo(25.4, 9);
    expect(MM_TO_PX * PX_TO_MM).toBeCloseTo(1, 12);
  });

  it('round-trips through zoom', () => {
    expect(pxToMm(mmToPx(63.5, 2.5), 2.5)).toBeCloseTo(63.5, 9);
    expect(pxToMm(mmToPx(0.25, 0.4), 0.4)).toBeCloseTo(0.25, 9);
  });

  it('scales by zoom', () => {
    expect(mmToPx(10, 2)).toBeCloseTo(mmToPx(10) * 2, 9);
    expect(pxToMm(100, 2)).toBeCloseTo(pxToMm(100) / 2, 9);
  });

  it('converts at an arbitrary dpi', () => {
    expect(mmToPxAtDpi(25.4, 300)).toBeCloseTo(300, 9);
    expect(mmToPxAtDpi(10, 96)).toBeCloseTo(mmToPx(10), 9);
  });
});

describe('point conversions', () => {
  it('maps an inch to 72 points', () => {
    expect(ptToMm(72)).toBeCloseTo(25.4, 9);
  });
});

describe('roundMm', () => {
  it('snaps to the default tenth of a millimetre', () => {
    expect(roundMm(12.34)).toBe(12.3);
    expect(roundMm(12.36)).toBe(12.4);
    expect(roundMm(-3.04)).toBe(-3);
    expect(roundMm(-3.06)).toBe(-3.1);
  });

  it('avoids float drift', () => {
    expect(roundMm(0.1 + 0.2)).toBe(0.3);
    expect(roundMm(2.68, 0.05)).toBe(2.7);
    expect(roundMm(1.0000000001)).toBe(1);
    expect(roundMm(38.1 * 3)).toBe(114.3);
  });

  it('honours a custom step', () => {
    expect(roundMm(7.3, 0.5)).toBe(7.5);
    expect(roundMm(7.2, 1)).toBe(7);
    expect(roundMm(63.47, 0.25)).toBe(63.5);
  });

  it('degrades safely on a bad step or value', () => {
    expect(roundMm(5.12345, 0)).toBe(5.1235);
    expect(roundMm(Number.NaN)).toBe(0);
  });
});

describe('page sizes', () => {
  it('exposes every catalogued size as an option', () => {
    for (const id of PAGE_SIZE_OPTIONS) {
      expect(PAGE_SIZES[id].id).toBe(id);
    }
    expect(PAGE_SIZE_OPTIONS.length).toBe(Object.keys(PAGE_SIZES).length);
  });

  it('resolves portrait dimensions', () => {
    expect(resolvePageSize({ pageSizeId: 'A4', orientation: 'portrait' })).toEqual({
      widthMm: 210,
      heightMm: 297,
    });
    expect(resolvePageSize({ pageSizeId: 'LETTER', orientation: 'portrait' })).toEqual({
      widthMm: 215.9,
      heightMm: 279.4,
    });
  });

  it('swaps width and height for landscape', () => {
    expect(resolvePageSize({ pageSizeId: 'A4', orientation: 'landscape' })).toEqual({
      widthMm: 297,
      heightMm: 210,
    });
    expect(resolvePageSize({ pageSizeId: 'A6', orientation: 'landscape' })).toEqual({
      widthMm: 148,
      heightMm: 105,
    });
  });

  it('applies custom dimensions', () => {
    expect(
      resolvePageSize({
        pageSizeId: 'CUSTOM',
        customPageWidthMm: 120,
        customPageHeightMm: 80,
        orientation: 'portrait',
      }),
    ).toEqual({ widthMm: 120, heightMm: 80 });

    expect(
      resolvePageSize({
        pageSizeId: 'CUSTOM',
        customPageWidthMm: 120,
        customPageHeightMm: 80,
        orientation: 'landscape',
      }),
    ).toEqual({ widthMm: 80, heightMm: 120 });
  });

  it('falls back to the CUSTOM placeholder when dimensions are missing or invalid', () => {
    expect(resolvePageSize({ pageSizeId: 'CUSTOM', orientation: 'portrait' })).toEqual({
      widthMm: 210,
      heightMm: 297,
    });
    expect(
      resolvePageSize({
        pageSizeId: 'CUSTOM',
        customPageWidthMm: 0,
        customPageHeightMm: -5,
        orientation: 'portrait',
      }),
    ).toEqual({ widthMm: 210, heightMm: 297 });
  });

  it('ignores custom dimensions for named sizes', () => {
    expect(
      resolvePageSize({
        pageSizeId: 'A5',
        customPageWidthMm: 999,
        customPageHeightMm: 999,
        orientation: 'portrait',
      }),
    ).toEqual({ widthMm: 148, heightMm: 210 });
  });
});

import { describe, expect, it } from 'vitest';
import type { LabelData } from '../../lib/types';
import type { SheetItem } from '../../lib/sheetItems';
import {
  describeBatchFailure,
  largestTrimMm,
  rasterSizeNotice,
  rasterisesToPixels,
} from './exportSizeGuard';

const DPI_OPTIONS = [150, 300, 600];

function item(widthMm: number, heightMm: number): SheetItem {
  const data = {
    name: 'Design',
    templateId: null,
    size: { widthMm, heightMm, sizeId: null },
    productId: null,
    background: { fill: '#ffffff' },
    elements: [],
  } satisfies LabelData;
  return { data, product: null };
}

describe('rasterisesToPixels', () => {
  it('is true only for the formats that draw into a canvas', () => {
    expect(rasterisesToPixels('png', 'image')).toBe(true);
    expect(rasterisesToPixels('social', 'image')).toBe(true);
    expect(rasterisesToPixels('zip', 'image')).toBe(true);
    expect(rasterisesToPixels('zip', 'pdf')).toBe(false);
    expect(rasterisesToPixels('sheet', 'image')).toBe(false);
    expect(rasterisesToPixels('svg', 'image')).toBe(false);
    expect(rasterisesToPixels('json', 'image')).toBe(false);
  });
});

describe('largestTrimMm', () => {
  it('takes the largest width and height across the batch', () => {
    expect(largestTrimMm([item(60, 40), item(100, 30), item(50, 90)])).toEqual({
      widthMm: 100,
      heightMm: 90,
    });
  });

  it('is null for an empty or nonsensical batch', () => {
    expect(largestTrimMm([])).toBeNull();
    expect(largestTrimMm([item(Number.NaN, Number.NaN)])).toBeNull();
  });
});

describe('rasterSizeNotice', () => {
  const base = {
    zipItemFormat: 'image' as const,
    dpiOptions: DPI_OPTIONS,
    fixedPx: null,
  };

  it('says nothing about a PDF, however big the page', () => {
    expect(
      rasterSizeNotice({
        ...base,
        format: 'sheet',
        dpi: 600,
        largestMm: { widthMm: 297, heightMm: 420 },
      }),
    ).toBeNull();
  });

  it('says nothing about a shelf tag at any resolution', () => {
    expect(
      rasterSizeNotice({
        ...base,
        format: 'png',
        dpi: 600,
        largestMm: { widthMm: 60, heightMm: 40 },
      }),
    ).toBeNull();
  });

  it('warns about a 600 dpi poster and offers the resolution that works', () => {
    const notice = rasterSizeNotice({
      ...base,
      format: 'png',
      dpi: 600,
      largestMm: { widthMm: 297, heightMm: 420 },
    });

    expect(notice?.tone).toBe('warning');
    expect(notice?.id).toBe('canvas-size');
    expect(notice?.actions).toEqual([{ label: 'Use 300 dpi', patch: { dpi: 300 } }]);
  });

  it('judges a ZIP by its largest design, not its first', () => {
    const largest = largestTrimMm([item(60, 40), item(297, 420)]);
    const notice = rasterSizeNotice({
      ...base,
      format: 'zip',
      dpi: 600,
      largestMm: largest,
    });

    expect(notice).not.toBeNull();
  });

  it('offers nothing to change for a fixed social slot', () => {
    const notice = rasterSizeNotice({
      ...base,
      format: 'social',
      dpi: 300,
      largestMm: null,
      fixedPx: { width: 20000, height: 20000 },
    });

    expect(notice?.actions).toEqual([]);
    expect(notice?.detail).toContain('Export a PDF instead');
  });
});

describe('describeBatchFailure', () => {
  it('says which tag of how many gave up', () => {
    expect(describeBatchFailure('Dates 1kg', 6, 300)).toBe(
      '“Dates 1kg” — tag 7 of 300 — stopped the export.',
    );
  });

  it('copes with a design nobody named', () => {
    expect(describeBatchFailure('  ', 0, 2)).toBe('one design — tag 1 of 2 — stopped the export.');
  });
});

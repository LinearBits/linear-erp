import { describe, expect, it } from 'vitest';
import type { LabelData, ProjectSettings, ResolvedModulesPrimitive } from '../types';
import { encodeBarcode } from './barcode';
import { encodeElementBarcode } from './codeSource';
import { resolveLabel } from './labelRender';
import { approximateMeasurer } from './textMeasure';

describe('encodeElementBarcode', () => {
  it("prints a product's 12-digit UPC-A under EAN-13 as that UPC-A, not as data digits", () => {
    const fromProduct = encodeElementBarcode(
      { source: 'barcode', symbology: 'EAN13' },
      '036000291452',
    );
    const upc = encodeBarcode('036000291452', 'UPC');
    expect(fromProduct.error).toBeNull();
    expect(fromProduct.pattern?.text).toBe('0036000291452');
    expect(fromProduct.pattern?.bars).toEqual(upc.pattern?.bars);
    // Before, the 12 digits took an EAN-13 check digit of their own: a different product.
    expect(encodeBarcode('036000291452', 'EAN13').pattern?.text).toBe('0360002914522');
  });

  it("holds a product's EAN-13 in an ITF-14 with the zero indicator", () => {
    const { pattern, error } = encodeElementBarcode(
      { source: 'sku', symbology: 'ITF14' },
      '4006381333931',
    );
    expect(error).toBeNull();
    expect(pattern?.text).toBe('04006381333931');
  });

  it('keeps the data-digit shorthand for typed literals and for codes whose check digit fails', () => {
    expect(
      encodeElementBarcode({ source: 'literal', symbology: 'EAN13' }, '036000291452').pattern?.text,
    ).toBe('0360002914522');
    expect(
      encodeElementBarcode({ source: 'barcode', symbology: 'EAN13' }, '400638133393').pattern?.text,
    ).toBe('4006381333931');
    expect(
      encodeElementBarcode({ source: 'barcode', symbology: 'EAN13' }, '4006381333931').pattern
        ?.text,
    ).toBe('4006381333931');
    expect(
      encodeElementBarcode({ source: 'barcode', symbology: 'EAN13' }, '40063813339').error,
    ).toMatch(/needs 12 or 13 digits/);
  });
});

describe('product barcodes on a printed label', () => {
  it('draws the UPC-A bars for a 12-digit product barcode under an EAN-13 element', () => {
    const settings: ProjectSettings = {
      currency: 'USD',
      locale: 'en-US',
      showUnitPrice: false,
      unitPriceBasis: 'kg',
      charmEnding: 'none',
    };
    const label = (source: 'barcode' | 'literal', symbology: 'EAN13' | 'UPC'): LabelData => ({
      name: 'Shelf',
      templateId: null,
      size: { widthMm: 60, heightMm: 30, sizeId: null },
      productId: 'p1',
      background: { fill: '#ffffff' },
      elements: [
        {
          id: 'code',
          type: 'barcode',
          frame: { xMm: 0, yMm: 0, wMm: 50, hMm: 20 },
          symbology,
          source,
          literal: '036000291452',
          showText: false,
          quietZone: false,
          color: '#000000',
          background: '#ffffff',
        },
      ],
    });
    const product = { id: 'p1', name: 'Cola', price: 199, barcode: '036000291452' };
    const rects = (data: LabelData) =>
      (
        resolveLabel(data, product, { settings, measurer: approximateMeasurer })
          .primitives[0] as ResolvedModulesPrimitive
      ).rects;
    expect(rects(label('barcode', 'EAN13'))).toEqual(rects(label('literal', 'UPC')));
    expect(rects(label('literal', 'EAN13'))).not.toEqual(rects(label('literal', 'UPC')));
  });
});

import { describe, expect, it } from 'vitest';
import { parseScaleBarcode, scanMatchOf } from './scanner';

describe('POS scanner helpers', () => {
  it('parses EAN-13 variable-weight scale barcodes with prefix 20-29', () => {
    expect(parseScaleBarcode('2000123004509')).toEqual({
      plu: '123',
      blank: '2000123000008',
      weightKg: 0.45,
    });
    expect(parseScaleBarcode('2900005012501')).toEqual({
      plu: '5',
      blank: '2900005000006',
      weightKg: 1.25,
    });
    expect(parseScaleBarcode('2011662002507')?.blank).toBe('2011662000008');
    expect(parseScaleBarcode('1234567890123')).toBeNull();
    expect(parseScaleBarcode('2000000005001')).toBeNull();
    expect(parseScaleBarcode('2000123000001')).toBeNull();
  });

  it('recognizes coupon matches from lookupBarcode responses', () => {
    expect(
      scanMatchOf(
        { matches: [{ entityType: 'coupon', entityId: 'cp-1', label: 'SAVE10' }] },
        'save10',
      ),
    ).toEqual({ kind: 'coupon', code: 'SAVE10' });
  });

  it('sells all a pack holds when its barcode is scanned', () => {
    const scan = (match: Record<string, unknown>) => scanMatchOf({ matches: [match] }, '99');
    expect(
      scan({ entityType: 'product', entityId: 'p-1', pack_name: 'Case', pack_units: 12 }),
    ).toEqual({
      kind: 'product',
      productId: 'p-1',
      variantId: null,
      pack: { name: 'Case', units: 12 },
    });
    expect(
      scan({ entityType: 'variant', entityId: 'v-1', product_id: 'p-1', pack_units: 0 }),
    ).toEqual({ kind: 'product', productId: 'p-1', variantId: 'v-1' });
  });
});

import { describe, expect, it } from 'vitest';
import {
  clampCopies,
  labelCode,
  labelCount,
  labelItemsFor,
  LABEL_PRESETS,
  labelsPerSheet,
  layoutSheets,
  mergeLabelItems,
  parseIdList,
  presetById,
  type LabelItem,
  variantSuffix,
} from './labels';

const item = (key: string, copies: number, extra: Partial<LabelItem> = {}): LabelItem => ({
  key,
  productId: key,
  name: key,
  variantName: '',
  sku: `SKU-${key}`,
  barcode: '',
  price: 10,
  copies,
  ...extra,
});

describe('label sheets', () => {
  it('fits every A4 preset on its page', () => {
    for (const p of LABEL_PRESETS) {
      expect(p.marginLeft + p.columns * p.width + (p.columns - 1) * p.gapX).toBeLessThanOrEqual(
        p.pageWidth + 0.01,
      );
      expect(p.marginTop + p.rows * p.height + (p.rows - 1) * p.gapY).toBeLessThanOrEqual(
        p.pageHeight + 0.01,
      );
    }
    expect(presetById('nope')).toBe(LABEL_PRESETS[0]);
  });

  it('repeats items by copies and pads the last sheet', () => {
    const preset = presetById('a4-21');
    const sheets = layoutSheets([item('a', 20), item('b', 3)], preset);
    expect(sheets).toHaveLength(2);
    expect(sheets[0]!.filter(Boolean)).toHaveLength(21);
    expect(sheets[1]!.slice(0, 2).map((c) => c?.key)).toEqual(['b', 'b']);
    expect(sheets[1]!.slice(2).every((c) => c === null)).toBe(true);
    expect(labelCount([item('a', 20), item('b', 3)])).toBe(23);
  });

  it('skips cells already used on a part-used sheet', () => {
    const preset = presetById('a4-21');
    const [first] = layoutSheets([item('a', 2)], preset, 5);
    expect(first!.slice(0, 5).every((c) => c === null)).toBe(true);
    expect(first![5]?.key).toBe('a');
    // Skipping a whole sheet or more is capped to one cell short of it.
    expect(layoutSheets([item('a', 1)], preset, 99)[0]![labelsPerSheet(preset) - 1]?.key).toBe('a');
    expect(layoutSheets([item('a', 0)], preset, 3)).toEqual([]);
  });

  it('prints the barcode, else the SKU, when Code 128 can carry it', () => {
    expect(labelCode({ barcode: '6221234567890', sku: 'X' })).toBe('6221234567890');
    expect(labelCode({ barcode: '', sku: 'TEE-M' })).toBe('TEE-M');
    expect(labelCode({ barcode: 'قهوة', sku: 'كود' })).toBe('');
  });

  it('merges repeated items and clamps copies', () => {
    const merged = mergeLabelItems([item('a', 2)], [item('a', 3), item('b', 1)]);
    expect(merged.map((m) => [m.key, m.copies])).toEqual([
      ['a', 5],
      ['b', 1],
    ]);
    expect(clampCopies('7.9')).toBe(7);
    expect(clampCopies(-2)).toBe(0);
    expect(clampCopies('9999')).toBe(500);
    expect(clampCopies('x')).toBe(0);
  });

  it('labels each variant of a product that has them, priced by its mode', () => {
    const products = [
      { id: 'p1', name: 'Tee', sku: 'TEE', price: 20, barcode: '' },
      { id: 'p2', name: 'Mug', sku: 'MUG', price: 8, barcode: '6221000000017' },
    ];
    const variants = [
      { id: 'v1', product_id: 'p1', name: 'Tee - M / Red', sku: 'TEE-M-RED', pricing_mode: 'same' },
      {
        id: 'v2',
        product_id: 'p1',
        name: 'Tee - L / Red',
        sku: 'TEE-L-RED',
        pricing_mode: 'extra',
        price_extra: 2,
      },
    ];
    const rows = labelItemsFor(products, variants, 3);
    expect(rows.map((r) => [r.key, r.variantName, r.price, r.copies])).toEqual([
      ['variant:v1', 'M / Red', 20, 3],
      ['variant:v2', 'L / Red', 22, 3],
      ['product:p2', '', 8, 3],
    ]);
    expect(variantSuffix('Tee', 'Blue tee')).toBe('Blue tee');
  });

  it('reads a capped, unique id list from a link', () => {
    expect(parseIdList(null, 5)).toEqual([]);
    expect(parseIdList(' a, b,,a ,c', 5)).toEqual(['a', 'b', 'c']);
    expect(parseIdList('a,b,c,d', 2)).toEqual(['a', 'b']);
  });

  it('preserves exact ordering and copy clamping across large product/variant batches', () => {
    const products = Array.from({ length: 200 }, (_, i) => ({
      id: `p-${i}`,
      name: `Prod ${i}`,
      sku: `SKU-${i}`,
      price: i + 1,
      barcode: '',
    }));
    const variants = [
      { id: 'v-50-a', product_id: 'p-50', name: 'Prod 50 - S', sku: 'S50', pricing_mode: 'same' },
      {
        id: 'v-50-b',
        product_id: 'p-50',
        name: 'Prod 50 - L',
        sku: 'L50',
        pricing_mode: 'extra',
        price_extra: 5,
      },
      { id: 'v-orphan', product_id: 'p-missing', name: 'Orphan', sku: 'ORP', pricing_mode: 'same' },
    ];
    const built = labelItemsFor(products, variants, 2);
    // 199 single-row products + 2 variants for p-50 = 201 rows; orphan ignored.
    expect(built).toHaveLength(201);
    expect(built[49]?.key).toBe('product:p-49');
    expect(built[50]?.key).toBe('variant:v-50-a');
    expect(built[50]?.variantName).toBe('S');
    expect(built[51]?.key).toBe('variant:v-50-b');
    expect(built[51]?.price).toBe(56);
    expect(built[52]?.key).toBe('product:p-51');

    const merged = mergeLabelItems(built, [
      item('variant:v-50-a', 4),
      item('product:p-new', 3),
      item('variant:v-50-a', 1000),
    ]);
    expect(merged).toHaveLength(202);
    expect(merged[50]?.copies).toBe(500);
    expect(merged[201]?.key).toBe('product:p-new');
    expect(merged[201]?.copies).toBe(3);
  });
});

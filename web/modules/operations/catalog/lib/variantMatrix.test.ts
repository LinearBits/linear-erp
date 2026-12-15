import { describe, expect, it } from 'vitest';
import {
  attributeValuesOf,
  combinationCount,
  combinationKey,
  combinations,
  existingCombinationKeys,
  parseValueList,
  previewVariantName,
  previewVariantSku,
  repeatedOptionName,
} from './variantMatrix';

describe('variant matrix', () => {
  it('reads attribute values in display order without repeats', () => {
    expect(
      attributeValuesOf({
        id: 'a',
        values: [
          { value: 'L', display_order: 2 },
          { value: 'S', display_order: 0 },
          { value: 'M', display_order: 1 },
          { value: 's', display_order: 3 },
          { value: ' ' },
        ],
      }),
    ).toEqual(['S', 'M', 'L']);
    expect(attributeValuesOf({ id: 'a', values: ['Red', 'Blue'] })).toEqual(['Red', 'Blue']);
    expect(attributeValuesOf({ id: 'a' })).toEqual([]);
    expect(parseValueList('S, M,\nL, m,,')).toEqual(['S', 'M', 'L']);
  });

  it('builds every combination of the picked values', () => {
    const options = [
      { name: 'Size', values: ['S', 'M'] },
      { name: 'Colour', values: ['Red', 'Blue', 'Black'] },
      { name: 'Fit', values: [] },
    ];
    const combos = combinations(options);
    expect(combos).toHaveLength(6);
    expect(combinationCount(options)).toBe(6);
    expect(combos[0]!.attributes).toEqual({ Size: 'S', Colour: 'Red' });
    expect(combos[5]!.attributes).toEqual({ Size: 'M', Colour: 'Black' });
    expect(combinations([{ name: 'Size', values: [] }])).toEqual([]);
  });

  it('makes each combination once and finds two picked attributes with one name', () => {
    const combos = combinations([
      { name: 'Size', values: ['S', 's', 'M'] },
      { name: 'Colour', values: ['Red'] },
    ]);
    expect(combos.map((c) => c.attributes)).toEqual([
      { Size: 'S', Colour: 'Red' },
      { Size: 'M', Colour: 'Red' },
    ]);
    expect(
      repeatedOptionName([
        { name: 'Size', values: ['S'] },
        { name: 'Colour', values: ['Red'] },
        { name: ' size ', values: ['M'] },
      ]),
    ).toBe('size');
    expect(
      repeatedOptionName([
        { name: 'Size', values: ['S'] },
        { name: 'size', values: [] },
      ]),
    ).toBeNull();
  });

  it('matches combinations whatever the case or order', () => {
    expect(combinationKey({ Size: 'M', Colour: 'Red' })).toBe(
      combinationKey({ colour: 'red', size: 'm' }),
    );
    const existing = existingCombinationKeys([
      { id: 'v1', attributes: { colour: 'RED', size: 'm' } },
      { id: 'v2', attributes: null },
      { id: 'v3', attributes: ['x'] },
    ]);
    expect(existing.has(combinationKey({ Size: 'M', Colour: 'Red' }))).toBe(true);
    expect(existing.size).toBe(1);
  });

  it('previews the name and SKU the server makes', () => {
    const attrs = { Size: 'Extra large', Colour: 'Red' };
    expect(previewVariantName('Tee', attrs)).toBe('Tee - Red / Extra large');
    expect(previewVariantSku({ sku: 'tee-shirt', name: 'Tee' }, attrs)).toBe(
      'TEE-SHIRT-RED-EXTRALAR',
    );
    expect(previewVariantSku({ sku: '', name: 'Black pepper' }, { Weight: '250 g' })).toBe(
      'BLACKP-250G',
    );
  });
});

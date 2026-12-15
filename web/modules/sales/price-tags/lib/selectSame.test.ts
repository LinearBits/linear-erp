import { describe, expect, it } from 'vitest';
import type { LabelElement, TextStyle } from '../types';
import { selectSameIds, selectSameKey } from './selectSame';

const frame = { xMm: 0, yMm: 0, wMm: 10, hMm: 5 };

function text(
  id: string,
  style: Partial<TextStyle> = {},
  extra: Partial<LabelElement> = {},
): LabelElement {
  return {
    id,
    type: 'text',
    frame,
    content: id,
    style: {
      fontToken: 'inter',
      sizePt: 10,
      weight: 400,
      color: '#000',
      align: 'left',
      valign: 'top',
      lineHeight: 1.2,
      ...style,
    },
    ...extra,
  } as LabelElement;
}

function price(id: string, style: Partial<TextStyle> = {}): LabelElement {
  const base = text(id, style);
  return {
    ...base,
    type: 'price',
    field: 'price',
    style: {
      ...(base as { style: TextStyle }).style,
      currencyDisplay: 'symbol',
      currencyPosition: 'before',
      centsStyle: 'inline',
      centsScale: 1,
    },
  } as LabelElement;
}

function shape(id: string, extra: Partial<LabelElement> = {}): LabelElement {
  return {
    id,
    type: 'shape',
    frame,
    shape: 'rect',
    fill: '#fff',
    ...extra,
  } as LabelElement;
}

describe('selectSameKey', () => {
  it('keys fonts by family, weight and italic, and only for text and price', () => {
    expect(selectSameKey(text('a'), 'font')).toBe('inter|400|normal');
    expect(selectSameKey(price('b', { fontToken: 'oswald', weight: 700 }), 'font')).toBe(
      'oswald|700|normal',
    );
    expect(selectSameKey(text('c', { italic: false }), 'font')).toBe(
      selectSameKey(text('d'), 'font'),
    );
    expect(selectSameKey(shape('e'), 'font')).toBeNull();
    expect(selectSameKey(shape('e'), 'type')).toBe('shape');
  });
});

describe('selectSameIds', () => {
  const elements = [
    text('headline', { fontToken: 'oswald', weight: 700 }),
    shape('badge'),
    price('price', { fontToken: 'oswald', weight: 700 }),
    text('fine', { sizePt: 6 }),
    text('italic', { fontToken: 'oswald', weight: 700, italic: true }),
    shape('hidden-shape', { hidden: true }),
    shape('locked-shape', { locked: true }),
    text('ghost', { fontToken: 'oswald', weight: 700 }, { hidden: true }),
  ];

  it("selects every visible element of the anchor's type in document order", () => {
    expect(selectSameIds([elements[1]!], elements, 'type')).toEqual(['badge', 'locked-shape']);
    expect(selectSameIds([elements[3]!], elements, 'type')).toEqual(['headline', 'fine', 'italic']);
  });

  it("selects text and price elements sharing the anchor's font face", () => {
    expect(selectSameIds([elements[0]!], elements, 'font')).toEqual(['headline', 'price']);
    expect(selectSameIds([elements[3]!], elements, 'font')).toEqual(['fine']);
  });

  it('matches any anchor in a mixed selection and ignores ones without a font', () => {
    expect(selectSameIds([elements[1]!, elements[2]!], elements, 'type')).toEqual([
      'badge',
      'price',
      'locked-shape',
    ]);
    expect(selectSameIds([elements[1]!, elements[4]!], elements, 'font')).toEqual(['italic']);
    expect(selectSameIds([elements[1]!], elements, 'font')).toEqual([]);
  });

  it('keeps a hidden anchor but leaves other hidden elements out', () => {
    expect(selectSameIds([elements[5]!], elements, 'type')).toEqual([
      'badge',
      'hidden-shape',
      'locked-shape',
    ]);
    expect(selectSameIds([], elements, 'type')).toEqual([]);
  });
});

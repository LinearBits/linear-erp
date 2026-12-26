import { describe, expect, it } from 'vitest';
import type { LabelNodeShape, Product } from '../../lib/types';
import { preflightJumps, splitJumps } from './preflightTargets';

const node: LabelNodeShape = {
  id: 'n1',
  type: 'label',
  position: { x: 0, y: 0 },
  data: {
    name: 'Weekly offer',
    templateId: null,
    size: { widthMm: 60, heightMm: 40, sizeId: null },
    productId: null,
    background: { fill: '#ffffff' },
    elements: [
      {
        id: 'price',
        type: 'price',
        name: 'big-price',
        frame: { xMm: 0, yMm: 0, wMm: 30, hMm: 10 },
        field: 'price',
        style: {
          fontToken: 'inter',
          sizePt: 20,
          weight: 700,
          color: '#000000',
          align: 'left',
          valign: 'middle',
          lineHeight: 1,
          currencyDisplay: 'symbol',
          currencyPosition: 'before',
          centsStyle: 'inline',
          centsScale: 0.5,
        },
      },
    ],
  },
};

const products: Record<string, Product> = {
  p1: { id: 'p1', name: 'Coffee', price: 100 },
  p2: { id: 'p2', name: '  ', price: 100 },
};

describe('preflight jumps', () => {
  it('names products, designs, elements and the Brand kit', () => {
    expect(
      preflightJumps(
        [
          { kind: 'product', productId: 'p1' },
          { kind: 'product', productId: 'p2' },
          { kind: 'design', nodeId: 'n1' },
          { kind: 'design', nodeId: 'n1', elementId: 'price' },
          { kind: 'brand' },
        ],
        [node],
        products,
      ).map(({ label, description }) => [label, description]),
    ).toEqual([
      ['Coffee', 'Open product Coffee'],
      ['Untitled product', 'Open product Untitled product'],
      ['Weekly offer', 'Select design Weekly offer'],
      ['Weekly offer · Big price', 'Select Big price on design Weekly offer'],
      ['Brand kit', 'Open the Brand kit'],
    ]);
  });

  it('names bound designs like the canvas and unnamed prices by field', () => {
    const bound: LabelNodeShape = {
      ...node,
      data: {
        ...node.data,
        productId: 'p1',
        elements: [
          { ...node.data.elements[0], name: undefined, field: 'oldPrice' },
        ] as LabelNodeShape['data']['elements'],
      },
    };
    expect(
      preflightJumps([{ kind: 'design', nodeId: 'n1', elementId: 'price' }], [bound], products)[0],
    ).toMatchObject({
      label: 'Coffee · Was price',
      description: 'Select Was price on design Coffee',
    });
  });

  it('drops targets that were deleted and falls back to the design', () => {
    const jumps = preflightJumps(
      [
        { kind: 'product', productId: 'gone' },
        { kind: 'design', nodeId: 'gone' },
        { kind: 'design', nodeId: 'n1', elementId: 'gone' },
      ],
      [node],
      products,
    );
    expect(jumps).toEqual([
      {
        target: { kind: 'design', nodeId: 'n1' },
        label: 'Weekly offer',
        description: 'Select design Weekly offer',
      },
    ]);
    expect(preflightJumps(undefined, [node], products)).toEqual([]);
  });

  it('shows a few jumps until expanded', () => {
    const items = [1, 2, 3, 4, 5, 6];
    expect(splitJumps(items, false)).toEqual({
      shown: [1, 2, 3, 4],
      hidden: 2,
    });
    expect(splitJumps(items, true)).toEqual({ shown: items, hidden: 0 });
    expect(splitJumps([1, 2], false)).toEqual({ shown: [1, 2], hidden: 0 });
  });
});

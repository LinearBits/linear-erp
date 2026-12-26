import { beforeEach, describe, expect, it } from 'vitest';
import type { Frame, ShapeElement, TextElement } from '../../lib/types';
import { DEFAULT_PRICE_STYLE, DEFAULT_TEXT_STYLE } from '../../lib/elementFactory';
import { emptyDoc } from '../../store/defaults';
import { useProjectStore } from '../../store/projectStore';
import {
  insertAdBlock,
  insertBadge,
  subscribeCreateInserts,
  type CreateInsert,
} from './badgeInsert';

const store = () => useProjectStore.getState();

function overlapArea(a: Frame, b: Frame): number {
  const x = Math.min(a.xMm + a.wMm, b.xMm + b.wMm) - Math.max(a.xMm, b.xMm);
  const y = Math.min(a.yMm + a.hMm, b.yMm + b.hMm) - Math.max(a.yMm, b.yMm);
  return Math.max(0, x) * Math.max(0, y);
}

function addDesign(widthMm = 60, heightMm = 30): string {
  return store().addLabel({
    name: 'Shelf tag',
    templateId: null,
    size: { widthMm, heightMm, sizeId: null },
    productId: null,
    background: { fill: '#ffffff' },
    elements: [],
  });
}

beforeEach(() => {
  store().loadDoc(emptyDoc('Badge insert test'));
});

describe('insertBadge', () => {
  it('adds, selects and edits the badge as one undoable step', () => {
    const nodeId = addDesign();
    const depth = store().past.length;

    const node = insertBadge(nodeId, 'halal', 'bilingual');

    expect(node?.id).toBe(nodeId);
    const elements = store().nodes[0]!.data.elements;
    expect(elements.map((element) => element.type)).toEqual(['shape', 'text', 'text']);
    expect(store().selectedElementIds).toEqual(elements.map((element) => element.id));
    expect(store().editingLabelId).toBe(nodeId);
    expect(store().past).toHaveLength(depth + 1);

    store().undo();
    expect(store().nodes[0]!.data.elements).toHaveLength(0);
    store().redo();
    expect(store().nodes[0]!.data.elements.map((element) => element.id)).toEqual(
      elements.map((element) => element.id),
    );
  });

  it('keeps back-to-back badges as separate undo steps', () => {
    const nodeId = addDesign();
    insertBadge(nodeId, 'new', 'en');
    insertBadge(nodeId, 'ramadan-ribbon', 'ar');
    expect(store().nodes[0]!.data.elements).toHaveLength(2 + 4);

    store().undo();
    expect(store().nodes[0]!.data.elements).toHaveLength(2);
  });

  it('offsets a repeated badge instead of burying the first', () => {
    const nodeId = addDesign(100, 120);
    insertBadge(nodeId, 'halal', 'bilingual');
    const [first] = store().nodes[0]!.data.elements;
    insertBadge(nodeId, 'halal', 'bilingual');
    const second = store().nodes[0]!.data.elements[3];

    expect(second!.frame).not.toEqual(first!.frame);
    expect(overlapArea(second!.frame, first!.frame)).toBe(0);
  });

  it('keeps a clicked badge off the price and the name', () => {
    const nodeId = store().addLabel({
      name: 'Shelf tag',
      templateId: null,
      size: { widthMm: 60, heightMm: 30, sizeId: null },
      productId: null,
      background: { fill: '#ffffff' },
      elements: [
        {
          id: 'name',
          type: 'text',
          name: 'name',
          frame: { xMm: 2.4, yMm: 3.6, wMm: 55.2, hMm: 9 },
          content: '{name}',
          style: DEFAULT_TEXT_STYLE,
        },
        {
          id: 'price',
          type: 'price',
          name: 'price',
          frame: { xMm: 21.6, yMm: 12.6, wMm: 36, hMm: 12.6 },
          field: 'price',
          style: DEFAULT_PRICE_STYLE,
        },
      ],
    });

    insertBadge(nodeId, 'sale', 'en');
    const elements = store().nodes[0]!.data.elements;
    const seal = elements[2];

    expect(overlapArea(seal!.frame, elements[0]!.frame)).toBe(0);
    expect(overlapArea(seal!.frame, elements[1]!.frame)).toBeLessThan(20);
  });

  it('centres a dropped badge on the drop point', () => {
    const nodeId = addDesign(100, 80);
    insertBadge(nodeId, 'vegan', 'en', { xMm: 30, yMm: 40 });
    const [seal] = store().nodes[0]!.data.elements;
    expect(seal!.frame.xMm + seal!.frame.wMm / 2).toBeCloseTo(30, 6);
    expect(seal!.frame.yMm + seal!.frame.hMm / 2).toBeCloseTo(40, 6);
  });

  it('colours the badge from a customised brand kit only', () => {
    const nodeId = addDesign();
    insertBadge(nodeId, 'organic', 'en');
    const stock = store().nodes[0]!.data.elements[0] as ShapeElement;
    expect(stock.fill).toBe('#4d7c0f');

    store().setSettings({
      brandColors: {
        primary: '#224466',
        secondary: '#101010',
        accent: '#ff7700',
      },
    });
    insertBadge(nodeId, 'organic', 'ar');
    const branded = store().nodes[0]!.data.elements[2] as ShapeElement;
    const wording = store().nodes[0]!.data.elements[3] as TextElement;
    expect(branded.fill).toBe('#224466');
    expect(wording.style).toMatchObject({ fontToken: 'cairo', rtl: true });
  });

  it('does nothing without a design', () => {
    const depth = store().past.length;
    expect(insertBadge(null, 'sale', 'en')).toBeNull();
    expect(insertBadge('missing', 'sale', 'en')).toBeNull();
    expect(store().past).toHaveLength(depth);
  });
});

describe('insertAdBlock', () => {
  it('adds, selects and edits the block as one undoable step', () => {
    const nodeId = addDesign();
    const depth = store().past.length;

    const node = insertAdBlock(nodeId, 'cta-ribbon', 'en');

    expect(node?.id).toBe(nodeId);
    const elements = store().nodes[0]!.data.elements;
    expect(elements.map((element) => element.type)).toEqual(['shape', 'text']);
    expect(store().selectedElementIds).toEqual(elements.map((element) => element.id));
    expect(store().editingLabelId).toBe(nodeId);
    expect(store().past).toHaveLength(depth + 1);
    store().undo();
    expect(store().nodes[0]!.data.elements).toHaveLength(0);
  });

  it('colours the block from a customised brand kit, in the chosen wording', () => {
    const nodeId = addDesign();
    insertAdBlock(nodeId, 'cta-ribbon', 'en');
    const stock = store().nodes[0]!.data.elements[0] as ShapeElement;
    expect(stock.fill).toBe('#2563eb');

    store().setSettings({
      brandColors: {
        primary: '#224466',
        secondary: '#101010',
        accent: '#ff7700',
      },
    });
    insertAdBlock(nodeId, 'cta-ribbon', 'bilingual');
    const [ribbon, arabic, english] = store().nodes[0]!.data.elements.slice(2) as [
      ShapeElement,
      TextElement,
      TextElement,
    ];
    expect(ribbon.fill).toBe('#224466');
    expect(arabic.style).toMatchObject({ fontToken: 'cairo', rtl: true });
    expect(arabic.content).toBe('تسوق العرض');
    expect(english.content).toBe('SHOP THE OFFER');
  });

  it('keeps a clicked block clear of the one added before it', () => {
    const nodeId = addDesign(100, 120);
    insertAdBlock(nodeId, 'discount-badge', 'en');
    const [first] = store().nodes[0]!.data.elements;
    insertAdBlock(nodeId, 'discount-badge', 'en');
    const second = store().nodes[0]!.data.elements[2];
    expect(overlapArea(second!.frame, first!.frame)).toBe(0);
  });

  it("reads the design's backdrop and product photo when it places a block", () => {
    const nodeId = store().addLabel({
      name: 'Night flyer',
      templateId: null,
      size: { widthMm: 100, heightMm: 140, sizeId: null },
      productId: null,
      background: { fill: '#111111' },
      elements: [
        {
          id: 'slot',
          type: 'image',
          name: 'Product photo',
          frame: { xMm: 10, yMm: 10, wMm: 80, hMm: 120 },
          src: '',
          fit: 'cover',
        },
      ],
    });
    insertAdBlock(nodeId, 'headline', 'en');
    const [, headline] = store().nodes[0]!.data.elements as [unknown, TextElement];
    // On dark paper, in the free photo slot, in a light ink.
    expect(headline.style.color).toBe('#ffffff');
    const slot = store().nodes[0]!.data.elements[0];
    expect(overlapArea(headline.frame, slot!.frame)).toBeGreaterThan(0);

    store().undo();
    const productId = store().addProduct({
      name: 'Dates',
      price: 1000,
      imageSrc: 'data:image/png;base64,AAAA',
    });
    store().updateLabel(nodeId, { productId });
    insertAdBlock(nodeId, 'headline', 'en');
    const [, shown] = store().nodes[0]!.data.elements;
    // The slot now shows the product's photo, so the block keeps off it.
    expect(overlapArea(shown!.frame, slot!.frame)).toBeLessThan(
      overlapArea(headline.frame, slot!.frame),
    );
  });

  it('centres a dropped block on the drop point', () => {
    const nodeId = addDesign(100, 80);
    insertAdBlock(nodeId, 'price-lockup', 'ar', { xMm: 40, yMm: 30 });
    const [panel] = store().nodes[0]!.data.elements;
    expect(panel!.frame.xMm + panel!.frame.wMm / 2).toBeCloseTo(40, 6);
    expect(panel!.frame.yMm + panel!.frame.hMm / 2).toBeCloseTo(30, 6);
  });

  it('does nothing without a design', () => {
    const depth = store().past.length;
    expect(insertAdBlock(null, 'headline', 'en')).toBeNull();
    expect(insertAdBlock('missing', 'headline', 'en')).toBeNull();
    expect(store().past).toHaveLength(depth);
  });
});

describe('subscribeCreateInserts', () => {
  it('tells the panel about clicked and dropped inserts alike', () => {
    const nodeId = addDesign();
    const heard: CreateInsert[] = [];
    const stop = subscribeCreateInserts((insert) => heard.push(insert));

    insertAdBlock(nodeId, 'price-lockup', 'en');
    insertAdBlock(nodeId, 'headline', 'ar', { xMm: 30, yMm: 15 });
    insertBadge(nodeId, 'halal', 'en', { xMm: 10, yMm: 10 });
    insertAdBlock('missing', 'headline', 'en');
    stop();
    insertBadge(nodeId, 'sale', 'en');

    expect(heard).toEqual([
      {
        kind: 'block',
        id: 'price-lockup',
        message: 'Price lockup added to Shelf tag.',
      },
      {
        kind: 'block',
        id: 'headline',
        message: 'Campaign headline added to Shelf tag.',
      },
      {
        kind: 'badge',
        id: 'halal',
        message: 'Halal badge added to Shelf tag.',
      },
    ]);
  });
});

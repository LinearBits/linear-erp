import { describe, expect, it } from 'vitest';
import type {
  ImageElement,
  LabelElement,
  LineElement,
  PriceElement,
  ShapeElement,
  TextElement,
} from '../types';
import { refitBackground, refitElements, stockExtras } from './refit';

const SMALL = { widthMm: 60, heightMm: 30 };
const DOUBLE = { widthMm: 120, heightMm: 60 };

function textElement(overrides: Partial<TextElement> = {}): TextElement {
  return {
    id: 't1',
    type: 'text',
    frame: { xMm: 4, yMm: 3, wMm: 30, hMm: 10 },
    content: '{name}',
    style: {
      fontToken: 'inter',
      sizePt: 12,
      weight: 700,
      color: '#111111',
      align: 'left',
      valign: 'top',
      lineHeight: 1.2,
    },
    ...overrides,
  };
}

function priceElement(overrides: Partial<PriceElement> = {}): PriceElement {
  return {
    id: 'p1',
    type: 'price',
    frame: { xMm: 30, yMm: 12, wMm: 26, hMm: 14 },
    field: 'price',
    style: {
      fontToken: 'archivo',
      sizePt: 24,
      weight: 700,
      color: '#0b1f3a',
      align: 'right',
      valign: 'middle',
      lineHeight: 1,
      currencyDisplay: 'symbol',
      currencyPosition: 'before',
      centsStyle: 'superscript',
      centsScale: 0.6,
    },
    ...overrides,
  };
}

describe('refitElements', () => {
  it('scales geometry and type by the same factor when the aspect holds', () => {
    const [text, price] = refitElements([textElement(), priceElement()], SMALL, DOUBLE) as [
      TextElement,
      PriceElement,
    ];

    expect(text.frame).toEqual({ xMm: 8, yMm: 6, wMm: 60, hMm: 20 });
    expect(text.style.sizePt).toBe(24);
    expect(price.frame).toEqual({ xMm: 60, yMm: 24, wMm: 52, hMm: 28 });
    expect(price.style.sizePt).toBe(48);
  });

  it('never distorts type when the label is squashed', () => {
    const [text] = refitElements([textElement()], SMALL, {
      widthMm: 60,
      heightMm: 120,
    }) as [TextElement];

    expect(text.frame).toEqual({ xMm: 4, yMm: 12, wMm: 30, hMm: 40 });
    expect(text.style.sizePt).toBe(24);
  });

  it('scales type by the geometric mean on a wide stretch', () => {
    const [text] = refitElements([textElement()], SMALL, {
      widthMm: 180,
      heightMm: 45,
    }) as [TextElement];

    expect(text.frame).toEqual({ xMm: 12, yMm: 4.5, wMm: 90, hMm: 15 });
    expect(text.style.sizePt).toBe(25.5);
  });

  it('restores type and geometry when a resize is reversed', () => {
    const NARROW = { widthMm: 30, heightMm: 30 };
    let cycled: LabelElement[] = [textElement(), priceElement()];
    for (let i = 0; i < 3; i += 1) {
      cycled = refitElements(cycled, SMALL, NARROW);
      cycled = refitElements(cycled, NARROW, SMALL);
    }

    const [text, price] = cycled as [TextElement, PriceElement];
    expect(text.style.sizePt).toBe(12);
    expect(text.frame).toEqual({ xMm: 4, yMm: 3, wMm: 30, hMm: 10 });
    expect(price.style.sizePt).toBe(24);
    expect(price.frame).toEqual({ xMm: 30, yMm: 12, wMm: 26, hMm: 14 });
  });

  it('reverses strokes, shadows, radii and background trim as well', () => {
    const TALL = { widthMm: 60, heightMm: 90 };
    const source = textElement({
      style: {
        ...textElement().style,
        stroke: { color: '#ffffff', widthMm: 0.5 },
        shadow: { dxMm: 0.4, dyMm: 0.6, blurMm: 1.2, color: '#00000055' },
      },
      background: { fill: '#ffd400', radiusMm: 2, paddingMm: 1.5 },
    });

    const [text] = refitElements(refitElements([source], SMALL, TALL), TALL, SMALL) as [
      TextElement,
    ];

    expect(text.style.sizePt).toBe(12);
    expect(text.style.stroke).toEqual({ color: '#ffffff', widthMm: 0.5 });
    expect(text.style.shadow).toEqual({
      dxMm: 0.4,
      dyMm: 0.6,
      blurMm: 1.2,
      color: '#00000055',
    });
    expect(text.background).toEqual({
      fill: '#ffd400',
      radiusMm: 2,
      paddingMm: 1.5,
    });
  });

  it('scales text stroke, shadow and background trim uniformly', () => {
    const source = textElement({
      style: {
        ...textElement().style,
        stroke: { color: '#ffffff', widthMm: 0.5 },
        shadow: { dxMm: 0.4, dyMm: 0.6, blurMm: 1.2, color: '#00000055' },
      },
      background: { fill: '#ffd400', radiusMm: 2, paddingMm: 1.5 },
    });

    const [text] = refitElements([source], SMALL, DOUBLE) as [TextElement];

    expect(text.style.stroke).toEqual({ color: '#ffffff', widthMm: 1 });
    expect(text.style.shadow).toEqual({
      dxMm: 0.8,
      dyMm: 1.2,
      blurMm: 2.4,
      color: '#00000055',
    });
    expect(text.background).toEqual({
      fill: '#ffd400',
      radiusMm: 4,
      paddingMm: 3,
    });
  });

  it('scales shape radius and strokes, line strokes and image radius', () => {
    const shape: ShapeElement = {
      id: 's1',
      type: 'shape',
      frame: { xMm: 2, yMm: 2, wMm: 20, hMm: 8 },
      shape: 'rect',
      fill: '#e11d48',
      radiusMm: 3,
      stroke: { color: '#111111', widthMm: 0.4, dash: 'dashed' },
      shadow: { dxMm: 0.5, dyMm: 0.5, blurMm: 1, color: '#0003' },
    };
    const line: LineElement = {
      id: 'l1',
      type: 'line',
      frame: { xMm: 0, yMm: 20, wMm: 60, hMm: 0.4 },
      stroke: { color: '#999999', widthMm: 0.25 },
      orientation: 'horizontal',
    };
    const image: ImageElement = {
      id: 'i1',
      type: 'image',
      frame: { xMm: 40, yMm: 2, wMm: 16, hMm: 16 },
      src: 'data:image/png;base64,AAAA',
      fit: 'contain',
      radiusMm: 1.5,
    };

    const [nextShape, nextLine, nextImage] = refitElements([shape, line, image], SMALL, DOUBLE) as [
      ShapeElement,
      LineElement,
      ImageElement,
    ];

    expect(nextShape.radiusMm).toBe(6);
    expect(nextShape.stroke).toEqual({
      color: '#111111',
      widthMm: 0.8,
      dash: 'dashed',
    });
    expect(nextShape.shadow?.blurMm).toBe(2);
    expect(nextLine.stroke.widthMm).toBe(0.5);
    expect(nextImage.radiusMm).toBe(3);
  });

  it('preserves rotation, lock, hidden and identity', () => {
    const source = textElement({
      id: 'keep-me',
      name: 'Headline',
      locked: true,
      hidden: true,
      opacity: 0.4,
      frame: { xMm: 4, yMm: 3, wMm: 30, hMm: 10, rotationDeg: 12 },
    });

    const [text] = refitElements([source], SMALL, DOUBLE) as [TextElement];

    expect(text.id).toBe('keep-me');
    expect(text.name).toBe('Headline');
    expect(text.locked).toBe(true);
    expect(text.hidden).toBe(true);
    expect(text.opacity).toBe(0.4);
    expect(text.frame.rotationDeg).toBe(12);
  });

  it('scales a tilted box without shearing it, about its own centre', () => {
    const tilted = textElement({
      frame: { xMm: 10, yMm: 5, wMm: 20, hMm: 10, rotationDeg: -8 },
    });

    const [text] = refitElements([tilted], SMALL, {
      widthMm: 210,
      heightMm: 26,
    }) as [TextElement];

    const su = Math.sqrt(3.5 * (26 / 30));
    expect(text.frame.wMm / text.frame.hMm).toBeCloseTo(2, 2);
    expect(text.frame.wMm).toBeCloseTo(20 * su, 2);
    expect(text.frame.xMm + text.frame.wMm / 2).toBeCloseTo(20 * 3.5, 1);
    expect(text.frame.yMm + text.frame.hMm / 2).toBeCloseTo(10 * (26 / 30), 1);
    expect(text.frame.rotationDeg).toBe(-8);
  });

  it('still stretches boxes turned by a half turn along each axis', () => {
    const [text] = refitElements(
      [
        textElement({
          frame: { xMm: 4, yMm: 3, wMm: 30, hMm: 10, rotationDeg: 180 },
        }),
      ],
      SMALL,
      { widthMm: 60, heightMm: 120 },
    ) as [TextElement];

    expect(text.frame).toEqual({
      xMm: 4,
      yMm: 12,
      wMm: 30,
      hMm: 40,
      rotationDeg: 180,
    });
  });

  it('rounds millimetres to 0.01 and points to 0.1', () => {
    const source = textElement({
      frame: { xMm: 1, yMm: 1, wMm: 7, hMm: 7 },
      style: { ...textElement().style, sizePt: 10 },
    });

    const [text] = refitElements([source], SMALL, {
      widthMm: 61,
      heightMm: 31,
    }) as [TextElement];

    expect(text.frame.xMm).toBe(1.02);
    expect(text.frame.wMm).toBe(7.12);
    expect(text.style.sizePt).toBe(10.2);
  });

  it('returns an empty list unchanged', () => {
    expect(refitElements([], SMALL, DOUBLE)).toEqual([]);
  });

  it('copies elements untouched for a degenerate source size', () => {
    const source = textElement();
    const [text] = refitElements([source], { widthMm: 0, heightMm: 30 }, DOUBLE);

    expect(text).toEqual(source);
    expect(text).not.toBe(source);
  });

  it('does not mutate the input elements', () => {
    const source = textElement();
    refitElements([source], SMALL, DOUBLE);

    expect(source.frame).toEqual({ xMm: 4, yMm: 3, wMm: 30, hMm: 10 });
    expect(source.style.sizePt).toBe(12);
  });

  it('keeps type readable when the label collapses', () => {
    const [text] = refitElements([textElement()], SMALL, {
      widthMm: 0.05,
      heightMm: 0.05,
    }) as [TextElement];

    expect(text.style.sizePt).toBeGreaterThan(0);
  });
});

describe('refitBackground', () => {
  const framed = {
    fill: '#ffffff',
    borderColor: '#d92c2c',
    borderWidthMm: 0.6,
    radiusMm: 2,
  };

  it('scales the border and corners like element strokes and radii', () => {
    expect(refitBackground(framed, SMALL, DOUBLE)).toEqual({
      ...framed,
      borderWidthMm: 1.2,
      radiusMm: 4,
    });
    expect(refitBackground(framed, SMALL, { widthMm: 180, heightMm: 45 })).toMatchObject({
      borderWidthMm: 1.27,
      radiusMm: 4.24,
    });
  });

  it('restores the frame when a resize is reversed', () => {
    const TALL = { widthMm: 60, heightMm: 90 };
    expect(refitBackground(refitBackground(framed, SMALL, TALL), TALL, SMALL)).toEqual(framed);
  });

  it('leaves unset trim unset and never mutates the source', () => {
    const plain = { fill: '#fff8f0' };
    const next = refitBackground(plain, SMALL, DOUBLE);
    expect(next).toEqual(plain);
    expect(next).not.toHaveProperty('borderWidthMm');
    expect(next).not.toBe(plain);
    refitBackground(framed, SMALL, DOUBLE);
    expect(framed.borderWidthMm).toBe(0.6);
  });

  it('copies the background untouched for a degenerate or unchanged size', () => {
    expect(refitBackground(framed, { widthMm: 0, heightMm: 30 }, DOUBLE)).toEqual(framed);
    expect(refitBackground(framed, SMALL, SMALL)).toEqual(framed);
  });
});

describe('stockExtras', () => {
  const hole = { diameterMm: 4, offsetMm: 6, align: 'center' as const };

  it('drops a punch hole and fold line the catalog stock does not have', () => {
    expect(stockExtras('shelf-60x30', { punchHole: hole, foldLine: true })).toEqual({
      punchHole: undefined,
      foldLine: undefined,
    });
  });

  it("keeps the design's own hole on punched stock and its fold on folding stock", () => {
    expect(stockExtras('hangtag-50x90', { punchHole: hole })).toEqual({
      punchHole: hole,
      foldLine: undefined,
    });
    expect(stockExtras('jewelry-45x10', { foldLine: true })).toEqual({
      punchHole: undefined,
      foldLine: true,
    });
  });

  it('never adds a hole or fold the design did not have', () => {
    expect(stockExtras('hangtag-50x90', {})).toEqual({
      punchHole: undefined,
      foldLine: undefined,
    });
  });

  it('keeps both on a custom size or an unknown stock id', () => {
    for (const sizeId of [null, 'retired-stock']) {
      expect(stockExtras(sizeId, { punchHole: hole, foldLine: true })).toEqual({
        punchHole: hole,
        foldLine: true,
      });
    }
  });
});

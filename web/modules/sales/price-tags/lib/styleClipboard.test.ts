import { beforeEach, describe, expect, expectTypeOf, it } from 'vitest';
import type {
  BarcodeElement,
  ImageElement,
  LineElement,
  PriceElement,
  PriceStyle,
  QrElement,
  ShapeElement,
  TextElement,
} from '../types';
import {
  PRICE_PAIR_KEYS,
  TYPOGRAPHY_KEYS,
  applyStyleClip,
  clearStyleClipboard,
  copyStyleToClipboard,
  extractStyle,
  styleOnClipboard,
} from './styleClipboard';

const frame = { xMm: 4, yMm: 5, wMm: 30, hMm: 10, rotationDeg: 12 };

function text(overrides: Partial<TextElement> = {}): TextElement {
  return {
    id: 'text-1',
    type: 'text',
    name: 'Headline',
    frame,
    content: '{name}',
    style: {
      fontToken: 'inter',
      sizePt: 12,
      weight: 400,
      color: '#111111',
      align: 'left',
      valign: 'top',
      lineHeight: 1.2,
    },
    ...overrides,
  };
}

function price(overrides: Partial<PriceElement> = {}): PriceElement {
  return {
    id: 'price-1',
    type: 'price',
    name: 'Price',
    field: 'oldPrice',
    frame: { ...frame, xMm: 20 },
    style: {
      fontToken: 'archivo',
      sizePt: 36,
      weight: 700,
      color: '#e11d48',
      align: 'center',
      valign: 'middle',
      lineHeight: 1,
      uppercase: true,
      letterSpacing: -20,
      italic: true,
      strikethrough: true,
      underline: true,
      rtl: true,
      autoFit: true,
      stroke: { color: '#ffffff', widthMm: 0.6 },
      shadow: { dxMm: 0.5, dyMm: 0.5, blurMm: 1, color: '#00000066' },
      currencyDisplay: 'code',
      currencyPosition: 'after',
      centsStyle: 'superscript',
      centsScale: 0.5,
      hideZeroCents: true,
      arabicNumerals: true,
    },
    background: { fill: '#fde047', radiusMm: 2, paddingMm: 1 },
    opacity: 0.8,
    ...overrides,
  };
}

function shape(overrides: Partial<ShapeElement> = {}): ShapeElement {
  return {
    id: 'shape-1',
    type: 'shape',
    frame,
    shape: 'starburst',
    fill: '#e11d48',
    points: 16,
    ...overrides,
  };
}

function line(overrides: Partial<LineElement> = {}): LineElement {
  return {
    id: 'line-1',
    type: 'line',
    frame,
    orientation: 'vertical',
    stroke: { color: '#0b57d0', widthMm: 0.8, dash: 'dashed' },
    ...overrides,
  };
}

function image(overrides: Partial<ImageElement> = {}): ImageElement {
  return {
    id: 'image-1',
    type: 'image',
    frame,
    src: 'data:image/png;base64,AAAA',
    fit: 'cover',
    ...overrides,
  };
}

const barcode: BarcodeElement = {
  id: 'barcode-1',
  type: 'barcode',
  frame,
  symbology: 'EAN13',
  source: 'barcode',
  showText: true,
  color: '#000000',
  background: '#ffffff',
  quietZone: true,
};

const qr: QrElement = {
  id: 'qr-1',
  type: 'qrcode',
  frame,
  source: 'literal',
  literal: 'https://example.com',
  ecLevel: 'M',
  color: '#000000',
  background: '#ffffff',
  margin: 1,
};

beforeEach(() => clearStyleClipboard());

describe('style keys', () => {
  it('sorts every price style field into typography or price-only', () => {
    type Sorted = (typeof TYPOGRAPHY_KEYS)[number] | (typeof PRICE_PAIR_KEYS)[number];
    expectTypeOf<Exclude<keyof PriceStyle, Sorted>>().toEqualTypeOf<never>();
    expect(
      TYPOGRAPHY_KEYS.filter((key) => (PRICE_PAIR_KEYS as readonly string[]).includes(key)),
    ).toEqual([]);
  });
});

describe('text and price styles', () => {
  it("pastes a price's typography and box onto text without price fields", () => {
    const source = price();
    const target = text({ style: { ...text().style, rtl: false } });
    const pasted = applyStyleClip(extractStyle(source), target);

    expect(pasted.style).toEqual({
      fontToken: 'archivo',
      sizePt: 36,
      weight: 700,
      color: '#e11d48',
      align: 'center',
      valign: 'middle',
      lineHeight: 1,
      uppercase: true,
      letterSpacing: -20,
      italic: true,
      strikethrough: true,
      underline: true,
      autoFit: true,
      stroke: { color: '#ffffff', widthMm: 0.6 },
      shadow: { dxMm: 0.5, dyMm: 0.5, blurMm: 1, color: '#00000066' },
      rtl: false,
    });
    expect(pasted.background).toEqual(source.background);
    expect(pasted.opacity).toBe(0.8);
    expect(pasted.content).toBe('{name}');
    expect(pasted.frame).toBe(target.frame);
    expect(pasted.id).toBe('text-1');
    expect(pasted.name).toBe('Headline');
  });

  it("keeps a price's own formatting when text typography is pasted", () => {
    const source = text();
    const target = price();
    const pasted = applyStyleClip(extractStyle(source), target);

    expect(pasted.style).toEqual({
      fontToken: 'inter',
      sizePt: 12,
      weight: 400,
      color: '#111111',
      align: 'left',
      valign: 'top',
      lineHeight: 1.2,
      rtl: true,
      currencyDisplay: 'code',
      currencyPosition: 'after',
      centsStyle: 'superscript',
      centsScale: 0.5,
      hideZeroCents: true,
      arabicNumerals: true,
    });
    expect(pasted.background).toBeUndefined();
    expect('background' in pasted).toBe(false);
    expect('opacity' in pasted).toBe(false);
    expect(pasted.field).toBe('oldPrice');
    expect(pasted.frame).toBe(target.frame);
  });

  it('pastes the whole price style between prices but never the field', () => {
    const source = price();
    const target = price({
      id: 'price-2',
      field: 'price',
      style: {
        ...text().style,
        currencyDisplay: 'symbol',
        currencyPosition: 'before',
        centsStyle: 'inline',
        centsScale: 1,
      },
      background: undefined,
      opacity: undefined,
    });
    const pasted = applyStyleClip(extractStyle(source), target);

    expect(pasted.style).toEqual(source.style);
    expect(pasted.style.stroke).not.toBe(source.style.stroke);
    expect(pasted.background).toEqual(source.background);
    expect(pasted.field).toBe('price');
    expect(pasted.id).toBe('price-2');
  });

  it('takes no typography onto shapes, lines, images or codes', () => {
    const clip = extractStyle(price({ opacity: undefined }));
    for (const target of [shape(), line(), image(), barcode, qr]) {
      expect(applyStyleClip(clip, target)).toBe(target);
    }
  });
});

describe('shape, line and image styles', () => {
  it("pastes a shape's paint but keeps its outline kind, points and vertices", () => {
    const source = shape({
      shape: 'rect',
      fill: '#0b57d0',
      gradient: { from: '#0b57d0', to: '#7c3aed', angleDeg: 45 },
      stroke: { color: '#111418', widthMm: 0.5, dash: 'dotted' },
      shadow: { dxMm: 1, dyMm: 1, blurMm: 2, color: '#0000004d' },
      radiusMm: 3,
      opacity: 0.5,
    });
    const target = shape({
      shape: 'path',
      vertices: [
        { x: 0, y: 0 },
        { x: 1, y: 0 },
        { x: 0.5, y: 1 },
      ],
    });
    const pasted = applyStyleClip(extractStyle(source), target);

    expect(pasted).toEqual({
      ...target,
      fill: '#0b57d0',
      gradient: source.gradient,
      stroke: source.stroke,
      shadow: source.shadow,
      radiusMm: 3,
      opacity: 0.5,
    });
    expect(pasted.gradient).not.toBe(source.gradient);
  });

  it('clears paint a plain shape does not have', () => {
    const target = shape({
      gradient: { from: '#000', to: '#fff', angleDeg: 0 },
      stroke: { color: '#000', widthMm: 1 },
      shadow: { dxMm: 1, dyMm: 1, blurMm: 1, color: '#000' },
      radiusMm: 2,
      opacity: 0.3,
    });
    const pasted = applyStyleClip(extractStyle(shape({ fill: '#fff' })), target);

    expect(pasted).toEqual({
      id: 'shape-1',
      type: 'shape',
      frame,
      shape: 'starburst',
      fill: '#fff',
      points: 16,
    });
    for (const key of ['gradient', 'stroke', 'shadow', 'radiusMm', 'opacity'])
      expect(key in pasted).toBe(false);
  });

  it('shares strokes between lines and shapes', () => {
    const source = line();
    const toShape = applyStyleClip(extractStyle(source), shape());
    expect(toShape.stroke).toEqual(source.stroke);
    expect(toShape.fill).toBe('#e11d48');

    const outlined = shape({ stroke: { color: '#222', widthMm: 1.5 } });
    const toLine = applyStyleClip(extractStyle(outlined), line());
    expect(toLine.stroke).toEqual({ color: '#222', widthMm: 1.5 });
    expect(toLine.orientation).toBe('vertical');

    const unoutlined = line();
    expect(applyStyleClip(extractStyle(shape()), unoutlined)).toBe(unoutlined);
  });

  it('pastes line strokes onto lines', () => {
    const source = line({ opacity: 0.4 });
    const target = line({
      id: 'line-2',
      orientation: 'horizontal',
      stroke: { color: '#000', widthMm: 0.2 },
    });
    expect(applyStyleClip(extractStyle(source), target)).toEqual({
      ...target,
      stroke: source.stroke,
      opacity: 0.4,
    });
  });

  it('pastes image adjustments, flips included, and corner radius but keeps fit and source', () => {
    const source = image({
      src: 'data:image/png;base64,BBBB',
      fit: 'fill',
      radiusMm: 4,
      adjust: {
        brightness: 1.2,
        contrast: 0.9,
        saturation: 0,
        grayscale: 1,
        flipH: true,
      },
    });
    const target = image({ adjust: { ...neutral(), flipV: true } });
    const pasted = applyStyleClip(extractStyle(source), target);

    expect(pasted).toEqual({
      ...target,
      radiusMm: 4,
      adjust: {
        brightness: 1.2,
        contrast: 0.9,
        saturation: 0,
        grayscale: 1,
        flipH: true,
      },
    });
    pasted.adjust!.brightness = 0.5;
    expect(source.adjust?.brightness).toBe(1.2);
  });

  it('resets adjustments and flips when the source image has none', () => {
    const clip = extractStyle(image());
    expect(
      applyStyleClip(clip, image({ radiusMm: 2, adjust: { ...neutral(), brightness: 2 } })),
    ).toEqual(image());
    expect(
      'adjust' in
        applyStyleClip(clip, image({ adjust: { ...neutral(), contrast: 2, flipH: true } })),
    ).toBe(false);
  });

  it('shares corner radius between shapes and images', () => {
    expect(applyStyleClip(extractStyle(shape({ radiusMm: 5 })), image()).radiusMm).toBe(5);
    const toShape = applyStyleClip(extractStyle(image({ radiusMm: 1.5 })), shape());
    expect(toShape.radiusMm).toBe(1.5);
    expect(toShape.fill).toBe('#e11d48');
  });
});

describe('opacity and codes', () => {
  it('pastes only opacity from and to barcodes and QR codes', () => {
    const faded = { ...barcode, opacity: 0.5 };
    const clip = extractStyle(faded);
    expect(clip).toEqual({ sourceType: 'barcode', opacity: 0.5 });

    expect(applyStyleClip(clip, qr)).toEqual({ ...qr, opacity: 0.5 });
    expect(applyStyleClip(clip, text()).style).toEqual(text().style);
    expect(applyStyleClip(clip, text()).opacity).toBe(0.5);
    expect(applyStyleClip(extractStyle(price()), barcode)).toEqual({
      ...barcode,
      opacity: 0.8,
    });
  });

  it('returns the target itself when the paste changes nothing', () => {
    const source = price();
    expect(applyStyleClip(extractStyle(source), source)).toBe(source);
    const target = shape({ fill: '#e11d48' });
    expect(applyStyleClip(extractStyle(shape()), target)).toBe(target);
  });
});

describe('style clipboard', () => {
  it('holds a snapshot that later edits to the source do not reach', () => {
    expect(styleOnClipboard()).toBeNull();

    const source = price();
    copyStyleToClipboard(source);
    source.style.color = '#000000';
    source.style.stroke!.color = '#000000';
    source.background!.fill = '#000000';

    const clip = styleOnClipboard();
    expect(clip).not.toBeNull();
    expect(clip?.typography?.color).toBe('#e11d48');
    expect(clip?.typography?.stroke?.color).toBe('#ffffff');
    expect(clip?.textBox?.fill).toBe('#fde047');

    const pasted = applyStyleClip(clip!, text());
    pasted.style.stroke!.color = '#123456';
    expect(styleOnClipboard()?.typography?.stroke?.color).toBe('#ffffff');
  });

  it('replaces the clip on the next copy', () => {
    copyStyleToClipboard(price());
    copyStyleToClipboard(line());
    expect(styleOnClipboard()?.sourceType).toBe('line');
    expect(styleOnClipboard()?.typography).toBeUndefined();
  });

  it('does not mutate the target', () => {
    const target = text();
    const before = structuredClone(target);
    applyStyleClip(extractStyle(price()), target);
    expect(target).toEqual(before);
  });
});

function neutral() {
  return { brightness: 1, contrast: 1, saturation: 1, grayscale: 0 };
}

import { describe, expect, it } from 'vitest';
import type {
  LabelData,
  LabelElement,
  PriceElement,
  ProjectSettings,
  ResolvedLabel,
  ResolvedPrimitive,
  ShapeElement,
  TextElement,
} from './types';
import { getLabelSize } from '../catalog/sizes';
import { TEMPLATES } from '@linearbits/label-templates';
import { instantiateTemplate } from '../templates/instantiate';
import { DEFAULT_PRICE_STYLE, DEFAULT_TEXT_STYLE } from './elementFactory';
import { resolveLabel } from './labelRender';
import {
  mirrorAlign,
  mirrorElement,
  mirrorGradientAngle,
  mirrorLabelData,
  mirrorVertices,
  mirrorX,
} from './mirrorLayout';
import { approximateMeasurer } from './textMeasure';

const W = 80;

const settings: ProjectSettings = {
  currency: 'EGP',
  locale: 'en-EG',
  showUnitPrice: false,
  unitPriceBasis: 'kg',
  charmEnding: 'none',
};

const ARROW = [
  { x: 0, y: 0.2 },
  { x: 0.65, y: 0.2 },
  { x: 0.65, y: 0 },
  { x: 1, y: 0.5 },
  { x: 0.65, y: 1 },
  { x: 0.65, y: 0.8 },
  { x: 0, y: 0.8 },
];

function shape(
  id: string,
  kind: ShapeElement['shape'],
  extra: Partial<ShapeElement> = {},
): ShapeElement {
  return {
    id,
    type: 'shape',
    shape: kind,
    fill: '#d92c2c',
    frame: { xMm: 4.3, yMm: 12, wMm: 18.7, hMm: 10 },
    ...extra,
  };
}

const context = { product: null, settings };

function fixture(): LabelData {
  const elements: LabelElement[] = [
    {
      id: 'headline',
      type: 'text',
      content: 'Fresh {name}',
      frame: { xMm: 4.2, yMm: 3, wMm: 40.5, hMm: 8, rotationDeg: -6.5 },
      style: {
        ...DEFAULT_TEXT_STYLE,
        align: 'left',
        shadow: { dxMm: 0.6, dyMm: 0.4, blurMm: 0.2, color: '#000000' },
        stroke: { color: '#ffffff', widthMm: 0.3 },
      },
      background: { fill: '#ffd21e', radiusMm: 1, paddingMm: 0.5 },
    },
    {
      id: 'tagline',
      type: 'text',
      content: 'Weekly offer',
      frame: { xMm: 20, yMm: 12, wMm: 40, hMm: 5, rotationDeg: 0 },
      style: { ...DEFAULT_TEXT_STYLE, align: 'center' },
    },
    {
      id: 'price',
      type: 'price',
      field: 'price',
      frame: { xMm: 50, yMm: 20, wMm: 26.3, hMm: 14 },
      style: {
        ...DEFAULT_PRICE_STYLE,
        align: 'right',
        shadow: { dxMm: -0.3, dyMm: 0, blurMm: 0, color: '#16191d' },
      },
    },
    {
      id: 'barcode',
      type: 'barcode',
      symbology: 'EAN13',
      source: 'literal',
      literal: '5901234123457',
      showText: true,
      color: '#000000',
      background: '#ffffff',
      quietZone: true,
      frame: { xMm: 3, yMm: 38, wMm: 30.25, hMm: 10 },
    },
    {
      id: 'qr',
      type: 'qrcode',
      source: 'literal',
      literal: 'https://example.com/offer',
      ecLevel: 'M',
      color: '#000000',
      background: '#ffffff',
      margin: 1,
      frame: { xMm: 66, yMm: 36, wMm: 12, hMm: 12, rotationDeg: 90 },
    },
    {
      id: 'photo',
      type: 'image',
      src: 'data:image/png;base64,iVBORw0KGgo=',
      fit: 'cover',
      radiusMm: 2,
      adjust: {
        brightness: 1.1,
        contrast: 1,
        saturation: 1,
        grayscale: 0,
        flipH: true,
      },
      frame: { xMm: 2.5, yMm: 20, wMm: 22.4, hMm: 16 },
    },
    shape('panel', 'rect', {
      radiusMm: 1.5,
      gradient: { from: '#ffffff', to: '#0b57d0', angleDeg: 30 },
      stroke: { color: '#16191d', widthMm: 0.4, dash: 'dashed' },
    }),
    shape('badge', 'ellipse', { frame: { xMm: 60, yMm: 2, wMm: 16, hMm: 12 } }),
    shape('burst', 'starburst', {
      points: 12,
      frame: { xMm: 55.1, yMm: 1, wMm: 20, hMm: 20, rotationDeg: 12 },
    }),
    shape('ribbon', 'ribbon', { frame: { xMm: 0, yMm: 30, wMm: 35, hMm: 6 } }),
    shape('wedge', 'triangle', {
      frame: { xMm: 70.9, yMm: 40, wMm: 9.1, hMm: 8 },
    }),
    shape('arrow', 'path', {
      vertices: ARROW.map((vertex) => ({ ...vertex })),
      shadow: { dxMm: 1.2, dyMm: 0.8, blurMm: 0.5, color: '#00000055' },
      frame: { xMm: 30.7, yMm: 26, wMm: 14.2, hMm: 7 },
    }),
    {
      id: 'rule',
      type: 'line',
      orientation: 'horizontal',
      stroke: { color: '#16191d', widthMm: 0.35 },
      frame: { xMm: 4, yMm: 18, wMm: 50.8, hMm: 1 },
    },
    {
      id: 'divider',
      type: 'line',
      orientation: 'vertical',
      stroke: { color: '#16191d', widthMm: 0.35, dash: 'dotted' },
      frame: { xMm: 47.3, yMm: 20, wMm: 1, hMm: 24 },
      locked: true,
      hidden: true,
      opacity: 0.5,
    },
  ];
  return {
    name: 'Mirror fixture',
    templateId: null,
    size: { widthMm: W, heightMm: 50, sizeId: null },
    productId: null,
    background: {
      fill: '#ffffff',
      gradient: { from: '#ffffff', to: '#d92c2c', angleDeg: 0 },
      borderColor: '#16191d',
      borderWidthMm: 0.5,
      radiusMm: 2,
    },
    elements,
    punchHole: { diameterMm: 5, offsetMm: 6, align: 'left' },
    foldLine: true,
  };
}

function byId<T extends LabelElement>(data: LabelData, id: string): T {
  const element = data.elements.find((entry) => entry.id === id);
  if (!element) throw new Error(`missing ${id}`);
  return element as T;
}

function render(data: LabelData): ResolvedLabel {
  return resolveLabel(data, null, {
    settings,
    measurer: approximateMeasurer,
    preview: true,
  });
}

function primitiveOf(label: ResolvedLabel, id: string): ResolvedPrimitive {
  const primitive = label.primitives.find((entry) => entry.elementId === id);
  if (!primitive) throw new Error(`missing primitive ${id}`);
  return primitive;
}

function sortedPoints(points: Array<{ xMm: number; yMm: number }>) {
  return points
    .map((point) => [Math.round(point.xMm * 1e6) / 1e6, Math.round(point.yMm * 1e6) / 1e6])
    .sort((a, b) => a[0]! - b[0]! || a[1]! - b[1]!);
}

/** Every numeric leaf of b within tolerance of the same leaf of a. */
function expectClose(a: unknown, b: unknown, path = '$'): void {
  if (typeof a === 'number' && typeof b === 'number') {
    if (Math.abs(a - b) > 1e-9) {
      throw new Error(`${path}: ${a} vs ${b}`);
    }
    return;
  }
  if (a && b && typeof a === 'object' && typeof b === 'object') {
    const keys = new Set([...Object.keys(a), ...Object.keys(b)]);
    for (const key of keys) {
      expectClose(
        (a as Record<string, unknown>)[key],
        (b as Record<string, unknown>)[key],
        `${path}.${key}`,
      );
    }
    return;
  }
  expect(b, path).toEqual(a);
}

/** Small deterministic generator so the property tests never flake. */
function sequence(seed: number): () => number {
  let state = seed;
  return () => {
    state = (state * 1664525 + 1013904223) % 4294967296;
    return state / 4294967296;
  };
}

describe('mirrorLabelData', () => {
  it('moves every element to the opposite side and keeps its size', () => {
    const source = fixture();
    const mirrored = mirrorLabelData(source, context);

    expect(mirrored.elements.map((element) => element.id)).toEqual(
      source.elements.map((element) => element.id),
    );
    source.elements.forEach((element, index) => {
      const next = mirrored.elements[index];
      expect(next!.type).toBe(element.type);
      expect(next!.frame.xMm).toBeCloseTo(W - element.frame.xMm - element.frame.wMm, 9);
      expect(next!.frame.yMm).toBe(element.frame.yMm);
      expect(next!.frame.wMm).toBe(element.frame.wMm);
      expect(next!.frame.hMm).toBe(element.frame.hMm);
    });
    expect(byId(mirrored, 'ribbon').frame.xMm).toBe(45);
    expect(byId(mirrored, 'wedge').frame.xMm).toBe(0);
    expect(byId(mirrored, 'photo').frame.xMm).toBe(55.1);
  });

  it('negates rotations and never invents one', () => {
    const mirrored = mirrorLabelData(fixture(), context);

    expect(byId(mirrored, 'headline').frame.rotationDeg).toBe(6.5);
    expect(byId(mirrored, 'burst').frame.rotationDeg).toBe(-12);
    expect(byId(mirrored, 'qr').frame.rotationDeg).toBe(-90);
    expect(Object.is(byId(mirrored, 'tagline').frame.rotationDeg, 0)).toBe(true);
    expect('rotationDeg' in byId(mirrored, 'price').frame).toBe(false);
  });

  it('swaps left and right alignment on text and prices, keeping centered copy', () => {
    const mirrored = mirrorLabelData(fixture(), context);

    expect(byId<TextElement>(mirrored, 'headline').style.align).toBe('right');
    expect(byId<TextElement>(mirrored, 'tagline').style.align).toBe('center');
    expect(byId<PriceElement>(mirrored, 'price').style.align).toBe('left');
    expect(mirrorAlign('center')).toBe('center');
  });

  it('flips drop shadows but keeps strokes, backgrounds and copy', () => {
    const source = fixture();
    const mirrored = mirrorLabelData(source, context);
    const headline = byId<TextElement>(mirrored, 'headline');

    expect(headline.style.shadow).toEqual({
      dxMm: -0.6,
      dyMm: 0.4,
      blurMm: 0.2,
      color: '#000000',
    });
    expect(byId<PriceElement>(mirrored, 'price').style.shadow?.dxMm).toBe(0.3);
    expect(byId<ShapeElement>(mirrored, 'arrow').shadow?.dxMm).toBe(-1.2);
    expect(headline.style.stroke).toEqual({ color: '#ffffff', widthMm: 0.3 });
    expect(headline.background).toEqual(byId<TextElement>(source, 'headline').background);
    expect(headline.content).toBe('Fresh {name}');
    expect(headline.style.rtl).toBeUndefined();
  });

  it('mirrors path vertices inside the frame and reverses them to keep the winding', () => {
    const mirrored = mirrorLabelData(fixture(), context);

    expect(byId<ShapeElement>(mirrored, 'arrow').vertices).toEqual([
      { x: 1, y: 0.8 },
      { x: 0.35, y: 0.8 },
      { x: 0.35, y: 1 },
      { x: 0, y: 0.5 },
      { x: 0.35, y: 0 },
      { x: 0.35, y: 0.2 },
      { x: 1, y: 0.2 },
    ]);
    expect(mirrorVertices([{ x: 0.25, y: 0 }, null, { x: Number.NaN, y: 1 }])).toEqual([
      { x: Number.NaN, y: 1 },
      null,
      { x: 0.75, y: 0 },
    ]);
  });

  it('mirrors gradient angles on shapes and the background', () => {
    const mirrored = mirrorLabelData(fixture(), context);

    expect(byId<ShapeElement>(mirrored, 'panel').gradient?.angleDeg).toBe(150);
    expect(mirrored.background.gradient?.angleDeg).toBe(180);
    expect(mirrored.background.borderColor).toBe('#16191d');
    expect([0, 45, 90, 135, 180, 200, 270, 315, 359].map(mirrorGradientAngle)).toEqual([
      180, 135, 90, 45, 0, 340, 270, 225, 181,
    ]);
    expect(mirrorGradientAngle(360)).toBe(180);
  });

  it('moves photos, barcodes and QR codes without flipping them', () => {
    const source = fixture();
    const mirrored = mirrorLabelData(source, context);

    for (const id of ['photo', 'barcode', 'qr']) {
      const { frame: before, ...restBefore } = byId(source, id);
      const { frame: after, ...restAfter } = byId(mirrored, id);
      expect(restAfter).toEqual(restBefore);
      expect(after.xMm).not.toBe(before.xMm);
    }

    const original = render(source);
    const flipped = render(mirrored);
    for (const id of ['barcode', 'qr']) {
      const a = primitiveOf(original, id);
      const b = primitiveOf(flipped, id);
      if (a.kind !== 'modules' || b.kind !== 'modules') throw new Error(id);
      expect(a.rects.length).toBeGreaterThan(10);
      const shift = b.frame.xMm - a.frame.xMm;
      b.rects.forEach((rect, index) => {
        expect(rect.xMm).toBeCloseTo(a.rects[index]!.xMm + shift, 9);
        expect(rect.wMm).toBeCloseTo(a.rects[index]!.wMm, 9);
      });
      expect(b.caption).toEqual(a.caption);
    }
    const photo = primitiveOf(flipped, 'photo');
    expect(photo.kind === 'image' && photo.adjust?.flipH).toBe(true);
  });

  it('swaps the punch hole side and keeps a centered hole and the fold line', () => {
    const mirrored = mirrorLabelData(fixture(), context);
    expect(mirrored.punchHole).toEqual({
      diameterMm: 5,
      offsetMm: 6,
      align: 'right',
    });
    expect(mirrorLabelData(mirrored, context).punchHole?.align).toBe('left');

    const centred = mirrorLabelData(
      {
        ...fixture(),
        punchHole: { diameterMm: 4, offsetMm: 5, align: 'center' },
      },
      context,
    );
    expect(centred.punchHole?.align).toBe('center');
    expect(centred.foldLine).toBe(true);

    const { punchHole: _removed, ...withoutHole } = fixture();
    expect('punchHole' in mirrorLabelData(withoutHole as LabelData, context)).toBe(false);
  });

  it('draws every shape kind as the mirror image of the original', () => {
    const source = fixture();
    const original = render(source);
    const flipped = render(mirrorLabelData(source, context));

    for (const id of ['panel', 'badge', 'burst', 'ribbon', 'wedge', 'arrow']) {
      const a = primitiveOf(original, id);
      const b = primitiveOf(flipped, id);
      expect(b.kind).toBe(a.kind);
      expect(b.frame.xMm).toBeCloseTo(W - a.frame.xMm - a.frame.wMm, 9);
      if (a.kind === 'polygon' && b.kind === 'polygon') {
        expect(sortedPoints(b.points)).toEqual(
          sortedPoints(a.points.map((point) => ({ xMm: W - point.xMm, yMm: point.yMm }))),
        );
      }
    }
    const arrowTip = primitiveOf(flipped, 'arrow');
    if (arrowTip.kind !== 'polygon') throw new Error('arrow');
    expect(Math.min(...arrowTip.points.map((point) => point.xMm))).toBeCloseTo(W - 30.7 - 14.2, 9);

    const rule = primitiveOf(flipped, 'rule');
    const ruleBefore = primitiveOf(original, 'rule');
    if (rule.kind !== 'line' || ruleBefore.kind !== 'line') throw new Error();
    expect(rule.x1Mm).toBeCloseTo(W - ruleBefore.x2Mm, 9);
    expect(rule.x2Mm).toBeCloseTo(W - ruleBefore.x1Mm, 9);
  });

  it('keeps text lines identical and only moves and realigns them', () => {
    const original = render(fixture());
    const flipped = render(mirrorLabelData(fixture(), context));

    for (const id of ['headline', 'tagline', 'price']) {
      const a = primitiveOf(original, id);
      const b = primitiveOf(flipped, id);
      if (a.kind !== 'text' || b.kind !== 'text') throw new Error(id);
      expect(b.lines).toEqual(a.lines);
      expect(b.align).toBe(mirrorAlign(a.align));
    }
  });

  it('mirrors the alignment right-to-left text is drawn with when it has no explicit direction', () => {
    const coffee = { id: 'p', name: 'Coffee', nameAr: 'قهوة', price: 1250 };
    const autoRtl = (): LabelData => ({
      ...fixture(),
      productId: coffee.id,
      elements: [
        {
          id: 'offer',
          type: 'text',
          content: 'عرض خاص',
          frame: { xMm: 2, yMm: 2, wMm: 40, hMm: 8 },
          style: { ...DEFAULT_TEXT_STYLE, align: 'left' },
        },
        {
          id: 'stored-right',
          type: 'text',
          content: '{nameAr}',
          frame: { xMm: 2, yMm: 12, wMm: 40, hMm: 8 },
          style: { ...DEFAULT_TEXT_STYLE, align: 'right' },
        },
        {
          id: 'eastern',
          type: 'price',
          field: 'price',
          frame: { xMm: 2, yMm: 22, wMm: 40, hMm: 14 },
          style: {
            ...DEFAULT_PRICE_STYLE,
            align: 'left',
            arabicNumerals: true,
          },
        },
        {
          id: 'centred',
          type: 'text',
          content: 'عرض',
          frame: { xMm: 2, yMm: 38, wMm: 40, hMm: 8 },
          style: { ...DEFAULT_TEXT_STYLE, align: 'center' },
        },
      ],
    });
    const bound = { product: coffee, settings };
    const draw = (data: LabelData) =>
      resolveLabel(data, coffee, {
        settings,
        measurer: approximateMeasurer,
      });
    const source = autoRtl();
    const once = mirrorLabelData(source, bound);
    const twice = mirrorLabelData(once, bound);
    const [original, flipped, restored] = [source, once, twice].map(draw);

    for (const id of ['offer', 'stored-right', 'eastern', 'centred']) {
      const a = primitiveOf(original!, id);
      const b = primitiveOf(flipped!, id);
      const c = primitiveOf(restored!, id);
      if (a.kind !== 'text' || b.kind !== 'text' || c.kind !== 'text') {
        throw new Error(id);
      }
      expect(b.align, id).toBe(mirrorAlign(a.align));
      expect(b.rtl, id).toBe(true);
      expect(b.frame.xMm).toBe(38);
      expect(c).toEqual(a);
    }
    expect(byId<TextElement>(once, 'offer').style).toMatchObject({
      align: 'left',
      rtl: true,
    });
    expect(byId<TextElement>(once, 'stored-right').style).toMatchObject({
      align: 'left',
      rtl: true,
    });
    expect(byId<TextElement>(once, 'centred').style.rtl).toBeUndefined();
    expect(byId<TextElement>(twice, 'offer').style).toMatchObject({
      align: 'right',
      rtl: true,
    });

    const unbound = mirrorLabelData({ ...autoRtl(), productId: null }, context);
    expect(byId<PriceElement>(unbound, 'eastern').style).toMatchObject({
      align: 'left',
      rtl: true,
    });
    expect(byId<TextElement>(unbound, 'stored-right').style).toMatchObject({
      align: 'left',
      rtl: true,
    });
  });

  it('returns the original document exactly when applied twice, without mutating it', () => {
    const source = fixture();
    const snapshot = structuredClone(source);

    const once = mirrorLabelData(source, context);
    expect(source).toStrictEqual(snapshot);
    expect(once).not.toStrictEqual(snapshot);
    expect(mirrorLabelData(once, context)).toStrictEqual(snapshot);
  });

  it('round-trips every typed position, width and label size bit for bit', () => {
    const next = sequence(7);
    for (let index = 0; index < 20000; index += 1) {
      const labelWidth = Math.round(10 + next() * 11890) / 10;
      const width = Math.round(next() * labelWidth * 100) / 100;
      const x = Math.round((next() * 1.4 - 0.2) * labelWidth * 100) / 100;
      const once = mirrorX(x, width, labelWidth);
      expect(Math.abs(once - (labelWidth - x - width))).toBeLessThan(1e-9);
      expect(mirrorX(once, width, labelWidth)).toBe(x);
    }
  });

  it('drifts by float noise at most on arbitrary geometry, then round-trips losslessly', () => {
    const next = sequence(23);
    for (let index = 0; index < 20000; index += 1) {
      const labelWidth = 20 + next() * 1200;
      const width = next() * labelWidth;
      const x = (next() * 1.4 - 0.2) * (labelWidth - width);
      const twice = mirrorX(mirrorX(x, width, labelWidth), width, labelWidth);
      expect(Math.abs(twice - x)).toBeLessThan(1e-12);
      expect(mirrorX(mirrorX(twice, width, labelWidth), width, labelWidth)).toBe(twice);
    }
  });

  it('round-trips gradient angles and path vertices bit for bit', () => {
    for (let tenth = 0; tenth < 3600; tenth += 1) {
      const angle = tenth / 10;
      expect(mirrorGradientAngle(mirrorGradientAngle(angle))).toBe(angle);
    }
    const next = sequence(11);
    const vertices = Array.from({ length: 5000 }, (_, index) => ({
      x: index % 2 ? next() : Math.round(next() * 1e4) / 1e4,
      y: next(),
    }));
    for (let step = 0; step <= 1000; step += 1) {
      vertices.push({ x: step / 1000, y: 0 });
    }
    expect(mirrorVertices(mirrorVertices(vertices))).toStrictEqual(vertices);
  });

  it('stays exact for off-grid template geometry that sits flush with an edge', () => {
    const flushRight = { x: 202.08770629506995, w: 13.91229370493005 };
    expect(mirrorX(flushRight.x, flushRight.w, 216)).toBe(0);
    expect(mirrorX(0, flushRight.w, 216)).toBe(flushRight.x);

    const element = shape('strip', 'rect', {
      frame: { xMm: 0, yMm: 0, wMm: 10.395000000000001, hMm: 210 },
    });
    const twice = mirrorElement(mirrorElement(element, 297, context), 297, context);
    expect(twice).toStrictEqual(element);
  });

  it('keeps every catalog template within float noise after two mirrors, then lossless', () => {
    let designs = 0;
    for (const template of TEMPLATES) {
      const size = getLabelSize(template.defaultSizeId);
      if (!size) throw new Error(template.defaultSizeId);
      for (const theme of template.themes) {
        const data = instantiateTemplate({
          template,
          themeId: theme.id,
          size: {
            widthMm: size.widthMm,
            heightMm: size.heightMm,
            sizeId: size.id,
          },
        });
        const twice = mirrorLabelData(mirrorLabelData(data, context), context);
        expectClose(data, twice);
        expect(mirrorLabelData(mirrorLabelData(twice, context), context)).toStrictEqual(twice);
        designs += 1;
      }
    }
    expect(designs).toBeGreaterThan(40);
  });
});

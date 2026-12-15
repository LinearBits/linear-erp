import { describe, expect, it } from 'vitest';
import type {
  Frame,
  LabelData,
  LabelElement,
  PriceElement,
  ResolvedTextPrimitive,
  ShapeElement,
  TextElement,
} from '../types';
import { makeLabelSize } from '../catalog/sizes';
import { DEFAULT_SETTINGS } from '../store/defaults';
import { getTemplate } from '@linearbits/label-templates';
import { instantiateTemplate } from '../templates/instantiate';
import {
  AD_BLOCKS,
  CAIRO_INK_DESCENT_EM,
  adBlockPreviewData,
  buildAdBlock,
  coloursUnder,
  placeBlock,
  type AdBlockKind,
  type BlockContext,
  type BlockLanguage,
} from './adBlocks';
import { applyBrandPalette, contrastRatio, DEFAULT_BRAND_PALETTE } from './brandKit';
import { DEFAULT_PRICE_STYLE, DEFAULT_TEXT_STYLE } from './elementFactory';
import { containsArabic } from './fonts';
import { resolveLabel } from './labelRender';
import { textBaselines } from './textLayout';
import { approximateMeasurer } from './textMeasure';
import { ptToMm } from './units';

const priceElement = (frame: Frame): LabelElement => ({
  id: 'price',
  type: 'price',
  name: 'price',
  frame,
  field: 'price',
  style: DEFAULT_PRICE_STYLE,
});

const nameElement = (frame: Frame): LabelElement => ({
  id: 'name',
  type: 'text',
  name: 'name',
  frame,
  content: '{name}',
  style: DEFAULT_TEXT_STYLE,
});

function overlapArea(a: Frame, b: Frame): number {
  const x = Math.min(a.xMm + a.wMm, b.xMm + b.wMm) - Math.max(a.xMm, b.xMm);
  const y = Math.min(a.yMm + a.hMm, b.yMm + b.hMm) - Math.max(a.yMm, b.yMm);
  return Math.max(0, x) * Math.max(0, y);
}

describe('ad blocks', () => {
  it.each(AD_BLOCKS)('builds $name inside the artboard', ({ id }) => {
    const elements = buildAdBlock(id, {
      widthMm: 210,
      heightMm: 297,
      at: { xMm: 14, yMm: 20 },
    });

    expect(elements.length).toBeGreaterThan(0);
    for (const element of elements) {
      expect(element.frame.xMm).toBeGreaterThanOrEqual(0);
      expect(element.frame.yMm).toBeGreaterThanOrEqual(0);
      expect(element.frame.xMm + element.frame.wMm).toBeLessThanOrEqual(210);
      expect(element.frame.yMm + element.frame.hMm).toBeLessThanOrEqual(297);
    }
  });

  it('keeps the price panel behind its prices', () => {
    const elements = buildAdBlock('price-lockup', {
      widthMm: 210,
      heightMm: 297,
    });

    expect(elements.map((element) => element.type)).toEqual(['shape', 'price', 'price']);
  });

  it('moves a repeated block off the one already on the label', () => {
    const context = { widthMm: 100, heightMm: 120 };
    const first = buildAdBlock('discount-badge', context);
    const second = buildAdBlock('discount-badge', {
      ...context,
      existing: first,
    });

    expect(second[0]!.frame).not.toEqual(first[0]!.frame);
    expect(overlapArea(second[0]!.frame, first[0]!.frame)).toBe(0);
  });
});

describe('placeBlock', () => {
  // The 60 × 30 shelf tag of the bug report: name across the top, price right.
  const shelfTag = [
    nameElement({ xMm: 2.4, yMm: 3.6, wMm: 55.2, hMm: 9 }),
    priceElement({ xMm: 21.6, yMm: 12.6, wMm: 36, hMm: 12.6 }),
  ];

  it('centres a clicked block on an empty label', () => {
    expect(placeBlock({ widthMm: 100, heightMm: 60 }, 20, 10)).toEqual({
      xMm: 40,
      yMm: 25,
      wMm: 20,
      hMm: 10,
    });
  });

  it('keeps a clicked block off the price and the name', () => {
    const centred = placeBlock({ widthMm: 60, heightMm: 30 }, 18, 9);
    const frame = placeBlock({ widthMm: 60, heightMm: 30, existing: shelfTag }, 18, 9);

    expect(overlapArea(centred, shelfTag[1]!.frame)).toBeGreaterThan(0);
    for (const element of shelfTag) {
      expect(overlapArea(frame, element.frame)).toBe(0);
    }
    expect(frame.xMm).toBeGreaterThanOrEqual(0);
    expect(frame.yMm + frame.hMm).toBeLessThanOrEqual(30);
  });

  it('still centres on a drop point, however crowded it is', () => {
    const frame = placeBlock(
      {
        widthMm: 60,
        heightMm: 30,
        at: { xMm: 30, yMm: 15 },
        existing: shelfTag,
      },
      22,
      10,
    );

    expect(frame).toEqual({ xMm: 19, yMm: 10, wMm: 22, hMm: 10 });
  });

  it('ignores hidden elements when it looks for a clear spot', () => {
    const hidden = shelfTag.map((element) => ({ ...element, hidden: true }));

    expect(placeBlock({ widthMm: 60, heightMm: 30, existing: hidden }, 22, 10)).toEqual({
      xMm: 19,
      yMm: 10,
      wMm: 22,
      hMm: 10,
    });
  });
});

const LANGUAGES: BlockLanguage[] = ['en', 'ar', 'bilingual'];
const BRAND = { primary: '#123456', secondary: '#1f2937', accent: '#ff5a1f' };

function templateDesign(id: string, themeId?: string): LabelData {
  const template = getTemplate(id);
  return instantiateTemplate({
    template,
    themeId,
    size: makeLabelSize(template.defaultSizeId),
  });
}

function designContext(data: LabelData, language: BlockLanguage): BlockContext {
  return {
    widthMm: data.size.widthMm,
    heightMm: data.size.heightMm,
    existing: data.elements,
    background: data.background,
    language,
  };
}

/** The frame around every part of a block. */
function outline(elements: LabelElement[]): Frame {
  const left = Math.min(...elements.map(({ frame }) => frame.xMm));
  const top = Math.min(...elements.map(({ frame }) => frame.yMm));
  const right = Math.max(...elements.map(({ frame }) => frame.xMm + frame.wMm));
  const bottom = Math.max(...elements.map(({ frame }) => frame.yMm + frame.hMm));
  return { xMm: left, yMm: top, wMm: right - left, hMm: bottom - top };
}

/** Ids of the shown elements a block lands on. */
function landsOn(data: LabelData, block: LabelElement[]): string[] {
  const frame = outline(block);
  return data.elements
    .filter((element) => !element.hidden && overlapArea(frame, element.frame) > 0.01)
    .map((element) => element.id);
}

/** The lowest contrast the block's own-fill-free copy has with what is under it. */
function bareCopyContrast(block: LabelElement[], context: BlockContext): number {
  if (block.some((element) => element.type === 'shape')) return Infinity;
  const surfaces = coloursUnder(outline(block), context);
  return Math.min(
    ...block.flatMap((element) =>
      element.type === 'text'
        ? surfaces.map((surface) => contrastRatio(element.style.color, surface))
        : [],
    ),
  );
}

describe('clicked blocks on template designs', () => {
  const photoSlot = new Set(['photo-mat', 'product-photo']);

  it.each(
    ['grocery-hero-ad', 'fashion-sale-ad'].flatMap((id) =>
      getTemplate(id).themes.map((theme) => ({ id, theme: theme.id })),
    ),
  )('uses the empty photo slot of $id ($theme)', ({ id, theme }) => {
    const data = templateDesign(id, theme);
    for (const { id: kind } of AD_BLOCKS) {
      for (const language of LANGUAGES) {
        const context = designContext(data, language);
        const block = buildAdBlock(kind, context);
        // Not the footer band, its copy, the price or the name.
        expect(
          landsOn(data, block).filter((hit) => !photoSlot.has(hit)),
          `${kind} (${language})`,
        ).toEqual([]);
        expect(bareCopyContrast(block, context), `${kind} (${language})`).toBeGreaterThanOrEqual(
          4.5,
        );
      }
    }
  });

  it("keeps clear of the slot's drop hint when there is room beside it", () => {
    const data = templateDesign('fashion-sale-ad');
    const slot = data.elements.find((element) => element.id === 'product-photo')!.frame;
    // The canvas draws "Drop product photo" in the middle of the slot.
    const hint: Frame = {
      xMm: slot.xMm + slot.wMm * 0.3,
      yMm: slot.yMm + slot.hMm * 0.35,
      wMm: slot.wMm * 0.4,
      hMm: slot.hMm * 0.3,
    };
    const [headline] = buildAdBlock('headline', designContext(data, 'en'));
    expect(overlapArea(headline!.frame, hint)).toBe(0);
    expect(overlapArea(headline!.frame, slot)).toBeGreaterThan(0);
    // Too tall to fit above or below it, the lockup stays centred.
    const [panel] = buildAdBlock('price-lockup', designContext(data, 'en'));
    expect(panel!.frame.xMm + panel!.frame.wMm / 2).toBeCloseTo(data.size.widthMm / 2, 6);
  });

  it('keeps off a photo the bound product shows in the slot', () => {
    const data = templateDesign('grocery-hero-ad');
    const photo = data.elements.find((element) => element.id === 'product-photo');
    const free = buildAdBlock('headline', designContext(data, 'en'));
    const taken = buildAdBlock('headline', {
      ...designContext(data, 'en'),
      productPhoto: true,
    });
    expect(overlapArea(free[0]!.frame, photo!.frame)).toBeGreaterThan(0);
    expect(overlapArea(taken[0]!.frame, photo!.frame)).toBeLessThan(
      overlapArea(free[0]!.frame, photo!.frame) / 2,
    );
  });

  it.each(getTemplate('shelf-classic').themes.map((theme) => theme.id))(
    'keeps off the name of a full shelf label, in ink that reads (%s)',
    (theme) => {
      const data = templateDesign('shelf-classic', theme);
      for (const { id: kind } of AD_BLOCKS) {
        for (const language of LANGUAGES) {
          const context = designContext(data, language);
          const block = buildAdBlock(kind, context);
          expect(landsOn(data, block), `${kind} (${language})`).not.toContain('name');
          expect(bareCopyContrast(block, context)).toBeGreaterThanOrEqual(4.5);
        }
      }
    },
  );

  it('sets copy on a dark design in a light ink', () => {
    const dark: LabelData = {
      ...card([], 100, 60),
      background: { fill: '#101820' },
    };
    const ink = (kind: AdBlockKind, at?: { xMm: number; yMm: number }) =>
      (
        buildAdBlock(kind, { ...designContext(dark, 'bilingual'), at }).find(
          (element) => element.type === 'text',
        ) as TextElement
      ).style.color;
    expect(ink('headline')).toBe('#ffffff');
    expect(ink('fine-print')).toBe('#ffffff');
    expect(ink('headline', { xMm: 30, yMm: 20 })).toBe('#ffffff');
    // Its own fill still decides the ink of a ribbon.
    expect(ink('cta-ribbon')).toBe('#ffffff');
    expect(ink('discount-badge')).toBe('#111827');
  });

  it('reads the dark bar a dropped block lands on', () => {
    const data = templateDesign('grocery-hero-ad');
    const footer = data.elements.find((element) => element.id === 'footer')!;
    const [copy] = buildAdBlock('fine-print', {
      ...designContext(data, 'en'),
      at: {
        xMm: footer.frame.xMm + footer.frame.wMm / 2,
        yMm: footer.frame.yMm + footer.frame.hMm / 2,
      },
    }) as TextElement[];
    expect(copy!.frame.hMm).toBeLessThan(footer.frame.hMm);
    expect(copy!.style.color).toBe('#ffffff');
  });

  it('sits wholly on a pale panel or off it, not across its edge', () => {
    // White across the top half of dark paper; the centre is on the edge.
    const panel: ShapeElement = {
      id: 'panel',
      type: 'shape',
      name: 'panel',
      frame: { xMm: 0, yMm: 0, wMm: 100, hMm: 60 },
      shape: 'rect',
      fill: '#ffffff',
    };
    const data: LabelData = {
      ...card([panel], 100, 120),
      background: { fill: '#14213d' },
    };
    const context = designContext(data, 'en');
    const centred = placeBlock({ widthMm: 100, heightMm: 120 }, 78, 14.4);
    expect(coloursUnder(centred, context)).toHaveLength(2);
    const [headline] = buildAdBlock('headline', context) as TextElement[];
    expect(coloursUnder(headline!.frame, context)).toEqual(['#ffffff']);
    expect(headline!.style.color).toBe('#111827');
    const [details] = buildAdBlock('fine-print', context) as TextElement[];
    expect(coloursUnder(details!.frame, context)).toHaveLength(1);
  });

  it('tells thin rules from the surface under the copy', () => {
    const rule: ShapeElement = {
      id: 'rule',
      type: 'shape',
      name: 'rule',
      frame: { xMm: 0, yMm: 29.5, wMm: 100, hMm: 1 },
      shape: 'rect',
      fill: '#000000',
    };
    const context = designContext(card([rule], 100, 60), 'en');
    const frame = { xMm: 10, yMm: 20, wMm: 80, hMm: 20 };
    expect(coloursUnder(frame, context)).toEqual(['#ffffff']);
    expect(
      coloursUnder(frame, {
        ...context,
        existing: [{ ...rule, frame: { ...rule.frame, hMm: 10 } }],
      }).sort(),
    ).toEqual(['#000000', '#ffffff']);
  });

  it('blends see-through shapes and follows turned and round ones', () => {
    const tint: ShapeElement = {
      id: 'tint',
      type: 'shape',
      name: 'tint',
      frame: { xMm: 0, yMm: 0, wMm: 100, hMm: 60 },
      shape: 'rect',
      fill: '#000000',
      opacity: 0.5,
    };
    const disc: ShapeElement = {
      ...tint,
      id: 'disc',
      shape: 'ellipse',
      fill: '#ff0000',
      opacity: 1,
      frame: { xMm: 40, yMm: 20, wMm: 20, hMm: 20 },
    };
    const context = designContext(card([tint, disc], 100, 60), 'en');
    const square = (xMm: number, yMm: number) => ({
      xMm,
      yMm,
      wMm: 2,
      hMm: 2,
    });
    expect(coloursUnder(square(10, 10), context)).toEqual(['#808080']);
    // Inside the disc's frame but outside the disc itself.
    expect(coloursUnder(square(40.2, 20.2), context)).toEqual(['#808080']);
    expect(coloursUnder(square(49, 29), context)).toEqual(['#ff0000']);
    const turned = {
      ...disc,
      shape: 'rect' as const,
      frame: { xMm: 0, yMm: 25, wMm: 100, hMm: 10, rotationDeg: 90 },
    };
    const turnedContext = designContext(card([turned], 100, 60), 'en');
    expect(coloursUnder(square(49, 5), turnedContext)).toEqual(['#ff0000']);
    expect(coloursUnder(square(10, 29), turnedContext)).toEqual(['#ffffff']);
  });
});
const EPSILON = 1e-6;
const CASES = AD_BLOCKS.flatMap((block) =>
  LANGUAGES.map((language) => ({ id: block.id, language })),
);
const WORDED: AdBlockKind[] = ['headline', 'discount-badge', 'cta-ribbon', 'fine-print'];

/** Catalog stock from the smallest shelf label up to a landscape poster. */
const FIT_SIZES = [
  [38, 25],
  [40, 60],
  [50, 30],
  [60, 30],
  [100, 150],
  [210, 297],
  [297, 210],
];

function shapesOf(elements: LabelElement[]): ShapeElement[] {
  return elements.filter((element): element is ShapeElement => element.type === 'shape');
}

function copyOf(elements: LabelElement[]): Array<TextElement | PriceElement> {
  return elements.filter(
    (element): element is TextElement | PriceElement =>
      element.type === 'text' || element.type === 'price',
  );
}

/**
 * Frames of a stack that tilts as one, turned back upright about their joint
 * centre, so distances along the tilt read as plain vertical ones.
 */
function upright(frames: Frame[]): Frame[] {
  const rad = (-(frames[0]!.rotationDeg ?? 0) * Math.PI) / 180;
  const centres = frames.map((frame) => ({
    x: frame.xMm + frame.wMm / 2,
    y: frame.yMm + frame.hMm / 2,
  }));
  const mx = centres.reduce((sum, c) => sum + c.x, 0) / centres.length;
  const my = centres.reduce((sum, c) => sum + c.y, 0) / centres.length;
  return frames.map((frame, index) => {
    const dx = centres[index]!.x - mx;
    const dy = centres[index]!.y - my;
    return {
      xMm: mx + dx * Math.cos(rad) - dy * Math.sin(rad) - frame.wMm / 2,
      yMm: my + dx * Math.sin(rad) + dy * Math.cos(rad) - frame.hMm / 2,
      wMm: frame.wMm,
      hMm: frame.hMm,
    };
  });
}

function card(elements: LabelElement[], widthMm: number, heightMm: number) {
  const data: LabelData = {
    name: 'Block test',
    templateId: null,
    size: { widthMm, heightMm, sizeId: null },
    productId: null,
    background: { fill: '#ffffff' },
    elements,
  };
  return data;
}

function resolvedCopy(
  elements: LabelElement[],
  widthMm: number,
  heightMm: number,
): ResolvedTextPrimitive[] {
  return resolveLabel(card(elements, widthMm, heightMm), null, {
    settings: DEFAULT_SETTINGS,
    measurer: approximateMeasurer,
    preview: true,
  }).primitives.filter(
    (primitive): primitive is ResolvedTextPrimitive => primitive.kind === 'text',
  );
}

describe('ad block colours', () => {
  it('keeps the stock colours while the brand kit is untouched', () => {
    for (const brandColors of [undefined, { ...DEFAULT_BRAND_PALETTE }]) {
      const fills = AD_BLOCKS.flatMap(({ id }) =>
        shapesOf(buildAdBlock(id, { widthMm: 100, heightMm: 70, brandColors })).map(
          (shape) => shape.fill,
        ),
      );
      expect(fills).toEqual(['#ef4444', '#f59e0b', '#2563eb']);
    }
  });

  it('paints every block from a customised brand kit', () => {
    const build = (id: AdBlockKind) =>
      buildAdBlock(id, { widthMm: 100, heightMm: 70, brandColors: BRAND });
    expect(copyOf(build('headline'))[0]!.style.color).toBe(BRAND.secondary);
    expect(shapesOf(build('price-lockup'))[0]!.fill).toBe(BRAND.accent);
    expect(shapesOf(build('discount-badge'))[0]!.fill).toBe(BRAND.accent);
    expect(shapesOf(build('cta-ribbon'))[0]!.fill).toBe(BRAND.primary);
    expect(copyOf(build('fine-print'))[0]!.style.color).toBe(BRAND.secondary);
  });

  it.each([undefined, BRAND, { ...BRAND, primary: '#fde68a', accent: '#bef264' }])(
    'keeps copy readable on its fill (%o)',
    (brandColors) => {
      for (const { id } of AD_BLOCKS) {
        const elements = buildAdBlock(id, {
          widthMm: 100,
          heightMm: 70,
          language: 'bilingual',
          brandColors,
        });
        const [fill] = shapesOf(elements);
        if (!fill) continue;
        for (const copy of copyOf(elements)) {
          // Prices print large, so AA for large type applies.
          expect(contrastRatio(copy.style.color, fill.fill)).toBeGreaterThan(
            copy.type === 'price' ? 3 : 4.5,
          );
        }
      }
    },
  );

  it('survives re-applying the same brand kit to the design', () => {
    for (const { id, language } of CASES) {
      const elements = buildAdBlock(id, {
        widthMm: 80,
        heightMm: 60,
        language,
        brandColors: BRAND,
      });
      const rebranded = applyBrandPalette(card(elements, 80, 60), BRAND);
      expect(shapesOf(rebranded.elements)).toEqual(shapesOf(elements));
      expect(copyOf(rebranded.elements).map((copy) => copy.style.color)).toEqual(
        copyOf(elements).map((copy) => copy.style.color),
      );
    }
  });
});

describe('ad block sizing', () => {
  it('keeps blocks roomy enough to read on the smallest shelf label', () => {
    const frame = (id: AdBlockKind) => buildAdBlock(id, { widthMm: 38, heightMm: 25 })[0]!.frame;
    expect(frame('headline').hMm).toBe(8);
    expect(frame('price-lockup')).toMatchObject({ wMm: 26, hMm: 10 });
    expect(frame('discount-badge')).toMatchObject({ wMm: 14, hMm: 12 });
    expect(frame('cta-ribbon')).toMatchObject({ wMm: 22, hMm: 8 });
    expect(frame('fine-print').hMm).toBe(4);
  });

  it('keeps its proportions on a poster', () => {
    const frame = (id: AdBlockKind) => buildAdBlock(id, { widthMm: 210, heightMm: 297 })[0]!.frame;
    expect(frame('headline').wMm).toBeCloseTo(210 * 0.78, 6);
    expect(frame('headline').hMm).toBeCloseTo(297 * 0.12, 6);
    expect(frame('cta-ribbon').hMm).toBeCloseTo(297 * 0.1, 6);
    expect(frame('fine-print').hMm).toBeCloseTo(297 * 0.06, 6);
  });

  it.each(CASES)(
    'resolves $id ($language) into fitted copy from 38×25 to A4',
    ({ id, language }) => {
      for (const [widthMm, heightMm] of FIT_SIZES) {
        const at = `${widthMm}x${heightMm}`;
        const elements = buildAdBlock(id, { widthMm: widthMm!, heightMm: heightMm!, language });
        for (const element of elements) {
          expect(element.frame.xMm, at).toBeGreaterThanOrEqual(-EPSILON);
          expect(element.frame.yMm, at).toBeGreaterThanOrEqual(-EPSILON);
          expect(element.frame.xMm + element.frame.wMm, at).toBeLessThanOrEqual(widthMm! + EPSILON);
          expect(element.frame.yMm + element.frame.hMm, at).toBeLessThanOrEqual(
            heightMm! + EPSILON,
          );
        }
        const primitives = resolvedCopy(elements, widthMm!, heightMm!);
        expect(primitives).toHaveLength(copyOf(elements).length);
        for (const primitive of primitives) {
          expect(primitive.sizePt, at).toBeGreaterThan(4.01);
          for (const line of primitive.lines) {
            expect(line.widthMm, at).toBeLessThanOrEqual(primitive.frame.wMm + 0.01);
          }
          expect(
            ptToMm(primitive.lines.length * primitive.sizePt * primitive.lineHeight),
            at,
          ).toBeLessThanOrEqual(primitive.frame.hMm + 0.01);
        }
      }
    },
  );
});

describe('ad block wording', () => {
  it.each(WORDED)('follows the wording toggle for %s', (id) => {
    const scripts = (language: BlockLanguage) =>
      copyOf(buildAdBlock(id, { widthMm: 80, heightMm: 60, language })).map((copy) =>
        copy.type === 'text' && containsArabic(copy.content) ? 'ar' : 'en',
      );
    expect(scripts('en')).toEqual(['en']);
    expect(scripts('ar')).toEqual(['ar']);
    expect(scripts('bilingual')).toEqual(['ar', 'en']);
    expect(scripts(undefined as unknown as BlockLanguage), 'English by default').toEqual(['en']);
  });

  it.each(CASES)('sets Arabic in Cairo right to left for $id ($language)', (entry) => {
    for (const copy of copyOf(buildAdBlock(entry.id, { widthMm: 80, heightMm: 60, ...entry }))) {
      if (copy.type === 'text' && containsArabic(copy.content)) {
        expect(copy.style).toMatchObject({
          fontToken: 'cairo',
          rtl: true,
          letterSpacing: 0,
        });
        expect(copy.name).toMatch(/ \(Arabic\)$/);
      } else {
        expect(copy.style.rtl).not.toBe(true);
      }
    }
  });

  it('keeps the Arabic wording, token and all, in step with the English', () => {
    const [arabic, english] = copyOf(
      buildAdBlock('fine-print', {
        widthMm: 80,
        heightMm: 60,
        language: 'bilingual',
      }),
    ) as TextElement[];
    expect(arabic!.content).toContain('{validUntil}');
    expect(english!.content).toContain('{validUntil}');
    expect(arabic!.style.color).toBe(english!.style.color);
  });

  it.each(WORDED)('keeps the Arabic descenders of bilingual %s clear of the English row', (id) => {
    for (const [widthMm, heightMm] of FIT_SIZES) {
      const [arabic, english] = resolvedCopy(
        buildAdBlock(id, { widthMm: widthMm!, heightMm: heightMm!, language: 'bilingual' }),
        widthMm!,
        heightMm!,
      );
      expect(arabic!.rtl).toBe(true);
      expect(english!.rtl).toBe(false);
      const [arFrame, enFrame] = upright([arabic!.frame, english!.frame]);
      const baselines = textBaselines(arabic!, arFrame!.yMm, arFrame!.hMm);
      const inkBottom =
        baselines[baselines.length - 1]! + ptToMm(arabic!.sizePt) * CAIRO_INK_DESCENT_EM;
      expect(inkBottom, `${widthMm}x${heightMm}`).toBeLessThanOrEqual(enFrame!.yMm + EPSILON);
    }
  });
});

describe('discount badge wording', () => {
  const printed = (language: BlockLanguage) =>
    resolvedCopy(
      buildAdBlock('discount-badge', { widthMm: 80, heightMm: 60, language }),
      80,
      60,
    ).map((primitive) => primitive.lines.map((line) => line.runs.map((run) => run.text).join('')));

  it('says خصم in Arabic, with Arabic digits and percent sign', () => {
    expect(printed('en')).toEqual([['-28%', 'OFF']]);
    expect(printed('ar')).toEqual([['خصم', '٢٨٪']]);
    expect(printed('bilingual')).toEqual([
      ['خصم', '٢٨٪'],
      ['-28%', 'OFF'],
    ]);
  });

  it('stacks both languages inside the burst, tilted with it', () => {
    const [burst, arabic, english] = buildAdBlock('discount-badge', {
      widthMm: 80,
      heightMm: 60,
      language: 'bilingual',
    });
    const tilt = burst!.frame.rotationDeg ?? 0;
    expect(tilt).toBe(-8);
    expect(arabic!.frame.rotationDeg).toBe(tilt);
    expect(english!.frame.rotationDeg).toBe(tilt);

    const centre = (frame: Frame) => ({
      x: frame.xMm + frame.wMm / 2,
      y: frame.yMm + frame.hMm / 2,
    });
    const middle = centre(burst!.frame);
    const rad = (tilt * Math.PI) / 180;
    // Measured along the tilted axes: both rows sit on the burst's centre
    // line, Arabic above English, inside the solid middle of the burst.
    const along = (frame: Frame) => {
      const { x, y } = centre(frame);
      return {
        across: (x - middle.x) * Math.cos(rad) + (y - middle.y) * Math.sin(rad),
        down: -(x - middle.x) * Math.sin(rad) + (y - middle.y) * Math.cos(rad),
      };
    };
    const ar = along(arabic!.frame);
    const en = along(english!.frame);
    expect(ar.across).toBeCloseTo(0, 9);
    expect(en.across).toBeCloseTo(0, 9);
    expect(ar.down).toBeLessThan(0);
    expect(en.down).toBeGreaterThan(0);
    const inner = burst!.frame.hMm * 0.43;
    expect(ar.down - arabic!.frame.hMm / 2).toBeCloseTo(-inner, 9);
    expect(en.down + english!.frame.hMm / 2).toBeCloseTo(inner, 9);
    expect(arabic!.frame.wMm).toBeCloseTo(burst!.frame.wMm * 0.86, 9);
  });
});

describe('price lockup wording', () => {
  const printed = (language: BlockLanguage) =>
    resolvedCopy(buildAdBlock('price-lockup', { widthMm: 80, heightMm: 60, language }), 80, 60).map(
      (primitive) =>
        primitive.lines.map((line) => line.runs.map((run) => run.text).join('')).join(' '),
    );
  const latin = /^[^\u0600-\u06ff]*\d[^\u0600-\u06ff]*$/;
  const arabic = /^[^0-9]*[\u0660-\u0669][^0-9]*$/;

  it('prints Arabic-Indic digits in Arabic, like the discount', () => {
    const [was, now] = printed('ar');
    expect(was).toMatch(arabic);
    expect(now).toMatch(arabic);
    const [, ...prices] = buildAdBlock('price-lockup', {
      widthMm: 80,
      heightMm: 60,
      language: 'ar',
    }) as [ShapeElement, PriceElement, PriceElement];
    for (const price of prices) {
      expect(price.style).toMatchObject({
        arabicNumerals: true,
        currencyPosition: 'after',
      });
    }
  });

  it.each(['en', 'bilingual'] as const)('keeps Latin digits in %s wording', (language) => {
    for (const amount of printed(language)) expect(amount).toMatch(latin);
  });

  it('shows the digits of its wording in the panel thumbnail', () => {
    const thumbnail = (language: BlockLanguage) =>
      adBlockPreviewData('price-lockup', language).elements.map(
        (element) => element.type === 'price' && element.style.arabicNumerals === true,
      );
    expect(thumbnail('ar')).toEqual([false, true, true]);
    expect(thumbnail('bilingual')).toEqual([false, false, false]);
  });
});

describe('adBlockPreviewData', () => {
  it.each(CASES)('crops the $id ($language) preview card to its artwork', ({ id, language }) => {
    const data = adBlockPreviewData(id, language, BRAND);
    const cardFrame = {
      xMm: 0,
      yMm: 0,
      wMm: data.size.widthMm,
      hMm: data.size.heightMm,
    };
    expect(data.elements).toEqual(
      buildAdBlock(id, {
        widthMm: 38,
        heightMm: 25,
        language,
        brandColors: BRAND,
      }).map((element) => ({
        ...element,
        id: expect.any(String),
        frame: expect.any(Object),
      })),
    );
    for (const element of data.elements) {
      const { xMm, yMm, wMm, hMm } = element.frame;
      expect(xMm).toBeGreaterThan(0);
      expect(yMm).toBeGreaterThan(0);
      expect(xMm + wMm).toBeLessThan(cardFrame.wMm);
      expect(yMm + hMm).toBeLessThan(cardFrame.hMm);
    }
    expect(data.name).toBe(AD_BLOCKS.find((block) => block.id === id)?.name);
  });
});

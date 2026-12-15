import { describe, expect, it } from 'vitest';
import { MAX_PATH_VERTICES } from '@linearbits/label-templates';
import type {
  Frame,
  LabelData,
  LabelElement,
  ResolvedTextPrimitive,
  ShapeElement,
  TextElement,
} from '../types';
import { DEFAULT_SETTINGS } from '../store/defaults';
import { normalizeElements } from '../store/persistence';
import {
  BADGE_LANGUAGES,
  BADGES,
  CAIRO_INK_DESCENT_EM,
  CRESCENT_ASPECT,
  CRESCENT_VERTICES,
  badgeDragPayload,
  badgePaint,
  badgePreviewData,
  buildBadge,
  getBadge,
  parseBadgeDrag,
  type BadgeLanguage,
} from './badges';
import { applyBrandPalette, contrastRatio, DEFAULT_BRAND_PALETTE } from './brandKit';
import { containsArabic } from './fonts';
import { resolveLabel } from './labelRender';
import { sanitizePathVertices, sanitizeShapeGeometry } from './shapePath';
import { textBaselines } from './textLayout';
import { approximateMeasurer } from './textMeasure';
import { ptToMm } from './units';

const LANGUAGES = BADGE_LANGUAGES.map((language) => language.value);
const SIZES = [
  { widthMm: 38, heightMm: 25 },
  { widthMm: 60, heightMm: 30 },
  { widthMm: 100, heightMm: 150 },
  { widthMm: 210, heightMm: 297 },
];
const BRAND = { primary: '#123456', secondary: '#1f2937', accent: '#ff5a1f' };
const EPSILON = 1e-6;

const cases = BADGES.flatMap((badge) => LANGUAGES.map((language) => ({ id: badge.id, language })));

function inside(frame: Frame, bounds: Frame): boolean {
  return (
    frame.xMm >= bounds.xMm - EPSILON &&
    frame.yMm >= bounds.yMm - EPSILON &&
    frame.xMm + frame.wMm <= bounds.xMm + bounds.wMm + EPSILON &&
    frame.yMm + frame.hMm <= bounds.yMm + bounds.hMm + EPSILON
  );
}

function texts(elements: LabelElement[]): TextElement[] {
  return elements.filter((element): element is TextElement => element.type === 'text');
}

function shapes(elements: LabelElement[]): ShapeElement[] {
  return elements.filter((element): element is ShapeElement => element.type === 'shape');
}

function isArabicText(element: TextElement): boolean {
  return containsArabic(element.content) || element.content.includes('{nameAr}');
}

function label(elements: LabelElement[], widthMm = 60, heightMm = 30) {
  const data: LabelData = {
    name: 'Badge test',
    templateId: null,
    size: { widthMm, heightMm, sizeId: null },
    productId: null,
    background: { fill: '#ffffff' },
    elements,
  };
  return data;
}

function resolveTexts(
  elements: LabelElement[],
  widthMm: number,
  heightMm: number,
): ResolvedTextPrimitive[] {
  return resolveLabel(label(elements, widthMm, heightMm), null, {
    settings: DEFAULT_SETTINGS,
    measurer: approximateMeasurer,
    preview: true,
  }).primitives.filter(
    (primitive): primitive is ResolvedTextPrimitive => primitive.kind === 'text',
  );
}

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

function segmentsCross(
  a: { x: number; y: number },
  b: { x: number; y: number },
  c: { x: number; y: number },
  d: { x: number; y: number },
): boolean {
  const cross = (
    p: { x: number; y: number },
    q: { x: number; y: number },
    r: { x: number; y: number },
  ) => (q.x - p.x) * (r.y - p.y) - (q.y - p.y) * (r.x - p.x);
  const d1 = cross(c, d, a);
  const d2 = cross(c, d, b);
  const d3 = cross(a, b, c);
  const d4 = cross(a, b, d);
  return d1 * d2 < 0 && d3 * d4 < 0;
}

describe('badge catalogue', () => {
  it('lists the twelve retail claims and three seasonal blocks with unique ids', () => {
    const ids = BADGES.map((badge) => badge.id);
    expect(new Set(ids).size).toBe(ids.length);
    expect(BADGES.filter((badge) => badge.group === 'claims')).toHaveLength(12);
    expect(BADGES.filter((badge) => badge.group === 'seasonal').map((badge) => badge.id)).toEqual([
      'ramadan-ribbon',
      'eid-badge',
      'name-lockup',
    ]);
  });

  it('gives every badge English and Arabic wording', () => {
    for (const badge of BADGES) {
      expect(badge.en.trim()).not.toBe('');
      expect(containsArabic(badge.en)).toBe(false);
      expect(containsArabic(badge.ar) || badge.ar.includes('{nameAr}')).toBe(true);
      if (badge.group === 'claims') expect(badge.shape).toBeDefined();
    }
  });

  it('round-trips drag payloads and rejects anything else', () => {
    for (const { id, language } of cases) {
      expect(parseBadgeDrag(badgeDragPayload(id, language))).toEqual({
        id,
        language,
      });
    }
    expect(parseBadgeDrag('')).toBeNull();
    expect(parseBadgeDrag('halal')).toBeNull();
    expect(parseBadgeDrag('halal|fr')).toBeNull();
    expect(parseBadgeDrag('unknown|en')).toBeNull();
    expect(parseBadgeDrag('halal|en|extra')).toBeNull();
  });
});

describe('buildBadge', () => {
  it.each(cases)('builds $id ($language) inside every label', (entry) => {
    for (const size of SIZES) {
      for (const at of [undefined, { xMm: 0, yMm: 0 }, { xMm: size.widthMm, yMm: size.heightMm }]) {
        const elements = buildBadge(entry.id, {
          ...size,
          at,
          language: entry.language,
        });
        expect(elements.length).toBeGreaterThan(0);
        const bounds = {
          xMm: 0,
          yMm: 0,
          wMm: size.widthMm,
          hMm: size.heightMm,
        };
        for (const element of elements) {
          expect(inside(element.frame, bounds)).toBe(true);
          expect(element.frame.wMm).toBeGreaterThan(0);
          expect(element.frame.hMm).toBeGreaterThan(0);
        }
        expect(new Set(elements.map((element) => element.id)).size).toBe(elements.length);
        expect(elements.every((element) => element.name?.trim())).toBeTruthy();
        expect(
          elements.every((element) => element.type === 'shape' || element.type === 'text'),
        ).toBe(true);
      }
    }
  });

  it.each(cases)('keeps the wording of $id ($language) on its artwork', ({ id, language }) => {
    const elements = buildBadge(id, { widthMm: 100, heightMm: 70, language });
    const [backdrop] = shapes(elements);
    const badge = getBadge(id);
    if (badge.id === 'name-lockup') return;
    for (const text of texts(elements)) {
      expect(inside(text.frame, backdrop!.frame)).toBe(true);
    }
  });

  it.each(cases)('sets Arabic in Cairo right to left for $id ($language)', ({ id, language }) => {
    const elements = texts(buildBadge(id, { widthMm: 80, heightMm: 60, language }));
    for (const text of elements) {
      if (isArabicText(text)) {
        expect(text.style.fontToken).toBe('cairo');
        expect(text.style.rtl).toBe(true);
        expect(text.style.letterSpacing ?? 0).toBe(0);
      } else {
        expect(text.style.rtl).not.toBe(true);
      }
    }
  });

  it.each(BADGES.filter((badge) => !badge.bilingualOnly))(
    'follows the language toggle for $name',
    ({ id }) => {
      const scripts = (language: BadgeLanguage) =>
        texts(buildBadge(id, { widthMm: 80, heightMm: 60, language })).map((text) =>
          isArabicText(text) ? 'ar' : 'en',
        );
      expect(scripts('en')).toEqual(['en']);
      expect(scripts('ar')).toEqual(['ar']);
      expect(scripts('bilingual')).toEqual(['ar', 'en']);
    },
  );

  it('always stacks the Arabic name over the English name in the lockup', () => {
    for (const language of LANGUAGES) {
      const lockup = texts(buildBadge('name-lockup', { widthMm: 80, heightMm: 60, language }));
      expect(lockup.map((text) => text.content)).toEqual(['{nameAr}', '{name}']);
      expect(lockup[0]!.frame.yMm + lockup[0]!.frame.hMm).toBeLessThanOrEqual(lockup[1]!.frame.yMm);
    }
  });

  it.each(cases)(
    'passes path sanitisation and persistence for $id ($language)',
    ({ id, language }) => {
      const elements = buildBadge(id, { widthMm: 90, heightMm: 60, language });
      for (const shape of shapes(elements)) {
        expect(sanitizeShapeGeometry(shape)).toEqual(shape);
        if (shape.shape !== 'path') continue;
        expect(shape.vertices).toBeDefined();
        expect(sanitizePathVertices(shape.vertices)).toEqual(shape.vertices);
      }
      const reloaded = normalizeElements(JSON.parse(JSON.stringify(elements)));
      expect(reloaded).toEqual(elements);
    },
  );

  it('draws the Ramadan crescent as a path that faces the wording', () => {
    const english = shapes(
      buildBadge('ramadan-ribbon', {
        widthMm: 120,
        heightMm: 60,
        language: 'en',
      }),
    );
    const arabic = shapes(
      buildBadge('ramadan-ribbon', {
        widthMm: 120,
        heightMm: 60,
        language: 'ar',
      }),
    );
    const crescentOf = (list: ShapeElement[]) => list.find((shape) => shape.shape === 'path');
    const en = crescentOf(english);
    const ar = crescentOf(arabic);
    expect(en?.vertices).toEqual(CRESCENT_VERTICES);
    expect(ar?.vertices).toEqual(
      CRESCENT_VERTICES.map((vertex) => ({ x: 1 - vertex.x, y: vertex.y })),
    );
    expect(en!.frame.wMm / en!.frame.hMm).toBeCloseTo(CRESCENT_ASPECT, 6);
    const ribbon = english[0];
    expect(en!.frame.xMm).toBeLessThan(ribbon!.frame.xMm + ribbon!.frame.wMm / 2);
    expect(ar!.frame.xMm).toBeGreaterThan(arabic[0]!.frame.xMm + arabic[0]!.frame.wMm / 2);
  });
});

describe('crescent outline', () => {
  it('is a simple polygon under the vertex cap', () => {
    const vertices = CRESCENT_VERTICES;
    expect(vertices.length).toBeGreaterThanOrEqual(3);
    expect(vertices.length).toBeLessThanOrEqual(MAX_PATH_VERTICES);
    for (let i = 0; i < vertices.length; i += 1) {
      const a = vertices[i];
      const b = vertices[(i + 1) % vertices.length];
      for (let j = i + 2; j < vertices.length; j += 1) {
        if (i === 0 && j === vertices.length - 1) continue;
        const c = vertices[j];
        const d = vertices[(j + 1) % vertices.length];
        expect(segmentsCross(a!, b!, c!, d!)).toBe(false);
      }
    }
  });

  it('fills its whole frame', () => {
    const xs = CRESCENT_VERTICES.map((vertex) => vertex.x);
    const ys = CRESCENT_VERTICES.map((vertex) => vertex.y);
    expect(Math.min(...xs)).toBe(0);
    expect(Math.max(...xs)).toBe(1);
    expect(Math.min(...ys)).toBe(0);
    expect(Math.max(...ys)).toBe(1);
  });
});

describe('badge colours', () => {
  it("keeps each badge's own colours while the brand kit is untouched", () => {
    for (const brandColors of [undefined, { ...DEFAULT_BRAND_PALETTE }]) {
      for (const badge of BADGES) {
        expect(badgePaint(badge, brandColors).fill).toBe(badge.color);
      }
    }
  });

  it('takes fills from a customised brand kit', () => {
    const halal = shapes(
      buildBadge('halal', {
        widthMm: 60,
        heightMm: 30,
        language: 'en',
        brandColors: BRAND,
      }),
    );
    const sale = shapes(
      buildBadge('sale', {
        widthMm: 60,
        heightMm: 30,
        language: 'en',
        brandColors: BRAND,
      }),
    );
    expect(halal[0]!.fill).toBe(BRAND.primary);
    expect(sale[0]!.fill).toBe(BRAND.accent);
    const ramadan = shapes(
      buildBadge('ramadan-ribbon', {
        widthMm: 60,
        heightMm: 30,
        language: 'ar',
        brandColors: BRAND,
      }),
    );
    expect(ramadan.map((shape) => shape.fill)).toEqual([BRAND.primary, BRAND.accent, BRAND.accent]);
    const lockup = buildBadge('name-lockup', {
      widthMm: 60,
      heightMm: 30,
      language: 'en',
      brandColors: BRAND,
    });
    for (const text of texts(lockup)) {
      expect(text.style.color).toBe(BRAND.secondary);
    }
  });

  it('sets the bilingual name in an ink that reads where it lands', () => {
    const band: ShapeElement = {
      id: 'band',
      type: 'shape',
      name: 'band',
      frame: { xMm: 0, yMm: 0, wMm: 80, hMm: 60 },
      shape: 'rect',
      fill: '#0f172a',
    };
    const inks = (existing: LabelElement[], at?: { xMm: number; yMm: number }) =>
      texts(
        buildBadge('name-lockup', {
          widthMm: 80,
          heightMm: 60,
          language: 'bilingual',
          existing,
          at,
          brandColors: BRAND,
        }),
      ).map((text) => text.style.color);
    expect(inks([])).toEqual([BRAND.secondary, BRAND.secondary]);
    expect(inks([band])).toEqual(['#ffffff', '#ffffff']);
    expect(inks([band], { xMm: 40, yMm: 30 })).toEqual(['#ffffff', '#ffffff']);
  });

  it.each([undefined, BRAND, { ...BRAND, primary: '#fde68a', accent: '#bef264' }])(
    'keeps wording readable on its fill (%o)',
    (brandColors) => {
      for (const badge of BADGES) {
        if (badge.id === 'name-lockup') continue;
        const paint = badgePaint(badge, brandColors);
        expect(contrastRatio(paint.ink, paint.fill)).toBeGreaterThanOrEqual(4.5);
      }
    },
  );

  it('survives re-applying the same brand kit to the design', () => {
    for (const { id, language } of cases) {
      const elements = buildBadge(id, {
        widthMm: 80,
        heightMm: 60,
        language,
        brandColors: BRAND,
      });
      const rebranded = applyBrandPalette(label(elements, 80, 60), BRAND);
      expect(shapes(rebranded.elements).map((shape) => shape.fill)).toEqual(
        shapes(elements).map((shape) => shape.fill),
      );
    }
  });
});

describe('badge rendering', () => {
  it.each(cases)(
    'resolves $id ($language) into fitted text from 38×25 to A4',
    ({ id, language }) => {
      for (const [widthMm, heightMm] of FIT_SIZES) {
        const at = `${widthMm}x${heightMm}`;
        const elements = buildBadge(id, { widthMm: widthMm!, heightMm: heightMm!, language });
        const resolved = resolveLabel(label(elements, widthMm, heightMm), null, {
          settings: DEFAULT_SETTINGS,
          measurer: approximateMeasurer,
          preview: true,
        });
        const textPrimitives = resolved.primitives.filter(
          (primitive): primitive is ResolvedTextPrimitive => primitive.kind === 'text',
        );
        expect(textPrimitives).toHaveLength(texts(elements).length);
        for (const primitive of textPrimitives) {
          expect(primitive.lines.length).toBeGreaterThan(0);
          expect(primitive.sizePt, at).toBeGreaterThan(4.01);
          for (const line of primitive.lines) {
            expect(line.widthMm, at).toBeLessThanOrEqual(primitive.frame.wMm + 0.01);
          }
          expect(
            ptToMm(primitive.lines.length * primitive.sizePt * primitive.lineHeight),
            at,
          ).toBeLessThanOrEqual(primitive.frame.hMm + 0.01);
        }
        const polygons = resolved.primitives.filter((primitive) => primitive.kind === 'polygon');
        for (const polygon of polygons) {
          if (polygon.kind !== 'polygon') continue;
          expect(
            polygon.points.every(
              (point) =>
                point.xMm >= -EPSILON &&
                point.yMm >= -EPSILON &&
                point.xMm <= widthMm! + EPSILON &&
                point.yMm <= heightMm! + EPSILON,
            ),
          ).toBe(true);
        }
      }
    },
  );

  it.each(BADGES)(
    'keeps the Arabic descenders of bilingual $name clear of the line below',
    ({ id }) => {
      for (const [widthMm, heightMm] of FIT_SIZES) {
        const elements = buildBadge(id, {
          widthMm: widthMm!,
          heightMm: heightMm!,
          language: 'bilingual',
        });
        const [arabic, english] = resolveTexts(elements, widthMm!, heightMm!);
        expect(arabic!.rtl).toBe(true);
        expect(english!.rtl).toBe(false);
        const baselines = textBaselines(arabic!, arabic!.frame.yMm, arabic!.frame.hMm);
        const inkBottom =
          baselines[baselines.length - 1]! + ptToMm(arabic!.sizePt) * CAIRO_INK_DESCENT_EM;
        const rule = shapes(elements).find((shape) => shape.name === 'Name lockup rule');
        const below = rule ? rule.frame.yMm : english!.frame.yMm;
        expect(inkBottom, `${widthMm}x${heightMm}`).toBeLessThanOrEqual(below + EPSILON);
        if (rule) {
          expect(rule.frame.yMm + rule.frame.hMm).toBeLessThanOrEqual(english!.frame.yMm + EPSILON);
        }
      }
    },
  );

  it("reserves at least Cairo's measured descender depth", () => {
    expect(CAIRO_INK_DESCENT_EM).toBeGreaterThanOrEqual(0.45);
  });

  it.each(cases)('crops the $id ($language) preview card to its artwork', ({ id, language }) => {
    const data = badgePreviewData(id, language);
    expect(data.size.widthMm).toBeGreaterThan(0);
    expect(data.size.heightMm).toBeGreaterThan(0);
    const card = {
      xMm: 0,
      yMm: 0,
      wMm: data.size.widthMm,
      hMm: data.size.heightMm,
    };
    for (const element of data.elements) {
      expect(inside(element.frame, card)).toBe(true);
    }
    const margin = Math.min(...data.elements.map((element) => element.frame.xMm));
    expect(margin).toBeGreaterThan(0);
    expect(margin).toBeLessThan(data.size.widthMm * 0.1);
  });
});

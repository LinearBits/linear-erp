import { describe, expect, it } from 'vitest';
import {
  PROMO_TEMPLATES,
  getTemplate,
  type TemplateSizeContext,
  type TemplateTheme,
} from '@linearbits/label-templates';
import { getLabelSize } from '../catalog/sizes';
import { TEMPLATE_SAMPLE_PRODUCT } from '../components/label/TemplatePreview';
import { resolveLabel } from '../lib/labelRender';
import { baselineInLineBox, textBaselines } from '../lib/textLayout';
import { approximateMeasurer } from '../lib/textMeasure';
import { ptToMm } from '../lib/units';
import { DEFAULT_SETTINGS } from '../store/defaults';
import type { ProjectSettings, ResolvedTextPrimitive, TextElement } from '../lib/types';
import { instantiateTemplate, templateSampleProduct } from './instantiate';

const EASTERN_DIGIT = /[٠-٩]/;
const WESTERN_DIGIT = /[0-9]/;

/** Copy that renders as Arabic: Arabic letters, or the Arabic product name. */
const isArabicCopy = (content: string) => /[؀-ۿ]/.test(content) || content.includes('{nameAr}');

/** Western-digit percentages, and the Eastern digits an Arabic line prints. */
const SEEDED: Record<string, { latin: string; eastern?: string | undefined }> = {
  'promo-discount-smile': { latin: '40' },
  'promo-discount-leaderboard': { latin: '40' },
  'promo-discount-tower': { latin: '40' },
  'promo-spice-split': { latin: '50', eastern: '٥٠' },
};

const settings: ProjectSettings = {
  currency: 'EGP',
  locale: 'ar-EG',
  showUnitPrice: false,
  unitPriceBasis: 'kg',
  charmEnding: 'none',
};

describe('promo template pack', () => {
  it('opens every promo on a social stock size', () => {
    for (const template of PROMO_TEMPLATES) {
      expect(getLabelSize(template.defaultSizeId)?.category, template.id).toBe('social');
    }
  });

  it.each(Object.entries(SEEDED))('%s prints its sample discount', (id, expected) => {
    const template = getTemplate(id);
    const sizeDef = getLabelSize(template.defaultSizeId);
    const sample = templateSampleProduct(template, settings.currency);
    if (!sizeDef || !sample) throw new Error(`${id} needs a size and sample`);
    const data = instantiateTemplate({
      template,
      size: {
        widthMm: sizeDef.widthMm,
        heightMm: sizeDef.heightMm,
        sizeId: sizeDef.id,
      },
    });
    const resolved = resolveLabel(
      data,
      { id: 'sample', ...sample },
      { settings, measurer: approximateMeasurer },
    );
    const textOf = (elementId: string) =>
      resolved.primitives
        .filter(
          (primitive): primitive is ResolvedTextPrimitive =>
            primitive.kind === 'text' && primitive.elementId === elementId,
        )
        .flatMap((primitive) =>
          primitive.lines.map((line) => line.runs.map((run) => run.text).join('')),
        )
        .join(' ');

    const percentTexts = data.elements.filter(
      (element): element is TextElement =>
        element.type === 'text' && element.content.includes('{pctOff}'),
    );
    const latin = percentTexts.filter((e) => !isArabicCopy(e.content));
    const arabic = percentTexts.filter((e) => isArabicCopy(e.content));
    expect(latin.length).toBeGreaterThan(0);
    for (const element of latin) {
      const printed = textOf(element.id);
      expect(printed).toContain(expected.latin);
      expect(EASTERN_DIGIT.test(printed), printed).toBe(false);
    }
    expect(arabic.length > 0).toBe(expected.eastern !== undefined);
    for (const element of arabic) {
      const printed = textOf(element.id);
      expect(printed).toContain(expected.eastern);
      expect(WESTERN_DIGIT.test(printed), printed).toBe(false);
    }

    if (id === 'promo-discount-smile') {
      const footer = data.elements.find(
        (element): element is TextElement =>
          element.type === 'text' && element.content.includes('{nameAr}'),
      );
      expect(footer).toBeDefined();
      expect(textOf(footer?.id ?? '').replace(/\s+/g, ' ')).toBe('على الأرز البسمتي');
    }
  });

  it('prints the product name and discount on the star explosion', () => {
    const template = getTemplate('promo-star-explosion');
    const sizeDef = getLabelSize(template.defaultSizeId);
    if (!sizeDef) throw new Error('missing star size');
    const data = instantiateTemplate({
      template,
      size: {
        widthMm: sizeDef.widthMm,
        heightMm: sizeDef.heightMm,
        sizeId: sizeDef.id,
      },
    });
    const resolved = resolveLabel(
      data,
      { id: 'olive', name: 'Olive oil', price: 5000, oldPrice: 10000 },
      { settings, measurer: approximateMeasurer },
    );
    const textOf = (elementId: string) =>
      resolved.primitives
        .filter(
          (primitive): primitive is ResolvedTextPrimitive =>
            primitive.kind === 'text' && primitive.elementId === elementId,
        )
        .flatMap((primitive) =>
          primitive.lines.map((line) => line.runs.map((run) => run.text).join('')),
        )
        .join(' ');
    expect(textOf('name')).toBe('Olive oil');
    expect(textOf('offer')).toContain('50');
    expect(textOf('offer')).toContain('OFF');
    expect(EASTERN_DIGIT.test(textOf('offer'))).toBe(false);
  });
});

describe('promo-broken-prices', () => {
  const template = getTemplate('promo-broken-prices');

  /** Baseline of a one-line, middle-aligned text, as the canvas lays it out. */
  function baselineMm(text: TextElement): number {
    const emMm = ptToMm(text.style.sizePt);
    const { fontToken, lineHeight } = text.style;
    return (
      text.frame.yMm +
      (text.frame.hMm - emMm * lineHeight) / 2 +
      baselineInLineBox(fontToken, emMm, lineHeight)
    );
  }

  const textById = (size: TemplateSizeContext, id: string): TextElement => {
    const element = template.build(size, template.themes[0]!).elements.find((e) => e.id === id);
    if (!element || element.type !== 'text') throw new Error(`missing text ${id}`);
    return element;
  };

  it("stands the % on the 70's baseline", () => {
    for (const size of [
      { widthMm: 210, heightMm: 210 },
      { widthMm: 90, heightMm: 160 },
      { widthMm: 320, heightMm: 90 },
    ]) {
      const seventy = textById(size, 'discount');
      const percent = textById(size, 'percent');
      const emMm = ptToMm(seventy.style.sizePt);
      expect(Math.abs(baselineMm(percent) - baselineMm(seventy)) / emMm).toBeLessThan(0.02);
      expect(percent.style.sizePt / seventy.style.sizePt).toBeGreaterThan(0.6);
    }
  });
});

describe('promo-slanted-percent', () => {
  const PROMO_SLANTED_PERCENT = getTemplate('promo-slanted-percent');
  const MM_PER_PT = 25.4 / 72;
  /** Oswald's flat caps (5, F, %) rise this many ems above the baseline. */
  const OSWALD_CAP = 0.81;
  const SQUARE = { widthMm: 210, heightMm: 210 };
  const STORY = { widthMm: 180, heightMm: 320 };
  const BANNER = { widthMm: 320, heightMm: 90 };
  const SIZES: TemplateSizeContext[] = [
    SQUARE,
    { widthMm: 216, heightMm: 270 },
    STORY,
    { widthMm: 90, heightMm: 160 },
    { widthMm: 69, heightMm: 100 },
    { widthMm: 80, heightMm: 400 },
    { widthMm: 200, heightMm: 100 },
    { widthMm: 300, heightMm: 120 },
    BANNER,
    { widthMm: 400, heightMm: 80 },
  ];
  const LOCKUP_IDS = ['percent-value', 'percent-sign', 'off'];

  function textsOf(
    size: TemplateSizeContext,
    theme: TemplateTheme = PROMO_SLANTED_PERCENT.themes[0]!,
  ) {
    const texts = PROMO_SLANTED_PERCENT.build(size, theme).elements.filter(
      (element): element is TextElement => element.type === 'text',
    );
    return (id: string): TextElement => {
      const found = texts.find((element) => element.id === id);
      if (!found) throw new Error(`missing ${id}`);
      return found;
    };
  }

  function resolvedTexts(size: TemplateSizeContext, retype: Record<string, string> = {}) {
    const data = instantiateTemplate({
      template: PROMO_SLANTED_PERCENT,
      size: { ...size, sizeId: null },
    });
    data.elements = data.elements.map((element) =>
      element.type === 'text' && retype[element.id] !== undefined
        ? { ...element, content: retype[element.id]! }
        : element,
    );
    const { primitives } = resolveLabel(data, TEMPLATE_SAMPLE_PRODUCT, {
      settings: DEFAULT_SETTINGS,
      measurer: approximateMeasurer,
    });
    return (id: string): ResolvedTextPrimitive => {
      const found = primitives.find(
        (primitive): primitive is ResolvedTextPrimitive =>
          primitive.kind === 'text' && primitive.elementId === id,
      );
      if (!found) throw new Error(`missing ${id}`);
      return found;
    };
  }

  /** Baseline of a one-line text at its styled size, as the renderers place it. */
  function baseline(element: TextElement): number {
    const { fontToken, lineHeight, sizePt, valign } = element.style;
    const em = sizePt * MM_PER_PT;
    const above = baselineInLineBox(fontToken, em, lineHeight);
    const { yMm, hMm } = element.frame;
    if (valign === 'bottom') return yMm + hMm - em * lineHeight + above;
    if (valign === 'top') return yMm + above;
    return yMm + (hMm - em * lineHeight) / 2 + above;
  }

  function resolvedBaseline(primitive: ResolvedTextPrimitive): number {
    return textBaselines(primitive, primitive.frame.yMm, primitive.frame.hMm)[0]!;
  }

  it.each(SIZES)(
    "sets OFF on the 25's baseline and the % caps on the 5's on $widthMm×$heightMm",
    (size) => {
      const text = textsOf(size);
      const [value, sign, off] = LOCKUP_IDS.map(text);
      const em = value!.style.sizePt * MM_PER_PT;
      const cap = (element: TextElement) =>
        baseline(element) - OSWALD_CAP * element.style.sizePt * MM_PER_PT;
      expect(Math.abs(baseline(off!) - baseline(value!))).toBeLessThan(0.002 * em);
      expect(Math.abs(cap(sign!) - cap(value!))).toBeLessThan(0.002 * em);
    },
  );

  it('keeps the gutter edges and baselines when the lockup is retyped longer', () => {
    const before = resolvedTexts(SQUARE);
    const after = resolvedTexts(SQUARE, {
      'percent-value': '1000',
      off: 'SALE!',
    });
    for (const id of ['percent-value', 'off']) {
      const [was, now] = [before(id), after(id)];
      expect(now.sizePt, id).toBeLessThan(was.sizePt);
      expect(now.lines, id).toHaveLength(1);
      expect(now.lines[0]!.widthMm, id).toBeLessThanOrEqual(now.frame.wMm);
      expect(now.frame, id).toEqual(was.frame);
      expect(Math.abs(resolvedBaseline(now) - resolvedBaseline(was)), id).toBeLessThan(
        0.05 * ptToMm(was.sizePt),
      );
    }
  });

  it.each([SQUARE, STORY, BANNER])(
    'fits a longer retyped headline inside its frame on $widthMm×$heightMm',
    (size) => {
      const styled = textsOf(size)('headline').style.sizePt;
      const headline = resolvedTexts(size, {
        headline: 'خصومات نهاية الموسم',
      })('headline');
      const block = headline.lines.length * ptToMm(headline.sizePt) * headline.lineHeight;
      expect(headline.lines.length).toBeLessThanOrEqual(2);
      expect(block).toBeLessThanOrEqual(headline.frame.hMm + 0.01);
      for (const line of headline.lines) {
        expect(line.widthMm).toBeLessThanOrEqual(headline.frame.wMm + 0.01);
      }
      expect(headline.sizePt).toBeGreaterThan(0.6 * styled);
    },
  );
});

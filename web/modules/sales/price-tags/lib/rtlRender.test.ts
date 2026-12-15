import { describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';
import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { jsPDF, type TextOptionsLight } from 'jspdf';
import type {
  LabelData,
  PriceElement,
  PriceStyle,
  Product,
  ProjectSettings,
  ResolvedLabel,
  ResolvedTextPrimitive,
  TextElement,
} from '../types';
import { LabelCanvas } from '../components/label/LabelCanvas';
import { DEFAULT_PRICE_STYLE, DEFAULT_TEXT_STYLE } from './elementFactory';
import { pdfFontStyle } from './fontLoader';
import {
  containsArabic,
  getFont,
  inferTextDirection,
  pdfFontFileFor,
  resolveTextDirection,
} from './fonts';
import { resolveLabel } from './labelRender';
import { collectFontTokens, drawLabel } from './pdfExport';
import { labelToSvg } from './svgExport';
import { approximateMeasurer } from './textMeasure';

const settings: ProjectSettings = {
  currency: 'EGP',
  locale: 'ar-EG',
  showUnitPrice: true,
  unitPriceBasis: 'kg',
  charmEnding: 'none',
};

const product: Product = {
  id: 'arabic-product',
  name: 'Roasted coffee',
  nameAr: 'قهوة عربية فاخرة',
  price: 4999,
  oldPrice: 6999,
};

function resolveText(
  content: string,
  stylePatch: Partial<TextElement['style']> = {},
): { primitive: ResolvedTextPrimitive; svg: string } {
  const element: TextElement = {
    id: 'headline',
    type: 'text',
    frame: { xMm: 5, yMm: 4, wMm: 60, hMm: 18 },
    content,
    style: { ...DEFAULT_TEXT_STYLE, ...stylePatch },
  };
  const label: LabelData = {
    name: 'Arabic label',
    templateId: null,
    size: { widthMm: 70, heightMm: 30, sizeId: null },
    productId: product.id,
    background: { fill: '#ffffff' },
    elements: [element],
  };
  const resolved = resolveLabel(label, product, {
    settings,
    measurer: approximateMeasurer,
  });
  const primitive = resolved.primitives[0] as ResolvedTextPrimitive;
  return { primitive, svg: labelToSvg(resolved) };
}

describe('Arabic direction resolution', () => {
  it('uses the first strong letter for mixed-language content', () => {
    expect(inferTextDirection('50% خصم اليوم')).toBe('rtl');
    expect(inferTextDirection('SUMMER خصم')).toBe('ltr');
    expect(resolveTextDirection('English', true)).toBe('rtl');
    expect(containsArabic('عرض \u{1EE00}')).toBe(true);
  });

  it('automatically uses Cairo, RTL, and right alignment for Arabic text', () => {
    const { primitive } = resolveText('{nameAr}');

    expect(primitive.fontToken).toBe('cairo');
    expect(primitive.rtl).toBe(true);
    expect(primitive.align).toBe('right');
    expect(
      collectFontTokens([
        {
          widthMm: 70,
          heightMm: 30,
          background: { fill: '#ffffff' },
          primitives: [primitive],
          warnings: [],
        },
      ]),
    ).toEqual(['cairo']);
    expect(getFont(primitive.fontToken).pdfFamily).toBe('Cairo');
  });

  it('keeps first-strong Latin content LTR while retaining Arabic glyph support', () => {
    const { primitive } = resolveText('SUMMER خصم');

    expect(primitive.fontToken).toBe('cairo');
    expect(primitive.rtl).toBe(false);
    expect(primitive.align).toBe('left');
  });

  it('respects an explicit LTR override', () => {
    const { primitive } = resolveText('{nameAr}', { rtl: false });

    expect(primitive.fontToken).toBe('cairo');
    expect(primitive.rtl).toBe(false);
    expect(primitive.align).toBe('left');
  });

  it('uses Eastern digits and postfixed Arabic currency in bound copy', () => {
    const discount = resolveText('خصم {pctOff}٪')
      .primitive.lines.flatMap((line) => line.runs)
      .map((run) => run.text)
      .join('');
    const savings = resolveText('وفّر {save}')
      .primitive.lines.flatMap((line) => line.runs)
      .map((run) => run.text)
      .join('');

    expect(discount).toBe('خصم ٢٨٪');
    expect(savings).toBe('وفّر ٢٠٫٠٠ ج.م');
  });
});

describe('Arabic SVG and PNG render source', () => {
  it('emits isolated RTL text with Arabic language and Cairo fallbacks', () => {
    const { svg } = resolveText('{nameAr}');

    expect(svg).toContain('font-family="&apos;Cairo&apos;');
    expect(svg).toContain('direction="rtl"');
    expect(svg).toContain('unicode-bidi="isolate"');
    expect(svg).toContain('lang="ar" xml:lang="ar"');
    expect(svg).toContain('text-anchor="start"');
    expect(svg).toContain('x="65"');
    expect(svg).toContain('قهوة عربية فاخرة');
  });
});

function resolvePrice(
  stylePatch: Partial<PriceStyle>,
  field: PriceElement['field'] = 'price',
): ResolvedLabel {
  const element: PriceElement = {
    id: 'price',
    type: 'price',
    field,
    frame: { xMm: 5, yMm: 4, wMm: 60, hMm: 18 },
    style: { ...DEFAULT_PRICE_STYLE, fontToken: 'cairo', ...stylePatch },
  };
  const label: LabelData = {
    name: 'Arabic price',
    templateId: null,
    size: { widthMm: 70, heightMm: 30, sizeId: null },
    productId: product.id,
    background: { fill: '#ffffff' },
    elements: [element],
  };
  return resolveLabel(
    label,
    { ...product, price: 7250, multiBuy: { qty: 3, price: 10000 } },
    { settings, measurer: approximateMeasurer },
  );
}

/** Each run's text and direction, left to right as the editor canvas lays them out. */
function canvasRuns(resolved: ResolvedLabel): Array<[string, string]> {
  const markup = renderToStaticMarkup(createElement(LabelCanvas, { resolved }));
  return [...markup.matchAll(/<span style="direction:(ltr|rtl)[^"]*">([^<]*)<\/span>/g)].map(
    ([, direction, text]): [string, string] => [text!, direction!],
  );
}

/**
 * Each run as the glyphs jsPDF wrote, in drawing order, with presentation forms
 * folded back to letters, plus the x each run was drawn at.
 */
function pdfRuns(resolved: ResolvedLabel): { glyphs: string[]; xs: number[] } {
  const doc = new jsPDF({ unit: 'mm', format: [70, 30] });
  const family = getFont('cairo').pdfFamily;
  const style = pdfFontStyle(700, false);
  const file = pdfFontFileFor('cairo', 700, false)!;
  doc.addFileToVFS(
    file.vfsName,
    readFileSync(`public/erp-apps/price-tags/fonts/${file.vfsName}`).toString('base64'),
  );
  doc.addFont(file.vfsName, family, style);

  const xs: number[] = [];
  const text = doc.text.bind(doc);
  doc.text = ((value: string, x: number, y: number, options?: TextOptionsLight) => {
    xs.push(x);
    return text(value, x, y, options);
  }) as jsPDF['text'];
  drawLabel(doc, resolved, 0, 0);

  doc.setFont(family, style);
  const { toUnicode } = (
    doc.getFont() as unknown as {
      metadata: { toUnicode: Record<number, number> };
    }
  ).metadata;
  const content = (doc.internal as unknown as { pages: string[][] }).pages[1]!.join('\n');
  const glyphs = [...content.matchAll(/<([0-9a-f]+)> Tj/g)].map(([, hex]) =>
    String.fromCharCode(
      ...(hex!.match(/.{4}/g) ?? []).map((id) => toUnicode[parseInt(id, 16)]!),
    ).normalize('NFKC'),
  );
  return { glyphs, xs };
}

describe('RTL price run order across renderers', () => {
  it('keeps Western cents right of the whole on the canvas, in SVG and in PDF', () => {
    const resolved = resolvePrice({
      rtl: true,
      arabicNumerals: false,
      centsStyle: 'superscript',
      currencyDisplay: 'none',
    });
    expect((resolved.primitives[0] as ResolvedTextPrimitive).rtl).toBe(true);

    expect(canvasRuns(resolved)).toEqual([
      ['72', 'ltr'],
      ['50', 'ltr'],
    ]);
    expect(labelToSvg(resolved)).toMatch(
      /<tspan direction="ltr" unicode-bidi="isolate"><tspan>72<\/tspan><tspan [^>]*>50<\/tspan><\/tspan><\/text>/,
    );
    const pdf = pdfRuns(resolved);
    expect(pdf.glyphs).toEqual(['72', '50']);
    expect(pdf.xs[0]).toBeLessThan(pdf.xs[1]!);
  });

  it('keeps an Arabic-numeral amount left to right with its currency on the left', () => {
    const resolved = resolvePrice({
      rtl: true,
      arabicNumerals: true,
      currencyPosition: 'after',
    });

    expect(canvasRuns(resolved)).toEqual([
      ['ج.م', 'rtl'],
      ['٧٢', 'ltr'],
      ['٥٠', 'ltr'],
    ]);
    expect(labelToSvg(resolved)).toMatch(
      /<tspan [^>]*direction="rtl" unicode-bidi="isolate">ج\.م<\/tspan><tspan direction="ltr" unicode-bidi="isolate"><tspan>٧٢<\/tspan><tspan [^>]*>٥٠<\/tspan><\/tspan><\/text>/,
    );
    // jsPDF writes glyphs left to right, so RTL text arrives reversed.
    const pdf = pdfRuns(resolved);
    expect(pdf.glyphs).toEqual(['م.ج', '٧٢', '٥٠']);
    expect(pdf.xs).toEqual([...pdf.xs].sort((a, b) => a - b));
  });

  it("turns an RTL suffix's leading space towards the amount in every renderer", () => {
    const resolved = resolvePrice(
      {
        rtl: true,
        arabicNumerals: true,
        currencyPosition: 'after',
        centsStyle: 'inline',
      },
      'multiBuyUnit',
    );

    expect(canvasRuns(resolved)).toEqual([
      [' للقطعة', 'rtl'],
      ['ج.م', 'rtl'],
      ['٣٣', 'ltr'],
      ['٫٣٣', 'ltr'],
    ]);
    expect(labelToSvg(resolved)).toMatch(
      /unicode-bidi="isolate"><tspan [^>]*direction="rtl" unicode-bidi="isolate"> للقطعة<\/tspan><tspan [^>]*direction="rtl" unicode-bidi="isolate">ج\.م<\/tspan><tspan direction="ltr" unicode-bidi="isolate"><tspan>٣٣<\/tspan><tspan>٫٣٣<\/tspan><\/tspan><\/text>/,
    );
    expect(pdfRuns(resolved).glyphs).toEqual(['ةعطقلل ', 'م.ج', '٣٣', '٫٣٣']);
  });
});

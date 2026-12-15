import { describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';
import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { jsPDF } from 'jspdf';
import type {
  FontToken,
  LabelData,
  LabelElement,
  PriceElement,
  Product,
  ProjectSettings,
  ResolvedLabel,
  ResolvedTextPrimitive,
  TextElement,
} from '../types';
import { LabelCanvas } from '../components/label/LabelCanvas';
import { DEFAULT_SETTINGS } from '../store/defaults';
import { DEFAULT_PRICE_STYLE, DEFAULT_TEXT_STYLE } from './elementFactory';
import { figureHeight, getFont } from './fonts';
import { formatHijriDate } from './dates';
import { elementPrintedText, resolveLabel } from './labelRender';
import { formatMoney, splitMoneyParts } from './pricing';
import { labelToSvg } from './svgExport';
import { approximateMeasurer } from './textMeasure';
import { ptToMm } from './units';

/** Characters an XML 1.0 document may not contain anywhere. */
const XML_FORBIDDEN =
  // eslint-disable-next-line no-control-regex -- the characters XML 1.0 forbids, which the test looks for.
  /[\u0000-\u0008\u000b\u000c\u000e-\u001f\ufffe\uffff]|[\ud800-\udbff](?![\udc00-\udfff])|(?<![\ud800-\udbff])[\udc00-\udfff]/;

const settings: ProjectSettings = { ...DEFAULT_SETTINGS };

const baseProduct: Product = {
  id: 'product',
  name: 'Roasted coffee',
  price: 4999,
};

function textElement(content: string, style: Partial<TextElement['style']> = {}): TextElement {
  return {
    id: 'copy',
    type: 'text',
    frame: { xMm: 4, yMm: 4, wMm: 72, hMm: 20 },
    content,
    style: { ...DEFAULT_TEXT_STYLE, ...style },
  };
}

function priceElement(
  field: PriceElement['field'],
  style: Partial<PriceElement['style']> = {},
): PriceElement {
  return {
    id: 'price',
    type: 'price',
    field,
    frame: { xMm: 4, yMm: 26, wMm: 72, hMm: 20 },
    style: { ...DEFAULT_PRICE_STYLE, ...style },
  };
}

function labelOf(elements: LabelElement[]): LabelData {
  return {
    name: 'Text fixture',
    templateId: null,
    size: { widthMm: 80, heightMm: 50, sizeId: null },
    productId: 'product',
    background: { fill: '#ffffff' },
    elements,
  };
}

function resolve(
  elements: LabelElement[],
  product: Product | null = baseProduct,
  projectSettings: ProjectSettings = settings,
): ResolvedLabel {
  return resolveLabel(labelOf(elements), product, {
    settings: projectSettings,
    measurer: approximateMeasurer,
  });
}

function textOf(label: ResolvedLabel, elementId: string): string[] {
  return label.primitives
    .filter(
      (primitive): primitive is ResolvedTextPrimitive =>
        primitive.kind === 'text' && primitive.elementId === elementId,
    )
    .flatMap((primitive) =>
      primitive.lines.map((line) => line.runs.map((run) => run.text).join('')),
    );
}

describe('control characters in product data', () => {
  const dirty: Product = {
    ...baseProduct,
    name: 'Pre\x1forder\x08 now\x00\x85',
    multiBuy: { qty: 2, price: 9000, label: 'Buy\t2\r\nsave\x07 \ud83d' },
  };
  const elements = [textElement('{name}'), priceElement('multiBuyPrice')];

  it('never reach a renderer, and single-line runs read breaks as spaces', () => {
    const resolved = resolve(elements, dirty);
    expect(textOf(resolved, 'copy')).toEqual(['Preorder now']);
    expect(textOf(resolved, 'price')).toEqual(['Buy 2 save ']);
    for (const element of elements) {
      expect(elementPrintedText(element, dirty, settings)).toBe(
        textOf(resolved, element.id).join(' '),
      );
    }
  });

  it('keeps the line breaks a text element wraps at', () => {
    const resolved = resolve([textElement('First line\r\nSecond\x1e line\rend\tof it')]);
    expect(textOf(resolved, 'copy')).toEqual(['First line', 'Second line end of it']);
  });

  it('leave the SVG the image export decodes well-formed', () => {
    const svg = labelToSvg(resolve(elements, dirty));
    expect(svg).not.toMatch(XML_FORBIDDEN);
    expect(svg).toContain('>Preorder now</tspan>');
  });

  it('are dropped by the SVG writer even when a primitive still carries one', () => {
    const resolved = resolve([textElement('Clean')]);
    const primitive = resolved.primitives[0] as ResolvedTextPrimitive;
    const svg = labelToSvg({
      ...resolved,
      primitives: [
        {
          ...primitive,
          color: '#111418\x01',
          lines: [
            {
              runs: [{ text: 'A\x00B\x0bC\udc00', scale: 1, riseP: 0 }],
              widthMm: 10,
            },
          ],
        },
      ],
    });
    expect(svg).not.toMatch(XML_FORBIDDEN);
    expect(svg).toContain('>ABC</tspan>');
    expect(svg).toContain('fill="#111418"');
  });
});

describe('uppercase prices', () => {
  const product: Product = {
    ...baseProduct,
    packQty: 500,
    unit: 'g',
    multiBuy: { qty: 3, price: 12000 },
  };
  const runsOf = (element: PriceElement) =>
    (resolve([element], product).primitives[0] as ResolvedTextPrimitive).lines[0]!.runs;

  it('sets the currency word and the suffix in capitals too', () => {
    const style = {
      uppercase: true,
      currencyDisplay: 'word' as const,
      currencyPosition: 'after' as const,
    };
    expect(runsOf(priceElement('price', style)).at(-1)?.text).toBe('POUNDS');
    expect(runsOf(priceElement('unitPrice', style)).at(-1)?.text).toBe('/KG');
    expect(runsOf(priceElement('multiBuyUnit', style)).at(-1)?.text).toBe(' EACH');
    expect(elementPrintedText(priceElement('unitPrice', style), product, settings)).toMatch(
      / POUNDS\/KG$/,
    );
  });

  it('leaves the affixes alone without it, and Arabic has no case', () => {
    expect(
      runsOf(priceElement('unitPrice', { currencyDisplay: 'word' })).map((run) => run.text),
    ).toEqual(['pounds', ' ', '99', '98', '/kg']);
    const arabic = runsOf(
      priceElement('multiBuyUnit', {
        uppercase: true,
        arabicNumerals: true,
        currencyDisplay: 'word',
      }),
    );
    expect(arabic[0]!.text).toBe('جنيه');
    expect(arabic.at(-1)?.text).toBe(' للقطعة');
  });
});

describe('tracking Arabic text', () => {
  const brand = 'دار الأناقة';
  const primitiveOf = (element: LabelElement, product = baseProduct) =>
    resolve([element], product).primitives[0] as ResolvedTextPrimitive;

  it('sets any text with Arabic in it untracked, as the screen draws it', () => {
    const tracked = primitiveOf(textElement(brand, { letterSpacing: 120 }));
    const plain = primitiveOf(textElement(brand, { letterSpacing: 0 }));
    expect(tracked.letterSpacing).toBe(0);
    expect(tracked.lines[0]!.widthMm).toBeCloseTo(plain.lines[0]!.widthMm, 9);
    expect(labelToSvg(resolve([textElement(brand, { letterSpacing: 120 })]))).not.toContain(
      'letter-spacing',
    );

    const mixed = primitiveOf(textElement(`SALE ${brand}`, { letterSpacing: 120 }));
    expect(mixed.letterSpacing).toBe(0);
  });

  it('keeps the tracking of Latin text', () => {
    const latin = primitiveOf(textElement('Summer edit', { letterSpacing: 120 }));
    expect(latin.letterSpacing).toBe(120);
    expect(labelToSvg(resolve([textElement('Summer edit', { letterSpacing: 120 })]))).toContain(
      'letter-spacing=',
    );
  });

  it('fits an Arabic price untracked', () => {
    const style = {
      arabicNumerals: true,
      currencyPosition: 'after' as const,
      autoFit: false,
    };
    const tracked = primitiveOf(priceElement('price', { ...style, letterSpacing: 200 }));
    const plain = primitiveOf(priceElement('price', style));
    expect(tracked.fontToken).toBe('cairo');
    expect(tracked.letterSpacing).toBe(0);
    expect(tracked.lines[0]!.widthMm).toBeCloseTo(plain.lines[0]!.widthMm, 9);
  });
});

describe('raised cents', () => {
  const faces: Array<{ token: FontToken; family: string; file: string }> = [
    { token: 'inter', family: 'Inter', file: 'Inter-Bold.ttf' },
    {
      token: 'archivo',
      family: 'ArchivoBlack',
      file: 'ArchivoBlack-Regular.ttf',
    },
    { token: 'oswald', family: 'Oswald', file: 'Oswald-Bold.ttf' },
    { token: 'cairo', family: 'Cairo', file: 'Cairo-Bold-PDF.ttf' },
  ];

  /** The face's own tables, read through jsPDF's TrueType parser. */
  function faceMetrics(family: string, file: string) {
    const doc = new jsPDF({ unit: 'mm' });
    doc.addFileToVFS(
      file,
      readFileSync(`public/erp-apps/price-tags/fonts/${file}`).toString('base64'),
    );
    doc.addFont(file, family, 'bold');
    doc.setFont(family, 'bold');
    const metadata = doc.getFont().metadata as unknown as {
      head: { unitsPerEm: number };
      os2: { capHeight: number };
      characterToGlyph(code: number): number;
      glyf: { glyphFor(id: number): { yMax: number } };
    };
    const em = metadata.head.unitsPerEm;
    const top = (character: string) =>
      metadata.glyf.glyphFor(metadata.characterToGlyph(character.charCodeAt(0))).yMax / em;
    return { capHeight: metadata.os2.capHeight / em, figureTop: top('5') };
  }

  it("take each face's cap height and figure height from its font file", () => {
    for (const { token, family, file } of faces) {
      const { capHeight, figureTop } = faceMetrics(family, file);
      expect(getFont(token).capHeight, token).toBeCloseTo(capHeight, 3);
      expect(figureHeight(token), token).toBeCloseTo(figureTop, 3);
    }
  });

  it('top out level with the whole number in every face', () => {
    for (const { token } of faces) {
      const primitive = resolve([priceElement('price', { fontToken: token, autoFit: false })])
        .primitives[0] as ResolvedTextPrimitive;
      const [whole, cents] = primitive.lines[0]!.runs.filter((run) => run.role === 'amount');
      const figures = figureHeight(token) * primitive.sizePt;
      expect(whole!.scale).toBe(1);
      expect(cents!.riseP + figures * cents!.scale, token).toBeCloseTo(figures, 9);
    }
  });

  it('follow the Cairo figures a price falls back to', () => {
    const primitive = resolve([
      priceElement('price', {
        fontToken: 'oswald',
        arabicNumerals: true,
        autoFit: false,
      }),
    ]).primitives[0] as ResolvedTextPrimitive;
    const cents = primitive.lines[0]!.runs.find((run) => run.riseP > 0);
    expect(primitive.fontToken).toBe('cairo');
    expect(cents?.riseP).toBeCloseTo(
      primitive.sizePt * (1 - DEFAULT_PRICE_STYLE.centsScale) * 0.66,
      9,
    );
  });
});

describe('formatted text the label faces can draw', () => {
  const french: ProjectSettings = {
    ...settings,
    currency: 'EUR',
    locale: 'fr-FR',
  };

  it('groups French thousands with a no-break space every face has', () => {
    expect(formatMoney(123450, 'EUR', { locale: 'fr-FR' })).toBe('€1\u00a0234,50');
    expect(splitMoneyParts(123450, 'EUR', { locale: 'fr-FR' }).whole).toBe('1\u00a0234');
    const primitive = resolve([priceElement('price')], { ...baseProduct, price: 123450 }, french)
      .primitives[0] as ResolvedTextPrimitive;
    expect(primitive.lines[0]!.runs.map((run) => run.text)).toEqual(['€', '1\u00a0234', '50']);
  });

  it('uses no thin space or modifier apostrophe in money or Hijri dates', () => {
    for (const locale of ['fr-FR', 'fr-CH', 'de-DE', 'en-EG', 'ar-EG']) {
      for (const arabicNumerals of [false, true]) {
        expect(formatMoney(123456789, 'EUR', { locale, arabicNumerals })).not.toMatch(
          /[\u2009\u202f\u02bb\u02bc]/,
        );
      }
    }
    const hijri = formatHijriDate('2026-10-10', 'en-EG');
    expect(hijri).not.toMatch(/[\u02bb\u02bc]/);
    expect(hijri).toContain('Rabi\u2018 II');
  });
});

function decorated(overrides: Partial<ResolvedTextPrimitive> = {}): ResolvedLabel {
  return {
    widthMm: 80,
    heightMm: 40,
    background: { fill: '#ffffff' },
    warnings: [],
    primitives: [
      {
        kind: 'text',
        elementId: 'was',
        frame: { xMm: 10, yMm: 5, wMm: 60, hMm: 30 },
        lines: [
          {
            runs: [
              { text: '69', scale: 1, riseP: 0, strikethrough: true },
              { text: '99', scale: 0.5, riseP: 6, strikethrough: true },
            ],
            widthMm: 24,
          },
        ],
        fontToken: 'archivo',
        weight: 700,
        italic: false,
        sizePt: 36,
        lineHeight: 1.1,
        color: '#d0021b',
        align: 'center',
        valign: 'middle',
        letterSpacing: 0,
        rtl: false,
        underline: false,
        opacity: 1,
        stroke: { color: '#ffffff', widthMm: 0.6 },
        ...overrides,
      },
    ],
  };
}

const canvasMarkup = (label: ResolvedLabel) =>
  renderToStaticMarkup(createElement(LabelCanvas, { resolved: label }));

describe('text decorations', () => {
  it('are plain bars in the text colour on the canvas, never skipping ink', () => {
    const struck = canvasMarkup(decorated());
    expect(
      struck.match(/text-decoration:line-through;text-decoration-color:#d0021b/g),
    ).toHaveLength(2);

    const underlined = canvasMarkup(
      decorated({
        underline: true,
        lines: [{ runs: [{ text: 'Typography', scale: 1, riseP: 0 }], widthMm: 40 }],
      }),
    );
    expect(underlined).toContain(
      'text-decoration:underline;text-decoration-color:#d0021b;text-decoration-skip-ink:none',
    );
    expect(canvasMarkup(decorated({ underline: false }))).not.toContain(
      'text-decoration:underline',
    );
  });

  it('strike outlined SVG text with a tspan that has no outline of its own', () => {
    const svg = labelToSvg(decorated());
    const struck = [
      ...svg.matchAll(
        /<tspan[^>]* text-decoration="line-through" stroke="none"><tspan stroke="#ffffff">(\d+)<\/tspan><\/tspan>/g,
      ),
    ].map((match) => match[1]);
    expect(struck).toEqual(['69', '99']);
    // The glyphs keep the outline the text element gives them.
    expect(svg).toMatch(/<text [^>]*stroke="#ffffff" stroke-width="0.6"/);

    const plain = labelToSvg(decorated({ stroke: undefined }));
    expect(plain).toMatch(/<tspan[^>]* text-decoration="line-through">69<\/tspan>/);
    expect(plain).not.toContain('stroke=');
  });

  it('underline SVG text with an unbroken bar under the glyphs', () => {
    const label = decorated({
      underline: true,
      align: 'right',
      lines: [{ runs: [{ text: 'Typography', scale: 1, riseP: 0 }], widthMm: 40 }],
    });
    const svg = labelToSvg(label);
    expect(svg).not.toContain('text-decoration="underline"');
    const bar = svg.match(
      /<rect x="([^"]+)" y="([^"]+)" width="([^"]+)" height="([^"]+)" fill="#d0021b"\/>/,
    );
    expect(bar).not.toBeNull();
    const [x, y, width, height] = bar!.slice(1).map(Number);
    const emMm = ptToMm(36);
    const baseline = Number(svg.match(/<text x="[^"]+" y="([^"]+)"/)![1]);
    expect(x).toBeCloseTo(70 - 40, 3);
    expect(width).toBe(40);
    expect(height).toBeCloseTo(emMm * 0.1, 3);
    expect(y! + height! / 2).toBeCloseTo(baseline + emMm * 0.1, 3);
    expect(svg.indexOf('<rect x=')).toBeLessThan(svg.indexOf('<text'));
  });
});

describe('barcode captions', () => {
  const resolved = resolve([
    {
      id: 'code',
      type: 'barcode',
      frame: { xMm: 20, yMm: 10, wMm: 40, hMm: 16 },
      symbology: 'CODE128',
      source: 'literal',
      literal: 'SALE  ITEM 1042 BLUE XL',
      showText: true,
      color: '#111418',
      background: '#ffffff',
      quietZone: true,
    },
  ]);

  it('stay on one line on the canvas, as the exports draw them', () => {
    expect(canvasMarkup(resolved)).toMatch(
      /<div style="[^"]*white-space:pre[^"]*">SALE {2}ITEM 1042 BLUE XL<\/div>/,
    );
  });

  it('fall back through the text stack and keep their spacing in SVG', () => {
    const svg = labelToSvg(resolved);
    const caption = svg.match(/<text [^>]*>SALE {2}ITEM 1042 BLUE XL<\/text>/);
    expect(caption).not.toBeNull();
    expect(caption![0]).toContain(
      `font-family="${getFont('inter').cssStack.replace(/'/g, '&apos;')}"`,
    );
    expect(caption![0]).toContain('xml:space="preserve"');
  });
});

describe('ligatures and contextual forms', () => {
  const latin = decorated({
    stroke: undefined,
    lines: [{ runs: [{ text: 'Office -> 10:30', scale: 1, riseP: 0 }], widthMm: 40 }],
  });
  const arabic = decorated({
    stroke: undefined,
    fontToken: 'cairo',
    rtl: true,
    lines: [{ runs: [{ text: 'على الله', scale: 1, riseP: 0 }], widthMm: 40 }],
  });

  it('are off for Latin text on the canvas and in SVG, which the PDF cannot draw', () => {
    expect(canvasMarkup(latin)).toContain('font-variant-ligatures:none');
    expect(labelToSvg(latin)).toMatch(/<text [^>]*style="font-variant-ligatures:none"/);
  });

  it('stay on for Arabic, whose shaping needs them', () => {
    expect(canvasMarkup(arabic)).not.toContain('font-variant-ligatures');
    const svg = labelToSvg(arabic);
    expect(svg).not.toContain('font-variant-ligatures');
    expect(svg).toMatch(/<text [^>]*lang="ar"/);
  });
});

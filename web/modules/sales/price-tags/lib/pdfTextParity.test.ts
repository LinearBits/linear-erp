import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { createAppRuntime } from '@/lib/runtime/createAppRuntime';
import type { AppRuntime } from '@/lib/runtime/appRuntimeTypes';
import { readFileSync } from 'node:fs';
import { jsPDF } from 'jspdf';
import type {
  FontToken,
  LabelData,
  LabelElement,
  Product,
  ProjectSettings,
  ResolvedLabel,
  ResolvedTextPrimitive,
} from './types';
import { DEFAULT_SETTINGS } from '../store/defaults';
import { DEFAULT_PRICE_STYLE, DEFAULT_TEXT_STYLE } from './elementFactory';
import { pdfFontStyle } from './fontLoader';
import { getFont, pdfFontFileFor } from './fonts';
import { resolveLabel } from './labelRender';
import {
  bindPdfBidiEngine,
  bindPdfKerning,
  drawLabel,
  labelDropsCharacters,
  pdfGlyphCheck,
} from './pdfExport';
import { approximateMeasurer } from './textMeasure';

const settings: ProjectSettings = { ...DEFAULT_SETTINGS };

function makeDoc(): jsPDF {
  return new jsPDF({ unit: 'mm', format: [100, 100], orientation: 'portrait' });
}

function registerFaces(doc: jsPDF, ...tokens: FontToken[]): void {
  for (const token of tokens) {
    const family = getFont(token).pdfFamily;
    for (const weight of [400, 700] as const) {
      for (const italic of [false, true]) {
        const file = pdfFontFileFor(token, weight, italic);
        if (!file) continue;
        doc.addFileToVFS(
          file.vfsName,
          readFileSync(`public/erp-apps/price-tags/fonts/${file.vfsName}`).toString('base64'),
        );
        doc.addFont(file.vfsName, family, pdfFontStyle(weight, italic));
      }
    }
  }
}

function pageContent(doc: jsPDF): string {
  const pages = (doc.internal as unknown as { pages: string[][] }).pages;
  return pages[1]!.join('\n');
}

interface TextObject {
  /** Origin in mm from the page's top-left. */
  x: number;
  y: number;
  /** Glyph ids, four hex digits each. */
  glyphs: string[];
}

function textObjects(doc: jsPDF): TextObject[] {
  const k = doc.internal.scaleFactor;
  const height = doc.internal.pageSize.getHeight();
  return [...pageContent(doc).matchAll(/^(\S+) (\S+) Td\n<([0-9a-f]*)> Tj$/gm)].map((match) => ({
    x: Number(match[1]) / k,
    y: height - Number(match[2]) / k,
    glyphs: match[3]!.match(/.{4}/g) ?? [],
  }));
}

function labelOf(elements: LabelElement[]): LabelData {
  return {
    name: 'PDF text fixture',
    templateId: null,
    size: { widthMm: 100, heightMm: 100, sizeId: null },
    productId: 'product',
    background: { fill: '#ffffff' },
    elements,
  };
}

function resolve(
  elements: LabelElement[],
  product: Product,
  projectSettings: ProjectSettings = settings,
): ResolvedLabel {
  return resolveLabel(labelOf(elements), product, {
    settings: projectSettings,
    measurer: approximateMeasurer,
  });
}

describe('PDF text from dirty product data', () => {
  it('draws the whole line a control character used to cut', () => {
    const product: Product = {
      id: 'product',
      name: 'Pre\x1forder\x08 now\x00',
      price: 4999,
      multiBuy: { qty: 2, price: 9000, label: 'Buy\t2\nsave\x07' },
    };
    const doc = makeDoc();
    registerFaces(doc, 'inter', 'archivo');
    drawLabel(
      doc,
      resolve(
        [
          {
            id: 'copy',
            type: 'text',
            frame: { xMm: 5, yMm: 5, wMm: 90, hMm: 20 },
            content: '{name}',
            style: { ...DEFAULT_TEXT_STYLE, sizePt: 24, autoFit: false },
          },
          {
            id: 'deal',
            type: 'price',
            field: 'multiBuyPrice',
            frame: { xMm: 5, yMm: 40, wMm: 90, hMm: 20 },
            style: { ...DEFAULT_PRICE_STYLE },
          },
        ],
        product,
      ),
      0,
      0,
    );
    expect(textObjects(doc).map((text) => text.glyphs.length)).toEqual([
      'Preorder now'.length,
      'Buy 2 save'.length,
    ]);
  });
});

describe('PDF tracking of Arabic text', () => {
  it('never spaces Arabic glyphs apart', () => {
    bindPdfBidiEngine(jsPDF);
    const doc = makeDoc();
    registerFaces(doc, 'cairo', 'inter');
    const product: Product = { id: 'product', name: 'Coat', price: 4999 };
    const text = (id: string, content: string, yMm: number): LabelElement => ({
      id,
      type: 'text',
      frame: { xMm: 5, yMm, wMm: 90, hMm: 20 },
      content,
      style: { ...DEFAULT_TEXT_STYLE, sizePt: 24, letterSpacing: 120 },
    });
    drawLabel(
      doc,
      resolve([text('arabic', 'دار الأناقة', 5), text('latin', 'Summer edit', 40)], product),
      0,
      0,
    );
    const tracking = [...pageContent(doc).matchAll(/^(\S+) Tc$/gm)].map(([, value]) =>
      Number(value),
    );
    // Only the Latin line is tracked: 0.12em of 24pt, in points.
    expect(tracking).toHaveLength(1);
    expect(tracking[0]).toBeCloseTo(24 * 0.12, 6);
  });
});

/** The face's advance for `text` at `sizePt`, in mm. */
function advance(
  doc: jsPDF,
  token: FontToken,
  weight: 400 | 700,
  sizePt: number,
  text: string,
): number {
  doc.setFont(getFont(token).pdfFamily, pdfFontStyle(weight, false));
  doc.setFontSize(sizePt);
  return doc.getTextWidth(text);
}

function glyphOf(doc: jsPDF, token: FontToken, character: string): string {
  doc.setFont(getFont(token).pdfFamily, 'normal');
  const metadata = doc.getFont().metadata as unknown as {
    characterToGlyph(code: number): number;
  };
  return metadata.characterToGlyph(character.charCodeAt(0)).toString(16).padStart(4, '0');
}

function centredLine(content: string, fontToken: FontToken): { doc: jsPDF; line: TextObject } {
  const doc = makeDoc();
  registerFaces(doc, fontToken);
  drawLabel(
    doc,
    resolve(
      [
        {
          id: 'copy',
          type: 'text',
          frame: { xMm: 10, yMm: 10, wMm: 80, hMm: 20 },
          content,
          style: {
            ...DEFAULT_TEXT_STYLE,
            fontToken,
            sizePt: 24,
            align: 'center',
            autoFit: false,
          },
        },
      ],
      { id: 'product', name: 'Coat', price: 4999 },
    ),
    0,
    0,
  );
  const [line, ...rest] = textObjects(doc);
  expect(rest).toEqual([]);
  return { doc, line: line! };
}

describe('PDF characters the face lacks', () => {
  it('prints a French price of a thousand or more tight and centered', () => {
    const doc = makeDoc();
    registerFaces(doc, 'archivo');
    const style = { ...DEFAULT_PRICE_STYLE, sizePt: 30, autoFit: false };
    drawLabel(
      doc,
      resolve(
        [
          {
            id: 'price',
            type: 'price',
            field: 'price',
            frame: { xMm: 5, yMm: 20, wMm: 90, hMm: 30 },
            style,
          },
        ],
        { id: 'product', name: 'Coat', price: 123450 },
        { ...settings, currency: 'EUR', locale: 'fr-FR' },
      ),
      0,
      0,
    );
    const [symbol, whole, cents, ...rest] = textObjects(doc);
    expect(rest).toEqual([]);
    expect(whole!.glyphs).toHaveLength(5);
    expect(whole!.glyphs[1]).toBe(glyphOf(doc, 'archivo', '\u00a0'));

    const wholeMm = advance(doc, 'archivo', 700, 30, '1\u00a0234');
    expect(cents!.x - whole!.x).toBeCloseTo(wholeMm, 6);
    const centsMm = advance(doc, 'archivo', 700, 30 * style.centsScale, '50');
    const left = symbol!.x - 5;
    const right = 95 - (cents!.x + centsMm);
    expect(left).toBeCloseTo(right, 6);
  });

  it('draws a soft-hyphenated word whole, centered by what it draws', () => {
    const { doc, line } = centredLine('Pre\u00adorder now', 'inter');
    expect(line.glyphs).toHaveLength('Preorder now'.length);
    const width = advance(doc, 'inter', 400, 24, 'Preorder now');
    expect(line.x).toBeCloseTo(50 - width / 2, 6);
  });

  it('drops emoji and symbols the face lacks before centring the line', () => {
    const { doc, line } = centredLine('\ud83d\udd25 Hot deal \u2605', 'oswald');
    expect(line.glyphs).toHaveLength(' Hot deal '.length);
    const width = advance(doc, 'oswald', 400, 24, ' Hot deal ');
    expect(line.x).toBeCloseTo(50 - width / 2, 6);
  });

  it('sets a space the face lacks as a plain one', () => {
    // A deal label reaches the PDF as typed; wrapping would respace it.
    const doc = makeDoc();
    registerFaces(doc, 'archivo');
    drawLabel(
      doc,
      resolve(
        [
          {
            id: 'deal',
            type: 'price',
            field: 'multiBuyPrice',
            frame: { xMm: 5, yMm: 20, wMm: 90, hMm: 30 },
            style: { ...DEFAULT_PRICE_STYLE, autoFit: false },
          },
        ],
        {
          id: 'product',
          name: 'Coat',
          price: 4999,
          multiBuy: { qty: 2, price: 9000, label: '2 for 10\u2009kg' },
        },
      ),
      0,
      0,
    );
    const [line, ...rest] = textObjects(doc);
    expect(rest).toEqual([]);
    expect(line!.glyphs).toHaveLength('2 for 10 kg'.length);
    expect(line!.glyphs[8]).toBe(glyphOf(doc, 'archivo', ' '));
  });
});

describe("the export's check for characters a PDF drops", () => {
  const product: Product = { id: 'product', name: 'Rice', price: 4999 };
  const copy = (content: string, fontToken: FontToken = 'inter', italic = false): ResolvedLabel =>
    resolve(
      [
        {
          id: 'copy',
          type: 'text',
          frame: { xMm: 5, yMm: 5, wMm: 90, hMm: 20 },
          content,
          style: {
            ...DEFAULT_TEXT_STYLE,
            fontToken,
            italic,
            sizePt: 24,
            autoFit: false,
          },
        },
      ],
      product,
    );

  it('flags emoji and symbols the face lacks', () => {
    const doc = makeDoc();
    registerFaces(doc, 'inter', 'oswald');
    expect(labelDropsCharacters(doc, copy('\ud83d\udd25 Hot deal'))).toBe(true);
    expect(labelDropsCharacters(doc, copy('Hot deal \u2605', 'oswald'))).toBe(true);
    expect(labelDropsCharacters(doc, copy('Hot deal', 'oswald', true))).toBe(false);
    expect(labelDropsCharacters(doc, copy('Basmati Rice 1kg'))).toBe(false);
  });

  it('ignores what never shows: soft hyphens, joiners and odd spaces', () => {
    const doc = makeDoc();
    registerFaces(doc, 'inter');
    for (const text of [
      'Pre\u00adorder now',
      'Hot\u200ddeal\u200c',
      'Deal\ufe0f today',
      '1\u202f000\u2009items\u3000now',
    ])
      expect(labelDropsCharacters(doc, copy(text)), text).toBe(false);
  });

  it('checks Arabic in the Cairo face it prints with', () => {
    const doc = makeDoc();
    registerFaces(doc, 'cairo', 'inter');
    expect(labelDropsCharacters(doc, copy('عروض الأسبوع ٢٠٪'))).toBe(false);
    expect(labelDropsCharacters(doc, copy('عروض \ud83d\udd25'))).toBe(true);
  });

  it("counts nothing for faces the document hasn't loaded", () => {
    expect(labelDropsCharacters(makeDoc(), copy('\ud83d\udd25'))).toBe(false);
  });

  it('loads the faces a batch prints with before checking it', async () => {
    const requested: string[] = [];
    const realFetch = globalThis.fetch;
    globalThis.fetch = (async (input: RequestInfo | URL) => {
      requested.push(String(input));
      return new Response(readFileSync(`public${String(input)}`));
    }) as typeof fetch;
    try {
      const labels = [
        copy('Plain'),
        copy('Fire \ud83d\udd25', 'oswald'),
        copy('Rice \ud83c\udf5a'),
      ];
      const drops = await pdfGlyphCheck(labels);
      expect(labels.map(drops)).toEqual([false, true, true]);
      expect(requested).toContain('/erp-apps/price-tags/fonts/Oswald-Regular.ttf');
      expect(requested.some((path) => path.includes('Cairo'))).toBe(false);
    } finally {
      globalThis.fetch = realFetch;
    }
  });
});

function obliqueLabel(overrides: Partial<ResolvedTextPrimitive>): ResolvedLabel {
  return {
    widthMm: 100,
    heightMm: 100,
    background: { fill: '#ffffff' },
    warnings: [],
    primitives: [
      {
        kind: 'text',
        elementId: 'was',
        frame: { xMm: 10, yMm: 10, wMm: 80, hMm: 30 },
        lines: [
          {
            runs: [{ text: '69', scale: 1, riseP: 0, strikethrough: true }],
            widthMm: 20,
          },
        ],
        fontToken: 'oswald',
        weight: 700,
        italic: true,
        sizePt: 40,
        lineHeight: 1.2,
        color: '#111418',
        align: 'center',
        valign: 'middle',
        letterSpacing: 0,
        rtl: false,
        underline: false,
        opacity: 1,
        ...overrides,
      },
    ],
  };
}

describe('PDF synthesised italic', () => {
  it('slants by the quarter the browsers synthesise and keeps the strike upright', () => {
    const doc = makeDoc();
    registerFaces(doc, 'oswald');
    drawLabel(doc, obliqueLabel({}), 0, 0);
    const lines = pageContent(doc).split('\n');
    const shear = lines.findIndex((line) => line.endsWith(' cm'));
    expect(lines[shear]!.split(' ').slice(0, 4).map(Number)).toEqual([1, 0, 0.25, 1]);
    const restore = lines.indexOf('Q', shear);
    const moveTo = lines.findIndex((line) => line.endsWith(' m'));
    expect(moveTo).toBeGreaterThan(restore);

    const k = doc.internal.scaleFactor;
    const [text] = textObjects(doc);
    const [x1, y1] = lines[moveTo]!.split(' ').map(Number);
    const [x2, y2] = lines[moveTo + 1]!.split(' ').map(Number);
    expect(lines[moveTo + 1]).toMatch(/ l$/);
    expect(x1! / k).toBeCloseTo(text!.x, 6);
    expect((x2! - x1!) / k).toBeCloseTo(advance(doc, 'oswald', 700, 40, '69'), 6);
    expect(y2).toBe(y1);
    const emMm = (40 * 25.4) / 72;
    expect(100 - y1! / k).toBeCloseTo(text!.y - (emMm * getFont('oswald').ascent) / 3, 6);
  });
});

describe('PDF underline', () => {
  it('draws under the glyphs, as CSS paints it', () => {
    const doc = makeDoc();
    registerFaces(doc, 'inter');
    drawLabel(
      doc,
      obliqueLabel({
        fontToken: 'inter',
        italic: false,
        underline: true,
        lines: [{ runs: [{ text: 'Typography', scale: 1, riseP: 0 }], widthMm: 40 }],
      }),
      0,
      0,
    );
    const content = pageContent(doc);
    const underline = content.search(/ m$/m);
    expect(underline).toBeGreaterThan(-1);
    expect(underline).toBeLessThan(content.indexOf('BT'));
  });
});

/** A text object shown with a TJ array: its glyph groups and the kerns between. */
interface KernedText {
  x: number;
  y: number;
  groups: string[][];
  /** TJ adjustments, thousandths of an em. */
  adjustments: number[];
}

function kernedTexts(doc: jsPDF): KernedText[] {
  const k = doc.internal.scaleFactor;
  const height = doc.internal.pageSize.getHeight();
  return [...pageContent(doc).matchAll(/^(\S+) (\S+) Td\n\[(.*)\] TJ$/gm)].map((match) => {
    const tokens = match[3]!.match(/<[0-9a-f]*>|-?[\d.]+/g) ?? [];
    return {
      x: Number(match[1]) / k,
      y: height - Number(match[2]) / k,
      groups: tokens
        .filter((token) => token.startsWith('<'))
        .map((token) => token.slice(1, -1).match(/.{4}/g) ?? []),
      adjustments: tokens.filter((token) => !token.startsWith('<')).map(Number),
    };
  });
}

describe('PDF kerning', () => {
  let runtime: AppRuntime;
  beforeEach(() => {
    runtime = createAppRuntime();
  });
  afterEach(() => bindPdfKerning(undefined, runtime));

  const TABLE: Record<string, number> = { TO: -0.05, AY: -0.07, AL: -0.04 };
  const kerning = (left: string, right: string) => TABLE[left + right] ?? 0;

  function today(overrides: Partial<ResolvedTextPrimitive> = {}) {
    return obliqueLabel({
      fontToken: 'inter',
      italic: false,
      sizePt: 40,
      lines: [{ runs: [{ text: 'TODAY', scale: 1, riseP: 0 }], widthMm: 30 }],
      ...overrides,
    });
  }

  it('moves each kerned pair as the screen does, in one text object, and centers the kerned line', () => {
    bindPdfKerning(kerning, runtime);
    const doc = makeDoc();
    registerFaces(doc, 'inter');
    drawLabel(doc, today(), 0, 0, undefined, runtime);
    expect(textObjects(doc)).toEqual([]);
    const [shown, ...rest] = kernedTexts(doc);
    expect(rest).toEqual([]);
    expect(shown!.groups.map((group) => group.length)).toEqual([1, 3, 1]);
    expect(shown!.adjustments).toEqual([50, 70]);

    const emMm = (40 * 25.4) / 72;
    const width = advance(doc, 'inter', 700, 40, 'TODAY');
    expect(shown!.x).toBeCloseTo(50 - (width - 0.12 * emMm) / 2, 6);

    // The same glyphs in the same order as the unkerned string.
    bindPdfKerning(null, runtime);
    const plain = makeDoc();
    registerFaces(plain, 'inter');
    drawLabel(plain, today(), 0, 0, undefined, runtime);
    const [whole, ...others] = textObjects(plain);
    expect(others).toEqual([]);
    expect(kernedTexts(plain)).toEqual([]);
    expect(shown!.groups.flat()).toEqual(whole!.glyphs);
    expect(whole!.x).toBeCloseTo(50 - width / 2, 6);
  });

  it('tracks, outlines, shears, shadows and strikes a kerned run as before', () => {
    bindPdfKerning(kerning, runtime);
    const doc = makeDoc();
    registerFaces(doc, 'oswald');
    drawLabel(
      doc,
      today({
        fontToken: 'oswald',
        italic: true,
        letterSpacing: 100,
        stroke: { color: '#ffffff', widthMm: 0.5 },
        shadow: { dxMm: 0.5, dyMm: 0.5, blurMm: 0, color: '#000000' },
        lines: [
          {
            runs: [{ text: 'TODAY', scale: 1, riseP: 0, strikethrough: true }],
            widthMm: 30,
          },
        ],
      }),
      0,
      0,
      undefined,
      runtime,
    );
    const content = pageContent(doc);
    const blocks = [...content.matchAll(/BT\n([\s\S]*?)\nET/g)].map((match) => match[1]);
    // A shadow pass and the fill pass, each stroking under filling.
    expect(blocks).toHaveLength(4);
    const k = doc.internal.scaleFactor;
    const emMm = (40 * 25.4) / 72;
    const tracking = emMm * 0.1;
    for (const block of blocks) {
      expect(block).toMatch(/\] TJ$/);
      expect(Number(block!.match(/^(\S+) Tc$/m)?.[1]) / k).toBeCloseTo(tracking, 6);
    }
    expect(blocks.filter((block) => /^1 Tr$/m.test(block!))).toHaveLength(2);
    const shown = kernedTexts(doc);
    // Shadow outline and fill, then the outline and fill, each pair in step.
    expect(shown[1]!.x).toBeCloseTo(shown[0]!.x, 6);
    expect(shown[3]!.x).toBeCloseTo(shown[2]!.x, 6);
    expect(shown[0]!.x - shown[2]!.x).toBeCloseTo(0.5, 6);

    // Every text object sits inside the shear.
    const lines = content.split('\n');
    let sheared = false;
    for (const line of lines) {
      if (line.endsWith(' cm')) sheared = true;
      if (line === 'Q') sheared = false;
      if (line === 'BT') expect(sheared).toBe(true);
    }

    // The strike spans the kerned, tracked run.
    const width = advance(doc, 'oswald', 700, 40, 'TODAY');
    const runMm = width + 5 * tracking - 0.12 * emMm;
    const strike = lines.map((line) => line.endsWith(' m')).lastIndexOf(true);
    const [x1] = lines[strike]!.split(' ').map(Number);
    const [x2] = lines[strike + 1]!.split(' ').map(Number);
    expect((x2! - x1!) / k).toBeCloseTo(runMm, 6);
    expect(x1! / k).toBeCloseTo(shown[3]!.x, 6);
    expect(shown[3]!.x).toBeCloseTo(50 - runMm / 2, 6);
  });

  it('leaves Arabic and right-to-left runs to their own shaping', () => {
    bindPdfBidiEngine(jsPDF, runtime);
    bindPdfKerning(() => -0.05, runtime);
    const doc = makeDoc();
    registerFaces(doc, 'cairo', 'inter');
    drawLabel(
      doc,
      today({
        fontToken: 'cairo',
        rtl: true,
        align: 'right',
        lines: [{ runs: [{ text: 'عرض خاص', scale: 1, riseP: 0 }], widthMm: 30 }],
      }),
      0,
      0,
      undefined,
      runtime,
    );
    drawLabel(doc, today({ rtl: true }), 0, 30, undefined, runtime);
    expect(textObjects(doc)).toHaveLength(2);
    expect(kernedTexts(doc)).toEqual([]);
  });

  it('kerns a barcode caption and centers the kerned row', () => {
    bindPdfKerning(kerning, runtime);
    const doc = makeDoc();
    registerFaces(doc, 'inter');
    drawLabel(
      doc,
      {
        widthMm: 100,
        heightMm: 100,
        background: { fill: '#ffffff' },
        warnings: [],
        primitives: [
          {
            kind: 'modules',
            elementId: 'code',
            frame: { xMm: 20, yMm: 20, wMm: 60, hMm: 20 },
            rects: [],
            color: '#111418',
            background: '#ffffff',
            opacity: 1,
            caption: {
              text: 'SALE',
              yMm: 36,
              sizePt: 9,
              fontToken: 'inter',
            },
          },
        ],
      },
      0,
      0,
      undefined,
      runtime,
    );
    const [shown, ...rest] = kernedTexts(doc);
    expect(rest).toEqual([]);
    expect(shown!.groups.map((group) => group.length)).toEqual([2, 2]);
    expect(shown!.adjustments).toEqual([40]);
    const emMm = (9 * 25.4) / 72;
    const rowMm = advance(doc, 'inter', 400, 9, 'SALE') + 4 * emMm * 0.12 - 0.04 * emMm;
    expect(shown!.x).toBeCloseTo(50 - rowMm / 2, 6);
  });
});

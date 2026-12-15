import { readFileSync } from 'node:fs';
import { jsPDF } from 'jspdf';
import { describe, expect, it } from 'vitest';
import { shapeCairoForPdf } from './arabicPdfShaping';

function codes(text: string): number[] {
  return Array.from(text, (ch) => ch.codePointAt(0)!);
}

/** Every UTF-16 unit of `text` must reach a real glyph: glyph 0 ends a jsPDF string. */
function missingGlyphs(doc: jsPDF, text: string): string[] {
  const metadata = (
    doc.getFont() as unknown as {
      metadata: { characterToGlyph(code: number): number };
    }
  ).metadata;
  return [...text]
    .filter((ch) => metadata.characterToGlyph(ch.charCodeAt(0)) === 0)
    .map((ch) => `U+${ch.charCodeAt(0).toString(16).toUpperCase()}`);
}

function cairoDoc(weight: 400 | 700): jsPDF {
  const doc = new jsPDF({ unit: 'mm', format: [100, 100] });
  const file = weight === 700 ? 'Cairo-Bold-PDF.ttf' : 'Cairo-Regular-PDF.ttf';
  doc.addFileToVFS(
    file,
    readFileSync(`public/erp-apps/price-tags/fonts/${file}`).toString('base64'),
  );
  doc.addFont(file, 'Cairo', weight === 700 ? 'bold' : 'normal');
  doc.setFont('Cairo', weight === 700 ? 'bold' : 'normal');
  return doc;
}

// Expected glyphs and anchors come from HarfBuzz shaping the screen's Cairo.
describe('Cairo PDF shaping', () => {
  it('joins letters into their positional forms', () => {
    expect(codes(shapeCairoForPdf('خصم ٥٠٪', 700).text)).toEqual([
      0xfea7, 0xfebc, 0xfee2, 0x20, 0x665, 0x660, 0x66a,
    ]);
    expect(codes(shapeCairoForPdf('ة ى ئ ؤ ء', 400).text)).toEqual([
      0xfe93, 0x20, 0xfeef, 0x20, 0xfe89, 0x20, 0xfe85, 0x20, 0xfe80,
    ]);
  });

  it("forms lam-alef and Cairo's own rlig ligatures", () => {
    expect(codes(shapeCairoForPdf('لا لأ لإ لآ', 400).text)).toEqual([
      0xfefb, 0x20, 0xfef7, 0x20, 0xfef9, 0x20, 0xfef5,
    ]);
    expect(codes(shapeCairoForPdf('على', 400).text)).toEqual([0xfecb, 0xfc86]);
    expect(codes(shapeCairoForPdf('تصل إلى 50%', 700).text)).toEqual([
      0xfe97, 0xfebc, 0xfede, 0x20, 0xfe87, 0xfc43, 0x20, 0x35, 0x30, 0x25,
    ]);
    // The Allah ligature has no codepoint of its own in Cairo.
    expect(shapeCairoForPdf('الله', 400).text).toHaveLength(1);
  });

  it('joins through tatweel and ZWJ', () => {
    expect(codes(shapeCairoForPdf('حـــتى', 400).text)).toEqual([
      0xfea3, 0x640, 0x640, 0x640, 0xfc74,
    ]);
    expect(codes(shapeCairoForPdf('\u200dب', 400).text)).toEqual([0x200d, 0xfe90]);
  });

  it('lifts marks out with their GPOS anchor offsets', () => {
    const regular = shapeCairoForPdf('جرّب', 400);
    expect(codes(regular.text)).toEqual([0xfe9f, 0xfeae, 0xfe8f]);
    expect(regular.marks).toEqual([{ base: 1, text: '\u0651', x: 0.036, y: 0.161 }]);
    expect(shapeCairoForPdf('جرّب', 700).marks[0]).toMatchObject({
      x: 0.061,
      y: 0.171,
    });

    const stacked = shapeCairoForPdf('مُحَمَّد', 400);
    expect(codes(stacked.text)).toEqual([0xfee3, 0xfea4, 0xfee4, 0xfeaa]);
    expect(stacked.marks.map((mark) => mark.base)).toEqual([0, 1, 2]);
    // Shadda and fatha fuse into one ccmp mark on the second meem.
    expect(stacked.marks[2]).toMatchObject({ x: 0.193, y: 0.161 });

    expect(shapeCairoForPdf('لَا', 400).marks).toEqual([
      { base: 0, text: '\u064e', x: 0.406, y: 0.241 },
    ]);
  });

  it('widens the glyph after a kerned pair', () => {
    const kerned = shapeCairoForPdf('في', 400).text;
    expect(kerned.codePointAt(0)).toBe(0xfed3);
    expect(kerned.codePointAt(1)).not.toBe(0xfef2);
    const regular = cairoDoc(400);
    regular.setFontSize(100);
    const plain = regular.getTextWidth('\ufed3\ufef2');
    expect(regular.getTextWidth(kerned)).toBeCloseTo(plain - ((100 * 25.4) / 72 / 1000) * 199, 6);
  });

  it('keeps the logical text each shaped glyph stands for', () => {
    const glyphText = (input: string): string[] => {
      const shaped = shapeCairoForPdf(input, 400);
      return Array.from(shaped.text, (ch) => shaped.toUnicode.get(ch.codePointAt(0)!) ?? ch);
    };
    expect(glyphText('إلى')).toEqual(['إ', 'لى']);
    expect(glyphText('كسرنا')).toEqual(['ك', 'سر', 'ن', 'ا']);
    expect(glyphText('الله')).toEqual(['الله']);
    expect(glyphText('خصم ٥٠٪')).toEqual(['خ', 'ص', 'م', ' ', '٥', '٠', '٪']);
    // The widened copy of a kerned glyph still stands for its own letter.
    expect(glyphText('في')).toEqual(['ف', 'ي']);

    const stacked = shapeCairoForPdf('مُحَمَّد', 400);
    const fused = stacked.marks[2]!.text.codePointAt(0)!;
    expect(stacked.toUnicode.get(fused)).toBe('َّ');
  });

  it('leaves Latin text untouched', () => {
    expect(shapeCairoForPdf('SALE 50% OFF', 700)).toEqual({
      text: 'SALE 50% OFF',
      marks: [],
      toUnicode: new Map(),
    });
  });

  it('only emits codepoints the PDF faces can draw', () => {
    const corpus = [
      'جرّب اللذّة تسوّق الآن',
      'مَرحَباً شُكراً مجاناً جداً حصرياً',
      'ٱلرَّحْمَٰنِ هٰذا عَلَىٰ سُكَّر',
      'حسن صنع في لين ريال سن ضن سئم',
      'مرحبا، كيف؟ أولاً؛ ثانياً! ج.م',
      'پیتزا گل چای ڤيتامين کتاب ٮ ٯ ۃ',
      'تصل إلى 50% ١٢٫٥٠ ١٬٠٠٠ \u200f \u200e \u2066x\u2069',
    ];
    for (const weight of [400, 700] as const) {
      const doc = cairoDoc(weight);
      for (const line of corpus) {
        const shaped = shapeCairoForPdf(line, weight);
        const drawn = shaped.text + shaped.marks.map((m) => m.text).join('');
        expect(missingGlyphs(doc, drawn), line).toEqual([]);
      }
    }
  });
});

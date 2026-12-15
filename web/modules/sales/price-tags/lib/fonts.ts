import type { FontToken, FontWeight } from '../types';

export interface FontFileRef {
  weight: FontWeight;
  italic: boolean;
  /** Served from public/erp-apps/price-tags/fonts — fetched only when exporting a PDF. */
  ttf: string;
  /** Name registered inside jsPDF's virtual file system. */
  vfsName: string;
}

export interface FontDef {
  token: FontToken;
  name: string;
  /** CSS font-family, matching the @font-face rules in fontFaces.css or @fontsource. */
  cssFamily: string;
  cssStack: string;
  /** Family name used with jsPDF setFont. */
  pdfFamily: string;
  script: 'latin' | 'arabic';
  supportsArabic: boolean;
  /** Cap height in ems, from the face's OS/2 table. */
  capHeight: number;
  /**
   * Top of the lining figures in ems, where the face sets them lower than its
   * capitals; the cap height otherwise. See figureHeight().
   */
  figureHeight?: number | undefined;
  /**
   * Ascent and descent in ems, from the hhea table of the faces the screen
   * draws with (their OS/2 typo metrics match). CSS centres ascent plus
   * descent in each line box, so exports need them to place baselines.
   */
  ascent: number;
  descent: number;
  files: FontFileRef[];
  /**
   * jsPDF cannot run OpenType shaping; it needs legacy Arabic presentation-form
   * codepoints in the cmap. When the screen font lacks them (Cairo does), PDF
   * export embeds these files instead: the same glyphs, with the cmap entries
   * scripts/build-pdf-arabic-fonts.py adds.
   */
  pdfFiles?: FontFileRef[] | undefined;
  description: string;
}

/** Where the TTF faces the PDF export embeds are served from. */
const FONT_FILE_BASE = '/erp-apps/price-tags/fonts/';

export const FONTS: Record<FontToken, FontDef> = {
  inter: {
    token: 'inter',
    name: 'Inter',
    cssFamily: 'PT Inter',
    cssStack: "'PT Inter', 'Inter', system-ui, -apple-system, 'Segoe UI', sans-serif",
    pdfFamily: 'Inter',
    script: 'latin',
    supportsArabic: false,
    capHeight: 1490 / 2048,
    ascent: 1984 / 2048,
    descent: 494 / 2048,
    files: [
      {
        weight: 400,
        italic: false,
        ttf: `${FONT_FILE_BASE}Inter-Regular.ttf`,
        vfsName: 'Inter-Regular.ttf',
      },
      {
        weight: 700,
        italic: false,
        ttf: `${FONT_FILE_BASE}Inter-Bold.ttf`,
        vfsName: 'Inter-Bold.ttf',
      },
      {
        weight: 400,
        italic: true,
        ttf: `${FONT_FILE_BASE}Inter-Italic.ttf`,
        vfsName: 'Inter-Italic.ttf',
      },
      {
        weight: 700,
        italic: true,
        ttf: `${FONT_FILE_BASE}Inter-BoldItalic.ttf`,
        vfsName: 'Inter-BoldItalic.ttf',
      },
    ],
    description: 'Clean and highly legible. The safe default for product names.',
  },
  archivo: {
    token: 'archivo',
    name: 'Archivo Black',
    cssFamily: 'Archivo Black',
    cssStack: "'Archivo Black', 'Arial Black', Impact, sans-serif",
    pdfFamily: 'ArchivoBlack',
    script: 'latin',
    supportsArabic: false,
    capHeight: 0.688,
    ascent: 0.878,
    descent: 0.21,
    files: [
      {
        weight: 400,
        italic: false,
        ttf: `${FONT_FILE_BASE}ArchivoBlack-Regular.ttf`,
        vfsName: 'ArchivoBlack-Regular.ttf',
      },
      {
        weight: 700,
        italic: false,
        ttf: `${FONT_FILE_BASE}ArchivoBlack-Regular.ttf`,
        vfsName: 'ArchivoBlack-Regular.ttf',
      },
    ],
    description: 'Heavy and loud. Built for the big number on a promo tag.',
  },
  oswald: {
    token: 'oswald',
    name: 'Oswald',
    cssFamily: 'Oswald',
    cssStack: "'Oswald', 'Arial Narrow', sans-serif",
    pdfFamily: 'Oswald',
    script: 'latin',
    supportsArabic: false,
    capHeight: 0.81,
    ascent: 1.193,
    descent: 0.289,
    files: [
      {
        weight: 400,
        italic: false,
        ttf: `${FONT_FILE_BASE}Oswald-Regular.ttf`,
        vfsName: 'Oswald-Regular.ttf',
      },
      {
        weight: 700,
        italic: false,
        ttf: `${FONT_FILE_BASE}Oswald-Bold.ttf`,
        vfsName: 'Oswald-Bold.ttf',
      },
    ],
    description: 'Condensed. Fits long product names on narrow shelf labels.',
  },
  cairo: {
    token: 'cairo',
    name: 'Cairo',
    cssFamily: 'Cairo',
    cssStack: "'Cairo', 'Segoe UI', Tahoma, sans-serif",
    pdfFamily: 'Cairo',
    script: 'arabic',
    supportsArabic: true,
    capHeight: 0.7,
    figureHeight: 0.66,
    ascent: 1.303,
    descent: 0.571,
    files: [
      {
        weight: 400,
        italic: false,
        ttf: `${FONT_FILE_BASE}Cairo-Regular.ttf`,
        vfsName: 'Cairo-Regular.ttf',
      },
      {
        weight: 700,
        italic: false,
        ttf: `${FONT_FILE_BASE}Cairo-Bold.ttf`,
        vfsName: 'Cairo-Bold.ttf',
      },
    ],
    pdfFiles: [
      {
        weight: 400,
        italic: false,
        ttf: `${FONT_FILE_BASE}Cairo-Regular-PDF.ttf`,
        vfsName: 'Cairo-Regular-PDF.ttf',
      },
      {
        weight: 700,
        italic: false,
        ttf: `${FONT_FILE_BASE}Cairo-Bold-PDF.ttf`,
        vfsName: 'Cairo-Bold-PDF.ttf',
      },
    ],
    description: 'Arabic and Latin in one family. Use it for any Arabic text.',
  },
};

export const FONT_OPTIONS: readonly FontToken[] = ['inter', 'archivo', 'oswald', 'cairo'];

export function getFont(token: FontToken): FontDef {
  return FONTS[token] ?? FONTS.inter;
}

/**
 * How tall the face's figures stand, in ems: raised cents line their tops up
 * with the whole number's there.
 */
export function figureHeight(token: FontToken): number {
  const font = getFont(token);
  return font.figureHeight ?? font.capHeight;
}

export function fontFileFor(token: FontToken, weight: FontWeight): FontFileRef {
  const font = getFont(token);
  return (font.files.find((file) => file.weight === weight && !file.italic) ??
    font.files.find((file) => !file.italic) ??
    font.files[0])!;
}

/** The screen face for a weight and slant, or null when the family has no italic. */
export function cssFontFileFor(
  token: FontToken,
  weight: FontWeight,
  italic: boolean,
): FontFileRef | null {
  if (!italic) return fontFileFor(token, weight);
  const font = getFont(token);
  return font.files.find((file) => file.weight === weight && file.italic) ?? null;
}

/** The faces a PDF embeds: the Arabic-safe pdfFiles when the family has them. */
export function pdfFontFiles(token: FontToken): readonly FontFileRef[] {
  const font = getFont(token);
  return font.pdfFiles ?? font.files;
}

/**
 * jsPDF silently substitutes Times for a style slot that was never registered,
 * so italic resolves to null rather than to an upright face when the family
 * ships none — callers shear the upright face instead.
 */
export function pdfFontFileFor(
  token: FontToken,
  weight: FontWeight,
  italic: boolean,
): FontFileRef | null {
  const files = pdfFontFiles(token);
  const exact = files.find((file) => file.weight === weight && file.italic === italic);
  if (exact) return exact;
  if (italic) return null;
  return (
    files.find((file) => file.weight === weight && !file.italic) ??
    files.find((file) => !file.italic) ??
    files[0] ??
    null
  );
}

const ARABIC_CHARACTER = /\p{Script=Arabic}/u;
const ARABIC_PRESENTATION_FORM = /[\uFB50-\uFDFF\uFE70-\uFEFF]/;
const LETTER = /\p{Letter}/u;

export function containsArabic(text: string): boolean {
  return [...text].some(
    (character) => ARABIC_CHARACTER.test(character) || ARABIC_PRESENTATION_FORM.test(character),
  );
}

export function inferTextDirection(text: string): 'ltr' | 'rtl' {
  for (const character of text) {
    if (ARABIC_CHARACTER.test(character) || ARABIC_PRESENTATION_FORM.test(character)) {
      return 'rtl';
    }
    if (LETTER.test(character)) return 'ltr';
  }
  return 'ltr';
}

export function resolveTextDirection(text: string, explicitRtl?: boolean): 'ltr' | 'rtl' {
  if (explicitRtl !== undefined) return explicitRtl ? 'rtl' : 'ltr';
  return inferTextDirection(text);
}

/** Falls back to Cairo when a Latin-only face would drop the glyphs entirely. */
export function resolveFontToken(requested: FontToken, text: string): FontToken {
  if (containsArabic(text) && !getFont(requested).supportsArabic) return 'cairo';
  return requested;
}

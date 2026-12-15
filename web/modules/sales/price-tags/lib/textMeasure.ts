import type { FontToken, FontWeight, Mm, Pt } from '../types';
import { getFontsVersion, isFontReady } from './fontReadiness';
import { containsArabic, getFont } from './fonts';
import { ptToMm } from './units';

export interface MeasureSpec {
  fontToken: FontToken;
  weight: FontWeight;
  italic: boolean;
  sizePt: Pt;
  /** Thousandths of an em. */
  letterSpacing: number;
}

export interface TextMeasurer {
  widthMm(text: string, spec: MeasureSpec): Mm;
  /**
   * The screen's pair kerning between two neighbouring characters in ems:
   * how far it moves `right` beyond `left`'s advance, negative to tighten.
   * Absent where no text engine can tell.
   */
  kerningEm?: ((left: string, right: string, spec: MeasureSpec) => number) | undefined;
}

/**
 * Per-family advance widths in em units, bucketed by character class. Only used
 * where a real text engine is unavailable (unit tests, SSR); the browser path
 * measures with canvas so wrapping matches what the user sees.
 */
interface WidthTable {
  digit: number;
  upper: number;
  lower: number;
  space: number;
  punct: number;
  wide: number;
  arabic: number;
}

const WIDTH_TABLES: Record<FontToken, Record<'regular' | 'bold', WidthTable>> = {
  inter: {
    regular: {
      digit: 0.6,
      upper: 0.68,
      lower: 0.55,
      space: 0.28,
      punct: 0.3,
      wide: 0.86,
      arabic: 0.6,
    },
    bold: {
      digit: 0.62,
      upper: 0.71,
      lower: 0.58,
      space: 0.29,
      punct: 0.32,
      wide: 0.9,
      arabic: 0.62,
    },
  },
  archivo: {
    regular: {
      digit: 0.68,
      upper: 0.75,
      lower: 0.63,
      space: 0.3,
      punct: 0.36,
      wide: 0.95,
      arabic: 0.68,
    },
    bold: {
      digit: 0.68,
      upper: 0.75,
      lower: 0.63,
      space: 0.3,
      punct: 0.36,
      wide: 0.95,
      arabic: 0.68,
    },
  },
  oswald: {
    regular: {
      digit: 0.5,
      upper: 0.55,
      lower: 0.46,
      space: 0.22,
      punct: 0.25,
      wide: 0.72,
      arabic: 0.5,
    },
    bold: {
      digit: 0.52,
      upper: 0.58,
      lower: 0.48,
      space: 0.23,
      punct: 0.26,
      wide: 0.75,
      arabic: 0.52,
    },
  },
  cairo: {
    regular: {
      digit: 0.58,
      upper: 0.66,
      lower: 0.53,
      space: 0.26,
      punct: 0.29,
      wide: 0.84,
      arabic: 0.55,
    },
    bold: {
      digit: 0.6,
      upper: 0.69,
      lower: 0.56,
      space: 0.27,
      punct: 0.31,
      wide: 0.88,
      arabic: 0.58,
    },
  },
};

function classify(code: number, table: WidthTable): number {
  if (code === 32 || code === 160) return table.space;
  if (code >= 48 && code <= 57) return table.digit;
  if (code >= 65 && code <= 90) return table.upper;
  if (code >= 97 && code <= 122) return table.lower;
  if (code >= 0x0600 && code <= 0x06ff) return table.arabic;
  if (code >= 0xfb50 && code <= 0xfeff) return table.arabic;
  if (code >= 0x4e00) return table.wide;
  if (code < 128) return table.punct;
  return table.lower;
}

export const approximateMeasurer: TextMeasurer = {
  widthMm(text, spec) {
    if (!text) return 0;
    const table = WIDTH_TABLES[spec.fontToken] ?? WIDTH_TABLES.inter;
    const row = spec.weight >= 700 ? table.bold : table.regular;
    let em = 0;
    for (let i = 0; i < text.length; i += 1) {
      em += classify(text.charCodeAt(i), row);
    }
    em += (spec.letterSpacing / 1000) * text.length;
    if (spec.italic) em *= 1.02;
    return ptToMm(em * spec.sizePt);
  },
};

function cssFontString(spec: MeasureSpec, pxSize: number): string {
  const font = getFont(spec.fontToken);
  const style = spec.italic ? 'italic ' : '';
  return `${style}${spec.weight} ${pxSize}px ${font.cssStack}`;
}

type TextContext = CanvasRenderingContext2D & {
  textRendering?: string | undefined;
  fontKerning?: string | undefined;
};

/**
 * Canvas-backed measurement. Measures at a large reference size and scales, which
 * keeps sub-pixel rounding from distorting small type.
 *
 * Text without Arabic is set kerned but without ligatures or contextual
 * alternates on the canvas and in SVG, since the PDF can draw neither; Chrome
 * measures exactly that with optimizeSpeed rendering and kerning forced on.
 * Arabic keeps every feature its shaping needs.
 */
export function createCanvasMeasurer(): TextMeasurer {
  const REFERENCE_PX = 100;
  let ctx: TextContext | null = null;
  const cache = new Map<string, number>();
  // Fallback-font measurements taken while a face loads; dropped once fonts settle.
  const provisional = new Map<string, number>();
  let cacheVersion = getFontsVersion();

  const context = (): TextContext | null => {
    if (ctx) return ctx;
    if (typeof document === 'undefined') return null;
    const canvas = document.createElement('canvas');
    ctx = canvas.getContext('2d');
    return ctx;
  };

  const syncFonts = () => {
    const fontsVersion = getFontsVersion();
    if (fontsVersion === cacheVersion) return;
    cacheVersion = fontsVersion;
    cache.clear();
    provisional.clear();
  };

  const remember = (key: string, font: string, text: string, em: number) => {
    const store = isFontReady(font, text) ? cache : provisional;
    if (store.size > 4000) store.clear();
    store.set(key, em);
  };

  /** Advance of `text` in ems, from the cache or measured now. */
  const emWidth = (target: TextContext, text: string, spec: MeasureSpec) => {
    const key = `${spec.fontToken}|${spec.weight}|${spec.italic ? 1 : 0}|${text}`;
    let em = cache.get(key) ?? provisional.get(key);
    if (em === undefined) {
      const font = cssFontString(spec, REFERENCE_PX);
      const arabic = containsArabic(text);
      target.font = font;
      target.textRendering = arabic ? 'auto' : 'optimizeSpeed';
      target.fontKerning = arabic ? 'auto' : 'normal';
      em = target.measureText(text).width / REFERENCE_PX;
      remember(key, font, text, em);
    }
    return em;
  };

  return {
    widthMm(text, spec) {
      if (!text) return 0;
      const target = context();
      if (!target) return approximateMeasurer.widthMm(text, spec);
      syncFonts();
      const tracking = (spec.letterSpacing / 1000) * text.length;
      return ptToMm((emWidth(target, text, spec) + tracking) * spec.sizePt);
    },

    kerningEm(left, right, spec) {
      const pair = left + right;
      const target = context();
      if (!target || containsArabic(pair)) return 0;
      syncFonts();
      const key = `kern|${spec.fontToken}|${spec.weight}|${spec.italic ? 1 : 0}|${left.length}|${pair}`;
      let em = cache.get(key) ?? provisional.get(key);
      if (em === undefined) {
        const kern =
          emWidth(target, pair, spec) - emWidth(target, left, spec) - emWidth(target, right, spec);
        // A difference within float noise is no kern at all.
        em = Math.abs(kern) < 1e-6 ? 0 : kern;
        remember(key, cssFontString(spec, REFERENCE_PX), pair, em);
      }
      return em;
    },
  };
}

let sharedMeasurer: TextMeasurer | null = null;

export function defaultMeasurer(): TextMeasurer {
  if (sharedMeasurer) return sharedMeasurer;
  sharedMeasurer = typeof document === 'undefined' ? approximateMeasurer : createCanvasMeasurer();
  return sharedMeasurer;
}

export interface WrapResult {
  lines: string[];
  widths: Mm[];
  maxWidthMm: Mm;
}

/**
 * Greedy word wrap. A word wider than the line is broken into characters, or,
 * with breakWords off, left whole on a line of its own.
 */
export function wrapText(
  text: string,
  maxWidthMm: Mm,
  spec: MeasureSpec,
  measurer: TextMeasurer,
  breakWords = true,
): WrapResult {
  const paragraphs = text.split('\n');
  const lines: string[] = [];
  const widths: Mm[] = [];

  for (const paragraph of paragraphs) {
    if (paragraph.trim() === '') {
      lines.push('');
      widths.push(0);
      continue;
    }
    // A no-break space, as in the "1 234,50" of a French price, never ends a line.
    const words = paragraph.split(/[^\S\u00a0\u202f\u2007]+/).filter(Boolean);
    let current = '';

    const pushCurrent = () => {
      if (current === '') return;
      lines.push(current);
      widths.push(measurer.widthMm(current, spec));
      current = '';
    };

    for (const word of words) {
      const candidate = current === '' ? word : `${current} ${word}`;
      if (maxWidthMm <= 0 || measurer.widthMm(candidate, spec) <= maxWidthMm) {
        current = candidate;
        continue;
      }
      pushCurrent();
      if (!breakWords || measurer.widthMm(word, spec) <= maxWidthMm) {
        current = word;
        continue;
      }
      let chunk = '';
      for (const char of word) {
        const next = chunk + char;
        if (chunk !== '' && measurer.widthMm(next, spec) > maxWidthMm) {
          lines.push(chunk);
          widths.push(measurer.widthMm(chunk, spec));
          chunk = char;
        } else {
          chunk = next;
        }
      }
      current = chunk;
    }
    pushCurrent();
  }

  if (lines.length === 0) {
    lines.push('');
    widths.push(0);
  }
  return {
    lines,
    widths,
    maxWidthMm: widths.reduce((a, b) => Math.max(a, b), 0),
  };
}

export interface FitResult extends WrapResult {
  sizePt: Pt;
  overflow: boolean;
}

/**
 * Shrinks type until the wrapped block fits the frame. Steps down by 4% so the
 * result stays visually close to the requested size instead of snapping small.
 * Words stay whole while shrinking can fit them; a word is only broken into
 * characters when it is wider than the frame even at minSizePt.
 */
export function fitText(
  text: string,
  widthMm: Mm,
  heightMm: Mm,
  spec: MeasureSpec,
  lineHeight: number,
  measurer: TextMeasurer,
  minSizePt = 4,
): FitResult {
  const blockHeight = (lines: number, size: Pt) => ptToMm(lines * size * lineHeight);
  const tooWide = (width: Mm) => width > widthMm + 0.01;
  // Enough steps to reach minSizePt from any starting size.
  const maxSteps = Math.max(60, Math.ceil(Math.log(minSizePt / spec.sizePt) / Math.log(0.96)));

  const shrink = (breakWords: boolean): FitResult => {
    let sizePt = spec.sizePt;
    const wrap = () => wrapText(text, widthMm, { ...spec, sizePt }, measurer, breakWords);
    let attempt = wrap();
    let guard = 0;
    while (
      guard < maxSteps &&
      sizePt > minSizePt &&
      (blockHeight(attempt.lines.length, sizePt) > heightMm || tooWide(attempt.maxWidthMm))
    ) {
      sizePt = Math.max(minSizePt, sizePt * 0.96);
      attempt = wrap();
      guard += 1;
    }
    return {
      ...attempt,
      sizePt,
      overflow: blockHeight(attempt.lines.length, sizePt) > heightMm + 0.01,
    };
  };

  // Only a word that overflows on its own line leaves the whole-word block too
  // wide, so the second pass runs just for words that never fit.
  const whole = shrink(false);
  return tooWide(whole.maxWidthMm) ? shrink(true) : whole;
}

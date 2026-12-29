import type { jsPDF } from 'jspdf';
import { createRuntimeToken, type AppRuntime } from '@/lib/runtime/appRuntimeTypes';
import { currentAppRuntime } from '@/lib/runtime/currentAppRuntime';
import type { FontToken, FontWeight, ResolvedLabel } from './types';
import { cssFontFileFor, getFont, pdfFontFileFor } from './fonts';
import { installPdfFontWriter } from './pdfToUnicode';

const WEIGHTS: readonly FontWeight[] = [400, 700];

export type PdfFontStyle = 'normal' | 'bold' | 'italic' | 'bolditalic';

export function pdfFontStyle(weight: FontWeight, italic: boolean): PdfFontStyle {
  if (italic) return weight >= 700 ? 'bolditalic' : 'italic';
  return weight >= 700 ? 'bold' : 'normal';
}

const FONT_BASE64_TOKEN = createRuntimeToken<Map<string, Promise<string>>>(
  'erp:price-tags:font-base64',
);

function bytesToBase64(buffer: ArrayBuffer): string {
  const bytes = new Uint8Array(buffer);
  const chunkSize = 0x8000;
  let binary = '';
  for (let offset = 0; offset < bytes.length; offset += chunkSize) {
    const chunk = bytes.subarray(offset, offset + chunkSize);
    let piece = '';
    for (let i = 0; i < chunk.length; i += 1) {
      piece += String.fromCharCode(chunk[i]!);
    }
    binary += piece;
  }
  return btoa(binary);
}

/**
 * A PDF embeds the real font file, so a fetch that fails has to be said out
 * loud: jsPDF answers a missing face by drawing Times, which looks like a
 * working export until it reaches the shop floor. The failed fetch is dropped
 * from the cache, so pressing Export again genuinely retries.
 */
export function fontFetchMessage(ttfPath: string, cause: unknown): string {
  const file = ttfPath.split('/').pop() ?? ttfPath;
  const status =
    cause instanceof Response
      ? ` (HTTP ${cause.status})`
      : cause instanceof Error && /fetch/i.test(cause.message)
        ? ' — you may be offline'
        : '';
  return `Couldn’t load the font ${file}${status}. Check your connection and try the export again; exporting without it would change how the text looks.`;
}

export async function loadFontBase64(
  ttfPath: string,
  runtime: AppRuntime = currentAppRuntime(),
): Promise<string> {
  const cache = runtime.get(FONT_BASE64_TOKEN, () => new Map());
  let pending = cache?.get(ttfPath);
  if (!pending) {
    pending = (async () => {
      let response: Response;
      try {
        response = await fetch(ttfPath);
      } catch (cause) {
        throw new Error(fontFetchMessage(ttfPath, cause));
      }
      if (!response.ok) throw new Error(fontFetchMessage(ttfPath, response));
      return bytesToBase64(await response.arrayBuffer());
    })();
    if (cache) {
      cache.set(ttfPath, pending);
      pending.catch(() => cache.delete(ttfPath));
    }
  }
  return pending;
}

const REGISTERED_FONTS = Symbol('pricetag.registeredFonts');

type FontTrackedDoc = jsPDF & { [REGISTERED_FONTS]?: Set<string> };

/** `italicTokens` names the families whose italic faces the artwork actually needs. */
export async function registerPdfFonts(
  doc: jsPDF,
  tokens: FontToken[],
  italicTokens: Iterable<FontToken> = [],
): Promise<void> {
  const wantsItalic = new Set(italicTokens);
  const trackedDoc = doc as FontTrackedDoc;
  let done = trackedDoc[REGISTERED_FONTS];
  if (!done) {
    installPdfFontWriter(doc);
    done = new Set<string>();
    Object.defineProperty(trackedDoc, REGISTERED_FONTS, {
      value: done,
      configurable: true,
      enumerable: false,
      writable: true,
    });
  }
  for (const token of new Set(tokens)) {
    const font = getFont(token);
    const slants = wantsItalic.has(token) ? [false, true] : [false];
    for (const weight of WEIGHTS) {
      for (const italic of slants) {
        const style = pdfFontStyle(weight, italic);
        const key = `${font.pdfFamily}:${style}`;
        if (done.has(key)) continue;
        const file = pdfFontFileFor(token, weight, italic);
        if (!file) continue;
        const base64 = await loadFontBase64(file.ttf);
        doc.addFileToVFS(file.vfsName, base64);
        doc.addFont(file.vfsName, font.pdfFamily, style);
        done.add(key);
      }
    }
  }
}

interface EmbeddedFace {
  family: string;
  ttf: string;
  italic: boolean;
  weights: Set<FontWeight>;
  /** Line metrics in ems, pinned as fontFaces.css pins them for the canvas. */
  ascent: number;
  descent: number;
}

const percent = (em: number): string => `${Math.round(em * 1e5) / 1e3}%`;

/**
 * One face per file and slant the labels draw text in, gathered the way
 * labelFontRequests gathers them. A family without a real italic face embeds
 * its upright face instead, so the renderer synthesises an oblique — the same
 * fallback the PDF exporter shears in.
 */
export async function fontFaceCss(labels: readonly ResolvedLabel[]): Promise<string> {
  const faces = new Map<string, EmbeddedFace>();
  const add = (token: FontToken, weight: FontWeight, italic: boolean, text: string) => {
    if (text === '') return;
    const file = cssFontFileFor(token, weight, italic) ?? cssFontFileFor(token, weight, false);
    if (!file) return;
    const { cssFamily: family, ascent, descent } = getFont(token);
    const slanted = italic && file.italic;
    const key = `${family}|${file.ttf}|${slanted}`;
    const face = faces.get(key) ?? {
      family,
      ttf: file.ttf,
      italic: slanted,
      weights: new Set<FontWeight>(),
      ascent,
      descent,
    };
    face.weights.add(weight);
    faces.set(key, face);
  };
  for (const label of labels) {
    for (const primitive of label.primitives) {
      if (primitive.kind === 'text') {
        add(
          primitive.fontToken,
          primitive.weight,
          primitive.italic,
          primitive.lines.flatMap((line) => line.runs.map((run) => run.text)).join(''),
        );
      } else if (primitive.kind === 'modules' && primitive.caption) {
        add(primitive.caption.fontToken, 400, false, primitive.caption.text);
      }
    }
  }
  const rules: string[] = [];
  for (const face of faces.values()) {
    const low = Math.min(...face.weights);
    const high = Math.max(...face.weights);
    // A face that won't fetch leaves the family to its cssStack fallbacks,
    // which is what the stack is for; failing here would lose the whole export.
    let base64: string;
    try {
      base64 = await loadFontBase64(face.ttf);
    } catch {
      continue;
    }
    // Archivo Black leaves USE_TYPO_METRICS off, so Windows would size its
    // lines from the taller win metrics; the same pins as the canvas's keep
    // every face's line box, and so its decorations, where the canvas has them.
    rules.push(
      `@font-face{font-family:'${face.family}';font-style:${face.italic ? 'italic' : 'normal'};font-weight:${low === high ? low : `${low} ${high}`};` +
        `src:url(data:font/ttf;base64,${base64}) format('truetype');` +
        `ascent-override:${percent(face.ascent)};descent-override:${percent(face.descent)};line-gap-override:0%;}`,
    );
  }
  return rules.join('\n');
}

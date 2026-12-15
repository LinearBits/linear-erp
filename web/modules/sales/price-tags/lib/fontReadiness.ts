import type { ResolvedLabel } from '../types';
import { getFont } from './fonts';

/**
 * Web fonts arrive lazily, and until a face has loaded canvas measures text
 * with a fallback font. Measurements report whether their face was ready; the
 * faces they were missing are requested, and the version bumps once those
 * loads settle so memoised layouts re-measure with the real metrics.
 */

type Listener = () => void;

let version = 0;
const listeners = new Set<Listener>();
/** Requested loads by font and script; `true` once the load has settled. */
const loads = new Map<string, boolean>();
let flushQueued = false;

function fontFaceSet(): FontFaceSet | null {
  if (typeof document === 'undefined') return null;
  const fonts = (document as Partial<Document>).fonts;
  if (!fonts || typeof fonts.check !== 'function') return null;
  if (typeof fonts.load !== 'function') return null;
  return fonts;
}

/**
 * Faces are split into unicode-range subsets (Latin, Latin Extended, Arabic…)
 * that load apart, so text is keyed by the 256-codepoint blocks it reaches.
 */
function scriptKey(text: string): string {
  const blocks = new Set<number>();
  for (const character of text) {
    blocks.add((character.codePointAt(0) ?? 0) >> 8);
  }
  return [...blocks].sort((a, b) => a - b).join(',');
}

function flush() {
  flushQueued = false;
  version += 1;
  for (const listener of [...listeners]) listener();
}

function settle(key: string) {
  loads.set(key, true);
  if (flushQueued) return;
  flushQueued = true;
  setTimeout(flush, 0);
}

/**
 * True when `font` (a CSS font shorthand) can render `text` with its real
 * faces, or never will: without a font loading API, or after its load failed.
 */
export function isFontReady(font: string, text: string): boolean {
  const fonts = fontFaceSet();
  if (!fonts) return true;
  const key = `${font}|${scriptKey(text)}`;
  const settled = loads.get(key);
  if (settled) return true;
  try {
    if (fonts.check(font, text)) return true;
  } catch {
    return true;
  }
  if (settled === undefined) {
    loads.set(key, false);
    try {
      fonts.load(font, text).then(
        () => settle(key),
        () => settle(key),
      );
    } catch {
      settle(key);
    }
  }
  return false;
}

/** How long an export waits for web fonts before it draws with what it has. */
export const EXPORT_FONT_TIMEOUT_MS = 5000;

export interface FontRequest {
  /** A CSS font shorthand, as document.fonts.load takes it. */
  font: string;
  /** Every character drawn in that font, so each unicode-range subset loads. */
  text: string;
}

/** One request per family, weight and slant the labels draw text in. */
export function labelFontRequests(labels: readonly ResolvedLabel[]): FontRequest[] {
  const byFont = new Map<string, Set<string>>();
  const add = (font: string, text: string) => {
    const characters = byFont.get(font) ?? new Set<string>();
    for (const character of text) characters.add(character);
    byFont.set(font, characters);
  };
  for (const label of labels) {
    for (const primitive of label.primitives) {
      if (primitive.kind === 'text') {
        add(
          `${primitive.italic ? 'italic ' : ''}${primitive.weight} 16px ${getFont(primitive.fontToken).cssStack}`,
          primitive.lines.flatMap((line) => line.runs.map((run) => run.text)).join(''),
        );
      } else if (primitive.kind === 'modules' && primitive.caption) {
        add(`400 16px ${getFont(primitive.caption.fontToken).cssStack}`, primitive.caption.text);
      }
    }
  }
  return [...byFont]
    .map(([font, characters]) => ({ font, text: [...characters].join('') }))
    .filter((request) => request.text !== '');
}

/**
 * Waits, for `timeoutMs` at most, for the faces `requests` need, so an export
 * never measures or draws with a fallback it could have waited for. When a
 * face was missing the fonts version bumps before this resolves, which drops
 * the widths measured with its fallback.
 */
export async function loadFonts(
  requests: readonly FontRequest[],
  timeoutMs = EXPORT_FONT_TIMEOUT_MS,
): Promise<void> {
  const fonts = fontFaceSet();
  if (!fonts) return;
  const missing = requests.filter(({ font, text }) => {
    try {
      return !fonts.check(font, text);
    } catch {
      return false;
    }
  });
  if (missing.length === 0) return;
  let timer: ReturnType<typeof setTimeout> | undefined;
  const timedOut = new Promise<void>((resolve) => {
    timer = setTimeout(resolve, timeoutMs);
  });
  const loaded = Promise.all(
    missing.map(async ({ font, text }) => {
      try {
        await fonts.load(font, text);
      } catch {
        return;
      }
    }),
  );
  try {
    await Promise.race([loaded, timedOut]);
  } finally {
    clearTimeout(timer);
  }
  flush();
}

/** Bumps whenever faces that a measurement was waiting on have settled. */
export function getFontsVersion(): number {
  return version;
}

export function subscribeFonts(listener: Listener): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

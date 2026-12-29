import type { jsPDF } from 'jspdf';

/**
 * Points a PDF font's ToUnicode entries at the text its glyphs were shaped from.
 *
 * jsPDF writes an Identity-H font's ToUnicode CMap from the code it last drew
 * each glyph with, one UTF-16 unit per glyph. Shaped Cairo text draws
 * presentation forms and borrowed codepoints instead of letters, so copied and
 * searched text came back as presentation forms, as unrelated ligatures that
 * readers decompose (a kerned yeh on U+FC2x), or as a ligature's letters in the
 * wrong order. The CMap now maps those glyphs to the logical text, several
 * letters in logical order for a ligature, as the PDF convention expects.
 */

interface IdentityHFont {
  encoding: string;
  metadata?:
    | {
        characterToGlyph?: ((code: number) => number) | undefined;
      }
    | undefined;
  [GLYPH_TEXTS]?: Map<number, string>;
}

interface PutFontEvent {
  font: IdentityHFont;
  out(line: string): void;
  putStream(options: { data: string }): void;
}

const CMAP_HEADER = '/CIDInit /ProcSet findresource begin';
const GLYPH_TEXTS = Symbol('pricetag.glyphTexts');
const installed = new WeakSet<jsPDF>();

function utf16Hex(text: string): string {
  let hex = '';
  for (let i = 0; i < text.length; i += 1) {
    hex += text.charCodeAt(i).toString(16).padStart(4, '0');
  }
  return hex;
}

/** jsPDF's CMap with every recorded glyph mapped to its logical text. */
function rewriteToUnicodeCMap(cmap: string, texts: ReadonlyMap<number, string>): string {
  return cmap.replace(/^<([0-9a-f]{4})><[0-9a-f]{4}>$/gm, (entry, glyph: string) => {
    const text = texts.get(parseInt(glyph, 16));
    return text === undefined ? entry : `<${glyph}><${utf16Hex(text)}>`;
  });
}

/**
 * jsPDF's own Identity-H writer subscribes to putFont when the document is
 * created and reads the event's putStream when it runs, so this handler moves
 * ahead of it to correct the CID collection and rewrite the CMap.
 */
export function installPdfFontWriter(doc: jsPDF): void {
  if (installed.has(doc)) return;
  installed.add(doc);
  const events = doc.internal.events;
  const token = events.subscribe('putFont', (event: PutFontEvent) => {
    if (event.font.encoding !== 'Identity-H') return;
    // Identity-H is the encoding. The descendant font uses the Adobe-Identity collection.
    const out = event.out;
    event.out = (line) =>
      out(line === '/Ordering (Identity-H)' ? '/Ordering (Identity)' : line);
    const texts = event.font[GLYPH_TEXTS];
    if (!texts) return;
    const putStream = event.putStream;
    event.putStream = (options) =>
      putStream(
        options.data.startsWith(CMAP_HEADER)
          ? { ...options, data: rewriteToUnicodeCMap(options.data, texts) }
          : options,
      );
  });
  const subscribers = events.getTopics().putFont;
  for (const [key, entry] of Object.entries(subscribers!)) {
    if (key === token) continue;
    delete subscribers![key];
    subscribers![key] = entry;
  }
}

/**
 * Records the logical text of shaped codes for the document's current font,
 * which must be the font they are drawn with.
 */
export function setPdfGlyphText(doc: jsPDF, toUnicode: ReadonlyMap<number, string>): void {
  if (toUnicode.size === 0) return;
  const font = doc.getFont() as IdentityHFont;
  const characterToGlyph = font.metadata?.characterToGlyph;
  if (font.encoding !== 'Identity-H' || !characterToGlyph) return;
  let texts = font[GLYPH_TEXTS];
  if (!texts) {
    texts = new Map();
    Object.defineProperty(font, GLYPH_TEXTS, {
      value: texts,
      configurable: true,
      enumerable: false,
      writable: true,
    });
    installPdfFontWriter(doc);
  }
  for (const [code, text] of toUnicode) {
    const glyph = characterToGlyph.call(font.metadata, code);
    // Glyph 0 ends a jsPDF string, so shaped text never draws it.
    if (glyph) texts.set(glyph, text);
  }
}

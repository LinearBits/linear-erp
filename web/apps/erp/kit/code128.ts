/**
 * A small Code 128 encoder for receipts, invoices, shelf labels, and product
 * cards. It encodes printable ASCII with code set B and switches to code set C
 * (two digits per symbol) for runs of four or more digits, which keeps EAN and
 * numeric SKUs short. The result is the module pattern; `code128Bars` turns it
 * into bars for SVG, and `code128SvgMarkup` builds standalone inline SVG for
 * HTML printouts.
 */

/** Bar/space widths of the 107 symbols (value 106 is the stop, with its final bar). */
const PATTERNS: readonly string[] = [
  '212222', '222122', '222221', '121223', '121322', '131222', '122213', '122312', '132212', '221213',
  '221312', '231212', '112232', '122132', '122231', '113222', '123122', '123221', '223211', '221132',
  '221231', '213212', '223112', '312131', '311222', '321122', '321221', '312212', '322112', '322211',
  '212123', '212321', '232121', '111323', '131123', '131321', '112313', '132113', '132311', '211313',
  '231113', '231311', '112133', '112331', '132131', '113123', '113321', '133121', '313121', '211331',
  '231131', '213113', '213311', '213131', '311123', '311321', '331121', '312113', '312311', '332111',
  '314111', '221411', '431111', '111224', '111422', '121124', '121421', '141122', '141221', '112214',
  '112412', '122114', '122411', '142112', '142211', '241211', '221114', '413111', '241112', '134111',
  '111242', '121142', '121241', '114212', '124112', '124211', '411212', '421112', '421211', '212141',
  '214121', '412121', '111143', '111341', '131141', '114113', '114311', '411113', '411311', '113141',
  '114131', '311141', '411131', '211412', '211214', '211232', '2331112',
]; // prettier-ignore

const START_B = 104;
const START_C = 105;
const CODE_B = 100;
const CODE_C = 99;
const STOP = 106;

export const CODE128_PATTERNS = PATTERNS;

/** Whether every character can be encoded (printable ASCII, space to tilde). */
export function isCode128Encodable(text: string): boolean {
  return text.length > 0 && /^[\x20-\x7e]+$/.test(text);
}

function digitRun(text: string, from: number): number {
  let end = from;
  while (end < text.length && text.charCodeAt(end) >= 48 && text.charCodeAt(end) <= 57) end += 1;
  return end - from;
}

/**
 * The symbol values for `text`, start and check symbol included, stop excluded.
 * Set C is used for a run of 4+ digits (or a whole value of 2+ even digits);
 * an odd run leaves its first digit in set B.
 */
export function code128Values(text: string): number[] {
  if (!isCode128Encodable(text)) {
    throw new Error('Code 128 labels take letters, digits and common symbols only');
  }
  const values: number[] = [];
  let set: 'B' | 'C' | null = null;
  let i = 0;
  while (i < text.length) {
    const run = digitRun(text, i);
    const wholeNumeric = i === 0 && run === text.length && run >= 2 && run % 2 === 0;
    if (run >= 4 || wholeNumeric) {
      // An odd run: one digit goes out in set B first so the rest pair up.
      if (run % 2 === 1) {
        if (set !== 'B') {
          values.push(set === null ? START_B : CODE_B);
          set = 'B';
        }
        values.push(text.charCodeAt(i) - 32);
        i += 1;
      }
      if (set !== 'C') {
        values.push(set === null ? START_C : CODE_C);
        set = 'C';
      }
      const end = i + (run - (run % 2));
      for (; i < end; i += 2) values.push(Number(text.slice(i, i + 2)));
      continue;
    }
    if (set !== 'B') {
      values.push(set === null ? START_B : CODE_B);
      set = 'B';
    }
    values.push(text.charCodeAt(i) - 32);
    i += 1;
  }
  values.push(code128Checksum(values));
  return values;
}

/** The check symbol: the start value plus each symbol times its position, mod 103. */
export function code128Checksum(values: readonly number[]): number {
  let sum = values[0] ?? 0;
  for (let i = 1; i < values.length; i += 1) sum += values[i]! * i;
  return sum % 103;
}

/** The barcode as modules: `1` a bar, `0` a space; quiet zones not included. */
export function code128Modules(text: string): string {
  let out = '';
  for (const value of [...code128Values(text), STOP]) {
    const widths = PATTERNS[value]!;
    for (let i = 0; i < widths.length; i += 1) {
      out += (i % 2 === 0 ? '1' : '0').repeat(Number(widths[i]));
    }
  }
  return out;
}

export interface Code128Bar {
  /** Start in modules. */
  readonly x: number;
  readonly width: number;
}

/** Bars (runs of `1`) of the module string, for drawing one rect per bar. */
export function code128Bars(modules: string): Code128Bar[] {
  const bars: Code128Bar[] = [];
  let i = 0;
  while (i < modules.length) {
    if (modules[i] === '1') {
      const start = i;
      while (i < modules.length && modules[i] === '1') i += 1;
      bars.push({ x: start, width: i - start });
    } else {
      i += 1;
    }
  }
  return bars;
}

/** Ten modules of quiet zone each side, as scanners need. */
export const CODE128_QUIET = 10;

function escapeAttr(raw: string): string {
  return raw
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;');
}

/**
 * Produces a self-contained inline SVG string for printable HTML documents
 * (gift receipts, offline receipts, till order slips). Returns empty string
 * when `value` cannot be encoded in Code 128.
 */
export function code128SvgMarkup(
  value: string,
  options?: { readonly height?: number; readonly maxWidth?: string },
): string {
  const trimmed = value.trim();
  if (!isCode128Encodable(trimmed)) return '';
  const modules = code128Modules(trimmed);
  const bars = code128Bars(modules);
  const width = modules.length + CODE128_QUIET * 2;
  const height = options?.height ?? 38;
  const maxWidth = options?.maxWidth ?? '100%';
  const rects = bars
    .map(
      (bar) =>
        `<rect x="${bar.x + CODE128_QUIET}" width="${bar.width}" height="${height}" fill="#000"/>`,
    )
    .join('');
  return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${width} ${height}" preserveAspectRatio="none" role="img" aria-label="Barcode ${escapeAttr(trimmed)}" shape-rendering="crispEdges" style="display:block;margin:0 auto;width:${width * 1.4}px;max-width:${maxWidth};height:${height}px;background:#fff"><rect width="${width}" height="${height}" fill="#fff"/>${rects}</svg>`;
}

/**
 * ESC/POS binary command builder for thermal receipt printers (58mm / 80mm).
 * Supports text formatting, alignment, separators, two-column rows, paper cut,
 * Code 128 barcode printing, raster images, and RJ11 cash drawer kick pulses.
 */

import { canvasRasterRenderer, type RasterBitmap, type RasterRenderer } from './raster';

const ESC = 0x1b;
const GS = 0x1d;
const LF = 0x0a;

export const ESCPOS = {
  INIT: new Uint8Array([ESC, 0x40]),
  BOLD_ON: new Uint8Array([ESC, 0x45, 0x01]),
  BOLD_OFF: new Uint8Array([ESC, 0x45, 0x00]),
  UNDERLINE_ON: new Uint8Array([ESC, 0x2d, 0x01]),
  UNDERLINE_OFF: new Uint8Array([ESC, 0x2d, 0x00]),
  SIZE_NORMAL: new Uint8Array([GS, 0x21, 0x00]),
  SIZE_DOUBLE_WIDTH: new Uint8Array([GS, 0x21, 0x10]),
  SIZE_DOUBLE_HEIGHT: new Uint8Array([GS, 0x21, 0x01]),
  SIZE_DOUBLE: new Uint8Array([GS, 0x21, 0x11]),
  ALIGN_LEFT: new Uint8Array([ESC, 0x61, 0x00]),
  ALIGN_CENTER: new Uint8Array([ESC, 0x61, 0x01]),
  ALIGN_RIGHT: new Uint8Array([ESC, 0x61, 0x02]),
  LINE_FEED: new Uint8Array([LF]),
  CUT_PAPER: new Uint8Array([GS, 0x56, 0x42, 0x00]),
  PARTIAL_CUT: new Uint8Array([GS, 0x56, 0x01]),
  FEED_AND_CUT: new Uint8Array([ESC, 0x64, 0x03, GS, 0x56, 0x42, 0x00]),
  OPEN_DRAWER_PIN2: new Uint8Array([ESC, 0x70, 0x00, 0x19, 0xfa]),
  OPEN_DRAWER_PIN5: new Uint8Array([ESC, 0x70, 0x01, 0x19, 0xfa]),
} as const;

export type EscPosSize = 'normal' | 'double-width' | 'double-height' | 'double';
export type EscPosAlign = 'left' | 'center' | 'right';

/** Font A is 12 dots a column: 576 dots across 80 mm paper, 384 across 58 mm. */
export const DOTS_PER_COLUMN = 12;
/** `GS k 73 n` carries the length in one byte, and two of those bytes select subset B. */
export const CODE128_MAX_CHARS = 253;
const RASTER_BAND_ROWS = 240;
const PLAIN = /^[\x20-\x7e]*$/;

/** Intl writes no-break spaces into amounts and times; a plain space prints the same. */
function spaced(str: string): string {
  return str.replace(/[\u00a0\u202f]/g, ' ');
}

export interface EscPosBuilderOptions {
  /** The print width in dots, for rows printed as an image. */
  readonly dots?: number | undefined;
  /** Draws rows the printer has no characters for; null prints `?` for those characters instead. */
  readonly raster?: RasterRenderer | null | undefined;
}

export class EscPosBuilder {
  private readonly chunks: Uint8Array[] = [ESCPOS.INIT];
  private readonly encoder = new TextEncoder();
  private readonly dots: number;
  private readonly draw: RasterRenderer | null;
  private look: { align: EscPosAlign; bold: boolean; size: EscPosSize } = {
    align: 'left',
    bold: false,
    size: 'normal',
  };

  constructor(options: EscPosBuilderOptions = {}) {
    this.dots = options.dots ?? 48 * DOTS_PER_COLUMN;
    this.draw = options.raster === undefined ? canvasRasterRenderer : options.raster;
  }

  /**
   * Printable ASCII goes out as it is. The printer reads one byte a character,
   * so anything else would print as stray glyphs: it is sent as `?`.
   */
  text(str: string): this {
    this.chunks.push(this.encoder.encode(spaced(str).replace(/[^\n\x20-\x7e]/g, '?')));
    return this;
  }

  /** A line of text; one the printer has no characters for is printed as an image. */
  line(str: string): this {
    for (const part of spaced(str).split('\n')) {
      if (!PLAIN.test(part) && this.strip(part)) continue;
      this.text(part);
      this.chunks.push(ESCPOS.LINE_FEED);
    }
    return this;
  }

  private strip(text: string, facing?: string): boolean {
    const image = this.draw?.({ text, facing, ...this.look }, this.dots) ?? null;
    if (
      !image ||
      image.width < 8 ||
      image.width % 8 !== 0 ||
      image.height < 1 ||
      image.data.length !== (image.width / 8) * image.height
    ) {
      return false;
    }
    this.raster(image);
    return true;
  }

  /** Prints a 1-bit image (`GS v 0`), in bands a small printer buffer can take. */
  raster(image: RasterBitmap): this {
    const rowBytes = image.width >> 3;
    for (let top = 0; top < image.height; top += RASTER_BAND_ROWS) {
      const rows = Math.min(RASTER_BAND_ROWS, image.height - top);
      this.chunks.push(
        new Uint8Array([GS, 0x76, 0x30, 0x00]),
        new Uint8Array([rowBytes & 0xff, rowBytes >> 8, rows & 0xff, rows >> 8]),
        image.data.subarray(top * rowBytes, (top + rows) * rowBytes),
      );
    }
    return this;
  }

  emptyLine(): this {
    this.chunks.push(ESCPOS.LINE_FEED);
    return this;
  }

  bold(on = true): this {
    this.look = { ...this.look, bold: on };
    this.chunks.push(on ? ESCPOS.BOLD_ON : ESCPOS.BOLD_OFF);
    return this;
  }

  underline(on = true): this {
    this.chunks.push(on ? ESCPOS.UNDERLINE_ON : ESCPOS.UNDERLINE_OFF);
    return this;
  }

  size(s: EscPosSize): this {
    const map: Record<EscPosSize, Uint8Array> = {
      normal: ESCPOS.SIZE_NORMAL,
      'double-width': ESCPOS.SIZE_DOUBLE_WIDTH,
      'double-height': ESCPOS.SIZE_DOUBLE_HEIGHT,
      double: ESCPOS.SIZE_DOUBLE,
    };
    this.look = { ...this.look, size: s };
    this.chunks.push(map[s]);
    return this;
  }

  align(a: EscPosAlign): this {
    const map: Record<EscPosAlign, Uint8Array> = {
      left: ESCPOS.ALIGN_LEFT,
      center: ESCPOS.ALIGN_CENTER,
      right: ESCPOS.ALIGN_RIGHT,
    };
    this.look = { ...this.look, align: a };
    this.chunks.push(map[a]);
    return this;
  }

  separator(char = '-', width = 48): this {
    return this.line(char.repeat(width));
  }

  twoColumns(leftText: string, rightText: string, width = 48): this {
    const left = spaced(leftText);
    const right = spaced(rightText);
    if (!(PLAIN.test(left) && PLAIN.test(right)) && this.strip(left, right)) return this;
    const leftLen = [...left].length;
    const rightLen = [...right].length;
    const gap = width - leftLen - rightLen;
    if (gap > 0) {
      this.line(left + ' '.repeat(gap) + right);
    } else {
      this.line(left);
      this.align('right').line(right).align('left');
    }
    return this;
  }

  /**
   * Prints a Code 128 barcode (subset B) when the text is non-empty printable
   * ASCII. A longer code than the command can carry is refused: its length
   * byte would wrap, and the printer would read the rest as commands.
   */
  barcode(code: string): this {
    const clean = code.replace(/[^\x20-\x7e]/g, '').trim();
    if (!clean) return this;
    if (clean.length > CODE128_MAX_CHARS) {
      throw new Error(
        `The barcode is too long to print: it has ${clean.length} characters and Code 128 holds ${CODE128_MAX_CHARS}.`,
      );
    }
    const data = this.encoder.encode(`{B${clean}`);
    this.chunks.push(
      new Uint8Array([GS, 0x68, 0x40]), // height 64 dots
      new Uint8Array([GS, 0x77, 0x02]), // module width 2
      new Uint8Array([GS, 0x48, 0x02]), // HRI below barcode
      new Uint8Array([GS, 0x6b, 73, data.length]),
      data,
      ESCPOS.LINE_FEED,
    );
    return this;
  }

  /** Selects the printer's character code table (`ESC t n`, e.g. 22 = CP864 Arabic, 33 = WPC1256). */
  codePage(n: number): this {
    this.chunks.push(new Uint8Array([ESC, 0x74, n & 0xff]));
    return this;
  }

  /** Prints a 2D QR code (`GS ( k` Model 2) for e-invoicing / ZATCA / receipt lookup. */
  qrCode(data: string, moduleSize = 4, ecc: 'L' | 'M' | 'Q' | 'H' = 'M'): this {
    const clean = data.trim();
    if (!clean) return this;
    const payload = this.encoder.encode(clean);
    const len = payload.length + 3;
    const pL = len & 0xff;
    const pH = (len >> 8) & 0xff;
    const eccByte = { L: 48, M: 49, Q: 50, H: 51 }[ecc];
    const sizeByte = Math.min(16, Math.max(1, Math.round(moduleSize)));
    this.chunks.push(
      // Select QR Model 2
      new Uint8Array([GS, 0x28, 0x6b, 4, 0, 49, 65, 50, 0]),
      // Module size
      new Uint8Array([GS, 0x28, 0x6b, 3, 0, 49, 67, sizeByte]),
      // Error correction level
      new Uint8Array([GS, 0x28, 0x6b, 3, 0, 49, 69, eccByte]),
      // Store data in symbol storage area
      new Uint8Array([GS, 0x28, 0x6b, pL, pH, 49, 80, 48]),
      payload,
      // Print symbol
      new Uint8Array([GS, 0x28, 0x6b, 3, 0, 49, 81, 48]),
      ESCPOS.LINE_FEED,
    );
    return this;
  }

  cut(): this {
    this.chunks.push(ESCPOS.FEED_AND_CUT);
    return this;
  }

  openDrawer(pin: 'pin2' | 'pin5' = 'pin2'): this {
    this.chunks.push(pin === 'pin2' ? ESCPOS.OPEN_DRAWER_PIN2 : ESCPOS.OPEN_DRAWER_PIN5);
    return this;
  }

  build(): Uint8Array {
    const total = this.chunks.reduce((sum, c) => sum + c.length, 0);
    const out = new Uint8Array(total);
    let offset = 0;
    for (const chunk of this.chunks) {
      out.set(chunk, offset);
      offset += chunk.length;
    }
    return out;
  }
}

/**
 * Encodes a Phase-1 ZATCA / MENA e-invoice TLV payload in Base64 for thermal QR printing:
 * Tag 1 = Seller name, Tag 2 = VAT registration number, Tag 3 = Timestamp ISO-8601,
 * Tag 4 = Total (with VAT), Tag 5 = VAT amount.
 */
export function encodeZatcaTlvBase64(input: {
  readonly sellerName: string;
  readonly taxNumber: string;
  readonly timestampIso: string;
  readonly totalWithVat: string;
  readonly vatTotal: string;
}): string {
  const enc = new TextEncoder();
  const fields: readonly [number, string][] = [
    [1, input.sellerName.trim()],
    [2, input.taxNumber.trim()],
    [3, input.timestampIso.trim()],
    [4, input.totalWithVat.trim()],
    [5, input.vatTotal.trim()],
  ];
  const parts: Uint8Array[] = [];
  for (const [tag, value] of fields) {
    const bytes = enc.encode(value);
    const len = Math.min(255, bytes.length);
    const tlv = new Uint8Array(2 + len);
    tlv[0] = tag;
    tlv[1] = len;
    tlv.set(bytes.subarray(0, len), 2);
    parts.push(tlv);
  }
  const totalLen = parts.reduce((sum, p) => sum + p.length, 0);
  const all = new Uint8Array(totalLen);
  let pos = 0;
  for (const part of parts) {
    all.set(part, pos);
    pos += part.length;
  }
  let bin = '';
  for (const byte of all) bin += String.fromCharCode(byte);
  return btoa(bin);
}

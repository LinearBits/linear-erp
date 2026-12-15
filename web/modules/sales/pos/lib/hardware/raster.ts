/**
 * Receipt text a thermal printer has no characters for (Arabic, accented
 * letters, symbols) drawn as a 1-bit strip the printer takes as a raster image
 * (`GS v 0`). The browser shapes and orders the text; the printer only prints dots.
 */

export interface RasterBitmap {
  /** Dots across: a multiple of 8. */
  readonly width: number;
  readonly height: number;
  /** One bit a dot, each row packed most significant bit first; a set bit prints black. */
  readonly data: Uint8Array;
}

export interface RasterStrip {
  readonly text: string;
  /** A two-column row: the value that faces `text` from the right edge. */
  readonly facing?: string | undefined;
  readonly align: 'left' | 'center' | 'right';
  readonly bold: boolean;
  readonly size: 'normal' | 'double-width' | 'double-height' | 'double';
}

/** Null when the strip cannot be drawn here (no canvas), so the caller falls back to plain text. */
export type RasterRenderer = (strip: RasterStrip, dots: number) => RasterBitmap | null;

/** One printed text line at the printer's default spacing. */
const LINE_DOTS = 30;
const GAP_DOTS = 12;
const FONT = '22px "Noto Naskh Arabic", "Segoe UI", Tahoma, Arial, sans-serif';
/** Anti-aliased edges darker than this print, which keeps thin strokes whole. */
const INK_BELOW = 160;
const RTL_LETTER = /[֐-ࣿיִ-﷿ﹰ-ﻼ]/;
const LETTER = /[A-Za-zÀ-ɏͰ-ࣿיִ-﷿ﹰ-ﻼ]/;

type Edge = RasterStrip['align'];
interface Segment {
  readonly text: string;
  readonly edge: Edge;
}

/** The first letter decides which way the text reads, as in the Unicode bidi rule. */
function readsRtl(text: string): boolean {
  const first = LETTER.exec(text)?.[0];
  return first !== undefined && RTL_LETTER.test(first);
}

function wrap(ctx: CanvasRenderingContext2D, text: string, room: number): readonly string[] {
  if (ctx.measureText(text).width <= room) return [text];
  const rows: string[] = [];
  let row = '';
  for (const word of text.split(' ')) {
    const next = row ? `${row} ${word}` : word;
    if (row && ctx.measureText(next).width > room) {
      rows.push(row);
      row = word;
    } else {
      row = next;
    }
  }
  if (row) rows.push(row);
  return rows;
}

/** Rows of the strip: a two-column row shares one line when both sides fit, as the text mode does. */
function layout(
  ctx: CanvasRenderingContext2D,
  strip: RasterStrip,
  room: number,
): readonly (readonly Segment[])[] {
  const { text, facing } = strip;
  if (facing === undefined) {
    return wrap(ctx, text, room).map((row) => [{ text: row, edge: strip.align }]);
  }
  if (ctx.measureText(text).width + ctx.measureText(facing).width + GAP_DOTS <= room) {
    return [
      [
        { text, edge: 'left' },
        { text: facing, edge: 'right' },
      ],
    ];
  }
  return [
    ...wrap(ctx, text, room).map((row) => [{ text: row, edge: 'left' as const }]),
    ...wrap(ctx, facing, room).map((row) => [{ text: row, edge: 'right' as const }]),
  ];
}

function pack(rgba: Uint8ClampedArray, width: number, height: number): RasterBitmap {
  const rowBytes = width / 8;
  const data = new Uint8Array(rowBytes * height);
  for (let y = 0; y < height; y += 1) {
    for (let x = 0; x < width; x += 1) {
      const i = (y * width + x) * 4;
      const light =
        ((rgba[i] ?? 255) * 299 + (rgba[i + 1] ?? 255) * 587 + (rgba[i + 2] ?? 255) * 114) / 1000;
      if (light < INK_BELOW) {
        const at = y * rowBytes + (x >> 3);
        data[at] = (data[at] ?? 0) | (0x80 >> (x & 7));
      }
    }
  }
  return { width, height, data };
}

/** Draws a strip on a canvas, `dots` wide, scaled as the printer scales double-size text. */
export const canvasRasterRenderer: RasterRenderer = (strip, dots) => {
  if (typeof document === 'undefined') return null;
  try {
    const wide = strip.size === 'double' || strip.size === 'double-width' ? 2 : 1;
    const tall = strip.size === 'double' || strip.size === 'double-height' ? 2 : 1;
    const width = Math.floor(dots / 8) * 8;
    const canvas = document.createElement('canvas');
    const ctx = canvas.getContext('2d', { willReadFrequently: true });
    if (!ctx || width <= 0) return null;
    const font = `${strip.bold ? 'bold ' : ''}${FONT}`;
    const room = width / wide;
    ctx.font = font;
    const rows = layout(ctx, strip, room);
    const height = rows.length * LINE_DOTS * tall;
    // Sizing the canvas clears it and resets the font.
    canvas.width = width;
    canvas.height = height;
    ctx.fillStyle = '#fff';
    ctx.fillRect(0, 0, width, height);
    ctx.setTransform(wide, 0, 0, tall, 0, 0);
    ctx.font = font;
    ctx.fillStyle = '#000';
    ctx.textBaseline = 'middle';
    rows.forEach((row, i) => {
      for (const segment of row) {
        ctx.direction = readsRtl(segment.text) ? 'rtl' : 'ltr';
        ctx.textAlign = segment.edge;
        const x = segment.edge === 'left' ? 0 : segment.edge === 'center' ? room / 2 : room;
        ctx.fillText(segment.text, x, (i + 0.5) * LINE_DOTS);
      }
    });
    return pack(ctx.getImageData(0, 0, width, height).data, width, height);
  } catch {
    return null;
  }
};

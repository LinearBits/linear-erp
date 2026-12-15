import type { FontToken, FontWeight, HAlign, ImageElement, TextElement, VAlign } from '../model.js';
import { DEFAULT_TEXT_STYLE } from '../model.js';
import {
  shadowMm,
  type Artboard,
  type HardShadow,
  type Ink,
  type Place,
} from './artboard.js';

export type { HardShadow, Ink };

export const PHOTO_NAME = 'صورة المنتج';

export const ARABIC = /[؀-ۿ]/;

export function isArabicCopy(content: string): boolean {
  return ARABIC.test(content) || content.includes('{nameAr}');
}

export interface TypeOptions {
  /** Em size in reference px (like CSS font-size on the artboard). */
  fontPx: number;
  color: string;
  /** Default 700; latinText in Archivo Black defaults to 400, its only weight. */
  weight?: FontWeight | undefined;
  /** arText defaults to "right", latinText to "center". */
  align?: HAlign | undefined;
  /** Default "middle". */
  valign?: VAlign | undefined;
  /** Line box as a multiple of the size. Default 1. */
  lineHeight?: number | undefined;
  /** Shrink-only fit to the frame. Default true. */
  autoFit?: boolean | undefined;
  /** Thousandths of an em. */
  letterSpacing?: number | undefined;
  uppercase?: boolean | undefined;
  /** Outline around the glyphs, painted under the fill. */
  stroke?: Ink | undefined;
  /**
   * Same-colour outline that thickens heavy display type. `true` is 2.5% of
   * fontPx; a number is the ratio. Ignored when `stroke` is set.
   */
  fauxBlack?: boolean | number | undefined;
  shadow?: HardShadow | undefined;
  opacity?: number | undefined;
  /** Layer name; defaults to the id. */
  name?: string | undefined;
}

export function textElement(
  ab: Artboard,
  id: string,
  place: Place,
  content: string,
  opts: TypeOptions,
  fontToken: FontToken,
  rtl: boolean,
  defaultAlign: HAlign,
): TextElement {
  const fauxRatio =
    opts.fauxBlack === true ? 0.025 : typeof opts.fauxBlack === 'number' ? opts.fauxBlack : 0;
  const stroke = opts.stroke
    ? { color: opts.stroke.color, widthMm: ab.mm(opts.stroke.px) }
    : fauxRatio > 0
      ? { color: opts.color, widthMm: ab.mm(opts.fontPx * fauxRatio) }
      : undefined;
  return {
    id,
    type: 'text',
    name: opts.name ?? id,
    frame: ab.place(place),
    content,
    ...(opts.opacity !== undefined ? { opacity: opts.opacity } : {}),
    style: {
      ...DEFAULT_TEXT_STYLE,
      fontToken,
      sizePt: ab.fontPt(opts.fontPx),
      weight: opts.weight ?? 700,
      color: opts.color,
      align: opts.align ?? defaultAlign,
      valign: opts.valign ?? 'middle',
      lineHeight: opts.lineHeight ?? 1,
      letterSpacing: opts.letterSpacing ?? 0,
      autoFit: opts.autoFit ?? true,
      rtl,
      ...(opts.uppercase ? { uppercase: true } : {}),
      ...(stroke ? { stroke } : {}),
      ...(opts.shadow ? { shadow: shadowMm(ab, opts.shadow) } : {}),
    },
  };
}

export function arText(
  ab: Artboard,
  id: string,
  place: Place,
  content: string,
  opts: TypeOptions,
): TextElement {
  return textElement(ab, id, place, content, opts, 'cairo', true, 'right');
}

export function latinText(
  ab: Artboard,
  id: string,
  place: Place,
  content: string,
  opts: TypeOptions & { font: FontToken },
): TextElement {
  const weight = opts.weight ?? (opts.font === 'archivo' ? 400 : 700);
  return textElement(ab, id, place, content, { ...opts, weight }, opts.font, false, 'center');
}

export interface StickerOptions extends Omit<TypeOptions, 'stroke' | 'shadow' | 'fauxBlack'> {
  /** Darker outline colour. */
  edge: string;
  /** Hard shadow colour, the letter's depth. */
  depth: string;
  /** Outline width in reference px. Default 7% of fontPx. */
  edgePx?: number | undefined;
  /** Shadow drop in reference px. Default 7% of fontPx. */
  depthPx?: number | undefined;
  /** Default "cairo". Arabic copy is always Cairo. */
  font?: FontToken | undefined;
}

export function sticker3d(
  ab: Artboard,
  id: string,
  place: Place,
  content: string,
  opts: StickerOptions,
): TextElement {
  const { edge, depth, edgePx, depthPx, font, ...type } = opts;
  const styled: TypeOptions = {
    align: 'center',
    ...type,
    stroke: { color: edge, px: edgePx ?? opts.fontPx * 0.07 },
    shadow: { dx: 0, dy: depthPx ?? opts.fontPx * 0.07, blur: 0, color: depth },
  };
  return isArabicCopy(content)
    ? arText(ab, id, place, content, styled)
    : latinText(ab, id, place, content, { ...styled, font: font ?? 'cairo' });
}

export function photo(
  ab: Artboard,
  id: string,
  place: Place,
  opts: {
    fit?: ImageElement['fit'] | undefined;
    radiusPx?: number | undefined;
    opacity?: number | undefined;
  } = {},
): ImageElement {
  return {
    id,
    type: 'image',
    name: PHOTO_NAME,
    frame: ab.place(place),
    src: '',
    fit: opts.fit ?? 'contain',
    radiusMm: ab.mm(opts.radiusPx ?? 0),
    ...(opts.opacity !== undefined ? { opacity: opts.opacity } : {}),
  };
}

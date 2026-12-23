import type {
  Frame,
  LabelData,
  LabelElement,
  Mm,
  PriceElement,
  ShapeElement,
  TextElement,
  TextStyle,
} from '../types';
import { customBrandPalette, hexMix, inkOn, type BrandPalette } from './brandKit';
import { DEFAULT_PRICE_STYLE, DEFAULT_TEXT_STYLE, makeId } from './elementFactory';
import { baselineInLineBox } from './textLayout';
import type { BlockLanguage } from './adBlockTypes';

export const PAPER = '#ffffff';
export const INK = '#111827';

export type Script = 'en' | 'ar';

/** Line height of Arabic copy in blocks and badges. */
export const AR_LINE_HEIGHT = 1.15;

/** How far below the baseline Cairo's deepest letters (ي, ج, خ) reach, in em. */
export const CAIRO_INK_DESCENT_EM = 0.5;

/**
 * `fraction` of a label side, raised to `floorMm` on small stock so the wording
 * stays legible, but never past `capFraction` of the side.
 */
export function sideShare(sideMm: Mm, fraction: number, floorMm: Mm, capFraction: number): Mm {
  return Math.max(sideMm * fraction, Math.min(sideMm * capFraction, floorMm));
}

/**
 * Room to leave under an Arabic row `hMm` tall: at the size the row starts at,
 * how far Cairo's descenders reach past the bottom of its line box. Autofit
 * only shrinks text, so no line in the row reaches further.
 */
export function arabicDescenderReserve(hMm: Mm): Mm {
  const emMm = hMm / AR_LINE_HEIGHT;
  const below = emMm * AR_LINE_HEIGHT - baselineInLineBox('cairo', emMm, AR_LINE_HEIGHT);
  return Math.max(0, emMm * CAIRO_INK_DESCENT_EM - below);
}

/**
 * One row per script; bilingual stacks Arabic over English with the gap
 * between them deep enough for Cairo's descenders.
 */
export function scriptRows(
  frame: Frame,
  language: BlockLanguage,
): Array<{ script: Script; frame: Frame }> {
  if (language !== 'bilingual') return [{ script: language, frame }];
  const arH = frame.hMm * 0.5;
  const gap = arabicDescenderReserve(arH);
  return [
    { script: 'ar', frame: { ...frame, hMm: arH } },
    {
      script: 'en',
      frame: {
        ...frame,
        yMm: frame.yMm + arH + gap,
        hMm: frame.hMm - arH - gap,
      },
    },
  ];
}

export interface Wording {
  en: string;
  ar: string;
}

export const HEADLINE: Wording = { en: 'YOUR BIG OFFER', ar: 'عرضك الكبير' };

export const CALL_TO_ACTION: Wording = { en: 'SHOP THE OFFER', ar: 'تسوق العرض' };

export const OFFER_DETAILS: Wording = {
  en: 'Offer valid while stocks last · Ends {validUntil}',
  ar: 'العرض ساري حتى نفاد الكمية · ينتهي {validUntil}',
};

export const DISCOUNT: Wording = { en: '-{pctOff}%\nOFF', ar: 'خصم\n{pctOff}٪' };

/** Arabic is joined script: Cairo, right to left and never letter-spaced. */
const ARABIC_STYLE: Partial<TextStyle> = {
  fontToken: 'cairo',
  rtl: true,
  letterSpacing: 0,
  lineHeight: AR_LINE_HEIGHT,
};

export interface BlockPaint {
  headline: string;
  panel: string;
  panelInk: string;
  wasInk: string;
  badge: string;
  badgeInk: string;
  ribbon: string;
  ribbonInk: string;
  details: string;
}

/**
 * The stock colours until the brand kit is customised; then the offer colour
 * for the price panel and the burst, the primary for the call to action and
 * the ink for plain copy, with whichever ink reads best on each fill.
 */
export function blockPaint(brandColors: BrandPalette | undefined): BlockPaint {
  const brand = customBrandPalette(brandColors);
  if (!brand) {
    return {
      headline: INK,
      panel: '#ef4444',
      panelInk: '#ffffff',
      wasInk: '#fee2e2',
      badge: '#f59e0b',
      badgeInk: INK,
      ribbon: '#2563eb',
      ribbonInk: '#ffffff',
      details: '#64748b',
    };
  }
  const inks = ['#ffffff', brand.secondary, INK];
  const offerInk = inkOn(brand.accent, inks);
  return {
    headline: brand.secondary,
    panel: brand.accent,
    panelInk: offerInk,
    wasInk: hexMix(offerInk, brand.accent, 0.15),
    badge: brand.accent,
    badgeInk: offerInk,
    ribbon: brand.primary,
    ribbonInk: inkOn(brand.primary, inks),
    details: brand.secondary,
  };
}

export function shape(
  name: string,
  frame: Frame,
  fill: string,
  options: Partial<ShapeElement> = {},
): ShapeElement {
  return {
    id: makeId('shape'),
    type: 'shape',
    name,
    frame,
    shape: 'rect',
    fill,
    radiusMm: 2,
    ...options,
  };
}

function text(
  name: string,
  frame: Frame,
  content: string,
  style: Partial<TextElement['style']> = {},
): TextElement {
  return {
    id: makeId('text'),
    type: 'text',
    name,
    frame,
    content,
    style: {
      ...DEFAULT_TEXT_STYLE,
      sizePt: Math.max(10, Math.min(42, frame.hMm * 1.55)),
      weight: 700,
      align: 'center',
      ...style,
    },
  };
}

export function price(
  name: string,
  frame: Frame,
  field: PriceElement['field'],
  style: Partial<PriceElement['style']> = {},
): PriceElement {
  return {
    id: makeId('price'),
    type: 'price',
    name,
    frame,
    field,
    style: {
      ...DEFAULT_PRICE_STYLE,
      sizePt: Math.max(16, Math.min(72, frame.hMm * 1.7)),
      ...style,
    },
  };
}

/**
 * `frame` turned with the block it sits in: its centre swings about the
 * block's centre and it takes the block's rotation, so a stack stays square
 * to a tilted block.
 */
export function turnedWith(frame: Frame, block: Frame): Frame {
  const deg = block.rotationDeg ?? 0;
  const rad = (deg * Math.PI) / 180;
  const bx = block.xMm + block.wMm / 2;
  const by = block.yMm + block.hMm / 2;
  const dx = frame.xMm + frame.wMm / 2 - bx;
  const dy = frame.yMm + frame.hMm / 2 - by;
  return {
    ...frame,
    xMm: bx + dx * Math.cos(rad) - dy * Math.sin(rad) - frame.wMm / 2,
    yMm: by + dx * Math.sin(rad) + dy * Math.cos(rad) - frame.hMm / 2,
    rotationDeg: deg,
  };
}

/** One text per script row; Arabic rows are named "… (Arabic)". */
export function wordingTexts(
  name: string,
  frame: Frame,
  wording: Wording,
  language: BlockLanguage,
  style: Partial<TextStyle>,
): TextElement[] {
  return scriptRows(frame, language).map((row) =>
    row.script === 'ar'
      ? text(`${name} (Arabic)`, row.frame, wording.ar, {
          ...style,
          ...ARABIC_STYLE,
        })
      : text(name, row.frame, wording.en, style),
  );
}

/**
 * Elements alone on a white card cropped to their artwork, for the Create
 * panel's thumbnails, which resolve and draw it like any design.
 */
export function previewCard(name: string, elements: LabelElement[]): LabelData {
  const left = Math.min(...elements.map((element) => element.frame.xMm));
  const top = Math.min(...elements.map((element) => element.frame.yMm));
  const right = Math.max(...elements.map((element) => element.frame.xMm + element.frame.wMm));
  const bottom = Math.max(...elements.map((element) => element.frame.yMm + element.frame.hMm));
  const margin = Math.max(right - left, bottom - top) * 0.06;
  return {
    name,
    templateId: null,
    size: {
      widthMm: right - left + margin * 2,
      heightMm: bottom - top + margin * 2,
      sizeId: null,
    },
    productId: null,
    background: { fill: '#ffffff' },
    elements: elements.map(
      (element) =>
        ({
          ...element,
          frame: {
            ...element.frame,
            xMm: element.frame.xMm - left + margin,
            yMm: element.frame.yMm - top + margin,
          },
        }) as LabelElement,
    ),
  };
}

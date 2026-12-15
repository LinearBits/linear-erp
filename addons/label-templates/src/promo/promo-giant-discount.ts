import type { Gradient, TextElement } from '../model.js';
import type { LabelTemplate, TemplateSizeContext } from '../types.js';
import { arText, artboard, backdrop, gradient, palette, theme } from './kit.js';

const BOLD_RED = theme('bold-red', 'أحمر جريء', {
  accent: '#cc0000',
  accentInk: '#ffffff',
  ink: '#ffffff',
  muted: '#ffd6d6',
  paper: '#cc0000',
});
const BLACK_YELLOW = theme('black-yellow', 'أسود وأصفر', {
  accent: '#ffd60a',
  accentInk: '#111111',
  ink: '#ffd60a',
  muted: '#bfa100',
  paper: '#111111',
});
const YELLOW_RED = theme('yellow-red', 'أصفر وأحمر', {
  accent: '#d90000',
  accentInk: '#ffffff',
  ink: '#d90000',
  muted: '#8a6d00',
  paper: '#ffd60a',
});

interface Colours {
  background: Gradient;
  type: string;
}

const colours = palette<Colours>({
  [BOLD_RED.id]: {
    background: gradient('#d60a0a', '#c20000'),
    type: '#ffffff',
  },
  [BLACK_YELLOW.id]: {
    background: gradient('#1a1a1a', '#0a0a0a'),
    type: '#ffd60a',
  },
  [YELLOW_RED.id]: {
    background: gradient('#ffdd2e', '#ffcf00'),
    type: '#d90000',
  },
});

/**
 * Same-colour outline that thickens Cairo Bold, as a share of the size. Past
 * about 3.2% the mitre of a corner inside the medial ص pokes a tick out
 * under the baseline in every renderer.
 */
const WEIGHT = 0.03;

interface Ink {
  width: number;
  /** Above and below the line box's centre. */
  top: number;
  bottom: number;
  /** Ink centre right of the advance centre. */
  shift: number;
}

/** Ink of the outlined copy in ems; the م tail hangs well below the figures. */
const LINE: Ink = { width: 3.881, top: 0.344, bottom: 0.713, shift: 0.006 };
const WORD: Ink = { width: 2.091, top: 0.344, bottom: 0.713, shift: -0.011 };
const FIGURES: Ink = { width: 1.483, top: 0.341, bottom: 0.409, shift: -0.004 };

/** Labels narrower than this (width ÷ height) stack «خصم» over «٥٠٪». */
const STACK_BELOW = 1.8;

/** The reference: one line filling the banner, «خصم» right, «٥٠٪» left. */
function giantLine(size: TemplateSizeContext, type: string): TextElement[] {
  const { widthMm: w, heightMm: h } = size;
  const ab = artboard(size, w, h);
  // 58.6% of the height at 5:2, where the width also binds; longer strips
  // have width to spare, so the line grows towards 70% of the height.
  const stretch = Math.min(1, Math.max(0, (w / h - 2.5) / 1.5));
  const fill = 0.586 + 0.114 * stretch;
  const em = Math.min((w * 0.86) / LINE.width, (h * fill) / (LINE.top + LINE.bottom));
  // The reference's ink centre sits at 325/640 of the height.
  const centre = h * (325 / 640) - ((LINE.bottom - LINE.top) / 2) * em;
  const boxH = Math.min(1.3 * em, 2 * Math.min(centre, h - centre));
  return [
    arText(
      ab,
      'headline',
      [w * 0.025 - LINE.shift * em, centre - boxH / 2, w * 0.95, boxH],
      'خصم ٥٠٪',
      {
        fontPx: em,
        color: type,
        align: 'center',
        stroke: { color: type, px: em * WEIGHT },
        name: 'عنوان الخصم',
      },
    ),
  ];
}

/** Portrait and square labels: the word over figures set to the same width. */
function stackedLockup(size: TemplateSizeContext, type: string): TextElement[] {
  const { widthMm: w, heightMm: h } = size;
  const ab = artboard(size, w, h);
  const figureScale = WORD.width / FIGURES.width;
  const pitch = WORD.bottom + 0.12 + FIGURES.top * figureScale;
  const blockEm = WORD.top + pitch + FIGURES.bottom * figureScale;
  const em = Math.min((w * 0.86) / WORD.width, (h * 0.83) / blockEm);
  const wordCentre = (h - blockEm * em) / 2 + WORD.top * em;
  const line = (
    id: string,
    name: string,
    content: string,
    ink: Ink,
    centre: number,
    px: number,
  ) => {
    // One line with a little slack: the two boxes stay apart, so retyped
    // copy shrinks or wraps inside its own box instead of into the other.
    const boxH = Math.min(1.04 * px, 2 * Math.min(centre, h - centre));
    return arText(ab, id, [w * 0.02 - ink.shift * px, centre - boxH / 2, w * 0.96, boxH], content, {
      fontPx: px,
      color: type,
      align: 'center',
      stroke: { color: type, px: px * WEIGHT },
      name,
    });
  };
  return [
    line('headline', 'كلمة الخصم', 'خصم', WORD, wordCentre, em),
    line('percent', 'نسبة الخصم', '٥٠٪', FIGURES, wordCentre + pitch * em, em * figureScale),
  ];
}

export const PROMO_GIANT_DISCOUNT: LabelTemplate = {
  id: 'promo-giant-discount',
  name: 'خصم عريض',
  category: 'sale',
  description: 'بانر بسيط بكلمة «خصم» ونسبة ٥٠٪ بخط عريض جدًا يملأ المساحة كلها.',
  bestFor: 'بانرات المتاجر الإلكترونية وإعلانات الخصم السريعة',
  tags: ['عربي', 'خصم', 'خصومات', 'بانر', 'banner', 'sale', 'social', 'rtl'],
  defaultSizeId: 'banner-5x2',
  suitedSizes: ['social', 'custom'],
  themes: [BOLD_RED, BLACK_YELLOW, YELLOW_RED],
  rtl: true,
  build(size, t) {
    const p = colours(t);
    const elements =
      size.widthMm / size.heightMm >= STACK_BELOW
        ? giantLine(size, p.type)
        : stackedLockup(size, p.type);
    return { background: backdrop(p.background), elements };
  },
};

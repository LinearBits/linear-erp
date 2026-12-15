import type { LabelTemplate, TemplateSizeContext } from '../types.js';
import {
  arText,
  artboard,
  backdrop,
  latinText,
  palette,
  path,
  theme,
  wedge,
  type Pin,
} from './kit.js';

const LIME_RED = theme('lime-red', 'ليموني وأحمر', {
  accent: '#ff3131',
  accentInk: '#ffffff',
  ink: '#111111',
  muted: '#3f6b2a',
  paper: '#7ed957',
});
const SUN_NAVY = theme('sun-navy', 'أصفر وكحلي', {
  accent: '#1d3557',
  accentInk: '#ffffff',
  ink: '#1d3557',
  muted: '#6b5a1a',
  paper: '#ffd23f',
});
const CREAM_BERRY = theme('cream-berry', 'كريمي وتوتي', {
  accent: '#e63973',
  accentInk: '#ffffff',
  ink: '#2b1b24',
  muted: '#8a6f78',
  paper: '#fff4e6',
});

/** A hard drop that lifts white type off a pale ground; none on bold grounds. */
const depth = palette<{ shadow?: string | undefined }>({
  [LIME_RED.id]: {},
  [SUN_NAVY.id]: {},
  [CREAM_BERRY.id]: { shadow: '#2b1b24' },
});

interface LockupPart {
  left: number;
  bottom: number;
  w: number;
  h: number;
  fontPx: number;
  outline: number;
}

/**
 * The "25 %/OFF" lockup in px from its ink centre. The 25 sets flush right
 * and the %/OFF column flush left of a 30 px gutter, so retyped copy grows
 * away from it, and bottom valign keeps baselines put when autoFit shrinks
 * a longer value. The % caps line up with the 5's and OFF sits on the 25's
 * baseline. Oswald 700 in em: ink starts 0.045 inside a left-set line and
 * ends 0.033 inside a right-set "25", a one-line box ends 0.048 under the
 * baseline, flat caps rise 0.81.
 */
const LOCKUP = {
  value: {
    left: -375.1,
    bottom: 155.6,
    w: 420,
    h: 360,
    fontPx: 345,
    outline: 16,
  },
  sign: { left: 56.3, bottom: -8.2, w: 160, h: 170, fontPx: 154, outline: 14 },
  off: { left: 56.3, bottom: 146.4, w: 270, h: 170, fontPx: 154, outline: 14 },
} satisfies Record<string, LockupPart>;

interface Layout {
  board: readonly [number, number];
  /** Width and height of the wedge in the top-left corner. */
  wedge: readonly [number, number];
  /** Ink centre of the lockup on the board, and its scale. */
  lockup: { x: number; y: number; scale: number };
  headline: Pin & { fontPx: number };
}

/** Square and portrait labels: the lockup across the wedge, the word below. */
const STACK: Layout = {
  board: [800, 800],
  wedge: [790, 456],
  lockup: { x: 440, y: 238, scale: 1 },
  headline: { cx: 400, cy: 622, w: 680, h: 160, fontPx: 94 },
};

/** Stories and skyscrapers: a longer wedge, a larger word in the ground below. */
const TALL: Layout = {
  board: [800, 1422],
  wedge: [790, 840],
  lockup: { x: 440, y: 440, scale: 1 },
  headline: { cx: 400, cy: 1100, w: 700, h: 240, fontPx: 150 },
};

/** Banners and leaderboards: the lockup across the wedge, the word to its right. */
const ROW: Layout = {
  board: [1600, 540],
  wedge: [880, 470],
  lockup: { x: 424, y: 270, scale: 1.1 },
  headline: { cx: 1206, cy: 252, w: 700, h: 220, fontPx: 150 },
};

function layoutFor(size: TemplateSizeContext): Layout {
  const aspect = size.widthMm / size.heightMm;
  if (aspect >= 2) return ROW;
  return aspect < 0.7 ? TALL : STACK;
}

export const PROMO_SLANTED_PERCENT: LabelTemplate = {
  id: 'promo-slanted-percent',
  name: 'الخصم المائل',
  category: 'sale',
  description: 'بوست مربع بمثلث مائل ورقم خصم ضخم بحروف محددة وكلمة «خصومات» في الأسفل.',
  bestFor: 'إعلانات الخصومات السريعة على إنستجرام وفيسبوك',
  tags: [
    'عربي',
    'خصومات',
    'نسبة الخصم',
    'تخفيضات',
    'sale',
    'percent off',
    'social',
    'instagram',
    'rtl',
  ],
  defaultSizeId: 'social-1x1',
  suitedSizes: ['social', 'custom'],
  themes: [LIME_RED, SUN_NAVY, CREAM_BERRY],
  rtl: true,
  build(size, t) {
    const layout = layoutFor(size);
    const [wedgeW, wedgeH] = layout.wedge;
    const { x, y, scale } = layout.lockup;
    const ab = artboard(size, ...layout.board);
    // The lockup's centre moves with the label but its parts keep their
    // offsets at the type scale, so the baselines stay locked on any shape.
    const inLockup = (part: LockupPart): Pin => ({
      cx: x + ((part.left + part.w / 2) * scale * ab.px) / ab.sx,
      cy: y + ((part.bottom - part.h / 2) * scale * ab.px) / ab.sy,
      w: part.w * scale,
      h: part.h * scale,
    });
    const { shadow } = depth(t);
    const lettering = (part: LockupPart) => ({
      font: 'oswald' as const,
      fontPx: part.fontPx * scale,
      color: t.accentInk,
      valign: 'bottom' as const,
      stroke: { color: t.accent, px: part.outline * scale },
      ...(shadow ? { shadow: { dx: 6 * scale, dy: 8 * scale, color: shadow } } : {}),
    });
    const { fontPx, ...headline } = layout.headline;
    return {
      background: backdrop(t.paper),
      elements: [
        path(
          ab,
          'wedge',
          [0, 0, wedgeW, wedgeH],
          wedge({ w: wedgeW * ab.sx, h: wedgeH * ab.sy, radius: 22 * ab.px }),
          { fill: t.accent, name: 'المثلث المائل' },
        ),
        latinText(ab, 'percent-value', inLockup(LOCKUP.value), '25', {
          ...lettering(LOCKUP.value),
          align: 'right',
          name: 'نسبة الخصم',
        }),
        latinText(ab, 'percent-sign', inLockup(LOCKUP.sign), '%', {
          ...lettering(LOCKUP.sign),
          align: 'left',
          name: 'علامة النسبة',
        }),
        latinText(ab, 'off', inLockup(LOCKUP.off), 'OFF', {
          ...lettering(LOCKUP.off),
          align: 'left',
          letterSpacing: 60,
          name: 'كلمة OFF',
        }),
        arText(ab, 'headline', headline, 'خصومات', {
          fontPx,
          color: t.ink,
          align: 'center',
          fauxBlack: true,
          name: 'العنوان',
        }),
      ],
    };
  },
};

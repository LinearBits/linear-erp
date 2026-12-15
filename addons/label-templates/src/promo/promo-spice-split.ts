import type { Frame } from '../model.js';
import type { LabelTemplate } from '../types.js';
import {
  SPICE_BOX_DEFAULTS,
  arText,
  artboard,
  backdrop,
  brush,
  gradient,
  latinText,
  palette,
  path,
  photo,
  shape,
  theme,
  type Artboard,
  type Box,
  type Pin,
} from './kit.js';

const SPICE_RED = theme('spice-red', 'بهارات حمراء', {
  accent: '#a61e24',
  accentInk: '#f3c67b',
  ink: '#140a0a',
  muted: '#d7262b',
  paper: '#f6cc8c',
});
const ZAATAR_OLIVE = theme('zaatar-olive', 'زعتر وزيتون', {
  accent: '#3f5b2b',
  accentInk: '#efe3c2',
  ink: '#0f140b',
  muted: '#3f5b2b',
  paper: '#efe3c2',
});

const colours = palette({
  [SPICE_RED.id]: {
    left: gradient('#f6cc8c', '#eeb86c'),
    right: gradient('#a61e24', '#8b161b'),
    leftHeadline: '#d7262b',
    rightHeadline: '#f3c67b',
    number: '#111111',
    copy: '#f3c67b',
    cta: '#d42b2b',
    ctaText: '#f3c67b',
    photoShadow: '#3b1a0a',
  },
  [ZAATAR_OLIVE.id]: {
    left: gradient('#efe3c2', '#e6d5a8'),
    right: gradient('#3f5b2b', '#2f4520'),
    leftHeadline: '#3f5b2b',
    rightHeadline: '#efe3c2',
    number: '#0f140b',
    copy: '#efe3c2',
    cta: '#3f5b2b',
    ctaText: '#efe3c2',
    photoShadow: '#1f2a12',
  },
});

const REF_W = 1160;
const REF_H = 1450;
/** Where the sand half meets the red half. */
const SPLIT = 578;
/** Each half sets its type on its own centre line. */
const LEFT_AXIS = SPLIT / 2;
const RIGHT_AXIS = (SPLIT + REF_W) / 2;
const HEADLINE_PX = 142;
/** The two rows of the footer share centre lines across the split. */
const ROW_BIG = 1140;
const ROW_SMALL = 1325;

const PHOTO: Box = [SPLIT - 515, 330, 1030, 620];
/**
 * Soft contact shadow from stacked ellipses, so canvas, SVG and PDF (which
 * has no blur) all draw it alike. Opacity tapers from a whisper at the rim to
 * the core, which keeps each ring's step below what the eye picks out as a
 * band on the light half.
 */
const SHADOW_RINGS = Array.from({ length: 12 }, (_, i) => {
  const t = i / 11;
  return {
    w: 480 - 260 * t,
    h: 84 - 50 * t,
    opacity: 0.01 + 0.024 * t ** 1.2,
  };
});

/** A box centred on a reference point, sized at the type scale. */
const pin = (cx: number, cy: number, w: number, h: number): Pin => ({
  cx,
  cy,
  w,
  h,
});

/** A box glued to the left edge, sized at the type scale, centred on `cy`. */
function leftEdge(
  ab: Artboard,
  x: number,
  cy: number,
  w: number,
  h: number,
  rotationDeg: number,
): Frame {
  return {
    xMm: x * ab.px,
    yMm: cy * ab.sy - (h * ab.px) / 2,
    wMm: w * ab.px,
    hMm: h * ab.px,
    rotationDeg,
  };
}

/** A shadow ring under the photo, sized like a square product photo in it. */
function shadowRing(ab: Artboard, ring: { w: number; h: number }): Frame {
  const [x, y, w, h] = PHOTO;
  const scale = Math.min(w * ab.sx, h * ab.sy) / h;
  const bottom = (y + h / 2) * ab.sy + (h / 2) * scale;
  const cx = (x + w / 2 - 8) * ab.sx;
  const cy = bottom - 45 * scale;
  return {
    xMm: cx - (ring.w * scale) / 2,
    yMm: cy - (ring.h * scale) / 2,
    wMm: ring.w * scale,
    hMm: ring.h * scale,
  };
}

export const PROMO_SPICE_SPLIT: LabelTemplate = {
  id: 'promo-spice-split',
  name: 'جرّب اللذّة',
  category: 'ads',
  description:
    'ملصق مقسوم بين لون رملي وأحمر بعنوان «جرّب اللذّة» وصورة المنتج في المنتصف ونسبة خصم كبيرة وزر «تسوّق الآن».',
  bestFor: 'إعلانات البهارات ومنتجات العطارة على السوشيال ميديا',
  tags: ['عربي', 'عطارة', 'بهارات', 'جرب اللذة', 'تسوق الآن', 'خصم', 'poster', 'social', 'rtl'],
  defaultSizeId: 'social-4x5',
  suitedSizes: ['social', 'sign', 'custom'],
  themes: [SPICE_RED, ZAATAR_OLIVE],
  rtl: true,
  seedProduct: true,
  defaults: SPICE_BOX_DEFAULTS,
  build(size, t) {
    const ab = artboard(size, REF_W, REF_H);
    const p = colours(t);
    return {
      background: backdrop(p.left),
      elements: [
        shape(ab, 'right-half', 'rect', [SPLIT, 0, REF_W - SPLIT, REF_H], {
          gradient: p.right,
        }),
        arText(ab, 'headline-left', pin(LEFT_AXIS, 215, 400, 190), 'اللذّة', {
          fontPx: HEADLINE_PX,
          color: p.leftHeadline,
          align: 'center',
          fauxBlack: true,
        }),
        arText(ab, 'headline-right', pin(RIGHT_AXIS, 215, 340, 190), 'جرّب', {
          fontPx: HEADLINE_PX,
          color: p.rightHeadline,
          align: 'center',
          fauxBlack: true,
        }),
        ...SHADOW_RINGS.map((ring, i) =>
          shape(ab, `photo-shadow-${i + 1}`, 'ellipse', shadowRing(ab, ring), {
            fill: p.photoShadow,
            opacity: ring.opacity,
            name: 'ظل المنتج',
          }),
        ),
        photo(ab, 'photo', PHOTO),
        latinText(ab, 'pct', pin(LEFT_AXIS, ROW_BIG + 3, 460, 190), '{pctOff}%', {
          font: 'archivo',
          fontPx: 184,
          color: p.number,
          letterSpacing: -50,
        }),
        arText(ab, 'brand', pin(RIGHT_AXIS, ROW_BIG - 12, 520, 240), 'مع بهارات\nعطارة النور', {
          fontPx: 96,
          color: p.copy,
          align: 'center',
          lineHeight: 1.12,
          fauxBlack: 0.015,
        }),
        arText(
          ab,
          'pct-line',
          pin(RIGHT_AXIS, ROW_SMALL - 8, 540, 80),
          'مع خصم يصل إلى {pctOff}٪',
          { fontPx: 52, color: p.copy, align: 'center' },
        ),
        path(ab, 'cta-brush', leftEdge(ab, 0, ROW_SMALL, 395, 110, -2), brush({ w: 395, h: 110 }), {
          fill: p.cta,
        }),
        arText(ab, 'cta', leftEdge(ab, 50, ROW_SMALL + 1, 300, 80, -2), 'تسوّق الآن', {
          fontPx: 57,
          color: p.ctaText,
          align: 'center',
        }),
      ],
    };
  },
};

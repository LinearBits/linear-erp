import type { LabelTemplate, TemplateSizeContext } from '../types.js';
import { onSaleOnly } from '../elements.js';
import {
  BASMATI_RICE_DEFAULTS,
  arText,
  artboard,
  backdrop,
  gradient,
  latinText,
  mirrorRays,
  mirrorVertices,
  palette,
  path,
  shape,
  theme,
  toVertices,
  type Artboard,
  type Box,
  type Pt,
  type RaySpec,
} from './kit.js';

const RED_GOLD = theme('red-gold', 'أحمر ذهبي', {
  accent: '#f7d774',
  accentInk: '#b3121a',
  ink: '#ffffff',
  muted: '#ffe9a8',
  paper: '#d10a0a',
});
const NAVY_GOLD = theme('navy-gold', 'كحلي ذهبي', {
  accent: '#f7d774',
  accentInk: '#0f2a5c',
  ink: '#ffffff',
  muted: '#ffe9a8',
  paper: '#173a7a',
});

const colours = palette({
  [RED_GOLD.id]: {
    background: gradient('#d10a0a', '#b80000'),
    glow: '#ff4a3d',
    gold: gradient('#f7d774', '#c8921a'),
    goldLight: '#f7d774',
    goldDeep: '#c8921a',
    badgePanel: '#b3121a',
    badgeText: '#ffe9a8',
    depth: '#7d0000',
  },
  [NAVY_GOLD.id]: {
    background: gradient('#173a7a', '#0b1f45'),
    glow: '#3d6fd1',
    gold: gradient('#f7d774', '#c8921a'),
    goldLight: '#f7d774',
    goldDeep: '#c8921a',
    badgePanel: '#0f2a5c',
    badgeText: '#ffe9a8',
    depth: '#06132e',
  },
});

/** The reference leaderboard, in px. */
const REF_W = 1600;
const REF_H = 320;
/** Width of the composition itself, splashes included, centred on the artboard. */
const CONTENT_W = 1180;
/**
 * Narrowest the composition gets: on labels narrower than the reference the
 * splashes tuck in towards the headline, so everything else grows.
 */
const MIN_CONTENT_W = 1000;
/** How far the rows may drift apart on labels taller than 5:1. */
const MAX_SPREAD = 1.5;

const HEADLINE_PX = 124;

/** Centre lines of the rows, which move apart on taller labels. */
const ROW = { badge: 46, headline: 128, rule: 189, product: 248, splash: 165 };

/** Left splash: three dashes fanning towards the headline. */
const SPLASH: RaySpec[] = [
  { cx: 330, cy: 118, w: 95, h: 18, angle: 25 },
  { cx: 315, cy: 165, w: 105, h: 18 },
  { cx: 330, cy: 212, w: 95, h: 18, angle: -25 },
];

/** Concentric soft steps of the centre glow: [w, h] around (800, 160). */
const GLOW: ReadonlyArray<readonly [number, number]> = [
  [800, 320],
  [660, 270],
  [520, 220],
  [390, 170],
  [260, 120],
];

/**
 * A teardrop in a w x h px box: a sharp tip whose straight sides run tangent
 * into a round head h thick, so the head has no shoulder.
 */
function teardrop(w: number, h: number, head: 'left' | 'right' = 'right', segments = 20): Pt[] {
  const r = Math.min(w, h) / 2;
  const cx = w - r;
  const cy = h / 2;
  const beta = Math.acos(r / Math.max(cx, r));
  const points: Pt[] = [{ x: 0, y: cy }];
  for (let s = 0; s <= segments; s += 1) {
    const theta = Math.PI + beta + ((2 * Math.PI - 2 * beta) * s) / segments;
    points.push({ x: cx + r * Math.cos(theta), y: cy + r * Math.sin(theta) });
  }
  const vertices = toVertices(points, w, h);
  return head === 'left' ? mirrorVertices(vertices) : vertices;
}

interface Stage {
  ab: Artboard;
  /** A reference box moved with its row, whose centre line is `rowY`. */
  box(box: Box, rowY: number): Box;
  /** A reference point moved with its row. */
  point(x: number, y: number, rowY: number): { cx: number; cy: number };
  spread: number;
  /** How far each splash moves in towards the headline, in px. */
  tuck: number;
}

/**
 * Maps the reference leaderboard onto any label without distorting it: one
 * uniform scale fits the composition, which stays centred. On labels narrower
 * than the reference the splashes tuck in first, and on labels taller than
 * 5:1 the rows (badge, headline, rule, product) move apart a little instead
 * of stretching. At 5:1 this is exactly the reference.
 */
function stage(size: TemplateSizeContext): Stage {
  const contentW = Math.min(
    CONTENT_W,
    Math.max(MIN_CONTENT_W, (size.widthMm / size.heightMm) * REF_H),
  );
  const scale = Math.min(size.widthMm / contentW, size.heightMm / REF_H);
  const width = size.widthMm / scale;
  const height = size.heightMm / scale;
  const spread = Math.min(MAX_SPREAD, height / REF_H);
  const mapX = (x: number) => width / 2 + (x - REF_W / 2);
  const mapY = (y: number, rowY: number) => height / 2 + (rowY - REF_H / 2) * spread + (y - rowY);
  return {
    ab: artboard(size, width, height),
    box: ([x, y, w, h, rotationDeg], rowY) => [mapX(x), mapY(y, rowY), w, h, rotationDeg],
    point: (x, y, rowY) => ({ cx: mapX(x), cy: mapY(y, rowY) }),
    spread,
    tuck: (CONTENT_W - contentW) / 2,
  };
}

export const PROMO_DISCOUNT_LEADERBOARD: LabelTemplate = {
  id: 'promo-discount-leaderboard',
  name: 'شريط الخصم الذهبي',
  category: 'sale',
  description: 'بانر عريض بشارة ذهبية لاسم المتجر ونسبة خصم كبيرة واسم المنتج تحت خط ذهبي رفيع.',
  bestFor: 'أعلى صفحات المتاجر الإلكترونية وتطبيقات التوصيل',
  tags: ['عربي', 'عطارة', 'خصم', 'بانر', 'leaderboard', 'web banner', 'social', 'rtl'],
  defaultSizeId: 'leaderboard-5x1',
  suitedSizes: ['social', 'custom'],
  themes: [RED_GOLD, NAVY_GOLD],
  rtl: true,
  seedProduct: true,
  defaults: BASMATI_RICE_DEFAULTS,
  build(size, t) {
    const { ab, box, point, spread, tuck } = stage(size);
    const p = colours(t);
    const splash = SPLASH.map((spec) => ({ ...spec, cx: spec.cx + tuck }));
    /** Gold that brightens towards a dash's round head. */
    const towardsHead = (head: RaySpec['head']) =>
      head === 'left' ? gradient(p.goldLight, p.goldDeep, 0) : gradient(p.goldDeep, p.goldLight, 0);
    const headline = {
      fontPx: HEADLINE_PX,
      color: t.ink,
      fauxBlack: true,
      shadow: { dy: 5, color: p.depth },
    };
    return {
      background: backdrop(p.background),
      elements: [
        ...GLOW.map(([w, h], i) =>
          shape(
            ab,
            i === 0 ? 'glow' : `glow-${i + 1}`,
            'ellipse',
            box([800 - w / 2, 160 - (h * spread) / 2, w, h * spread], 160),
            { fill: p.glow, opacity: 0.025, name: 'توهج' },
          ),
        ),
        ...[...splash, ...mirrorRays(splash, REF_W / 2)].map((spec, i) =>
          path(
            ab,
            `splash-${i + 1}`,
            {
              ...point(spec.cx, spec.cy, ROW.splash),
              w: spec.w,
              h: spec.h,
              rotationDeg: spec.angle,
            },
            teardrop(spec.w, spec.h, spec.head),
            { gradient: towardsHead(spec.head), name: 'رشة ذهبية' },
          ),
        ),
        shape(ab, 'badge', 'ribbon', box([618, 20, 364, 52], ROW.badge), {
          gradient: p.gold,
          shadow: { dy: 4, color: p.depth },
          name: 'شريط الشارة',
        }),
        shape(ab, 'badge-panel', 'rect', box([664, 25, 272, 42], ROW.badge), {
          fill: p.badgePanel,
          radiusPx: 4,
          name: 'لوحة الشارة',
        }),
        // Frames only a little taller than a line: a long name shrinks on
        // one line instead of wrapping out of its panel or onto the rule.
        arText(ab, 'store', box([672, 24, 256, 36], ROW.badge), 'عطارة النور', {
          fontPx: 32,
          color: p.badgeText,
          align: 'center',
          name: 'اسم المتجر',
        }),
        // The rule parts around the tail of the م in خصم.
        path(ab, 'rule-left', box([512, 185, 262, 8], ROW.rule), teardrop(262, 8, 'right'), {
          gradient: towardsHead('right'),
          name: 'خط ذهبي يسار',
        }),
        path(ab, 'rule-right', box([819, 185, 262, 8], ROW.rule), teardrop(262, 8, 'left'), {
          gradient: towardsHead('left'),
          name: 'خط ذهبي يمين',
        }),
        // Left-aligned so the word hugs the gap beside the number.
        onSaleOnly(
          arText(ab, 'discount', box([782.5, 63, 300, 130], ROW.headline), 'خصم', {
            ...headline,
            align: 'left',
            name: 'خصم',
          }),
        ),
        latinText(ab, 'pct', box([459.5, 63, 305, 130], ROW.headline), '{pctOff}%', {
          ...headline,
          font: 'cairo',
          align: 'right',
          name: 'نسبة الخصم',
        }),
        arText(ab, 'footer', box([470, 214, 660, 68], ROW.product), 'على {nameAr}', {
          fontPx: 64,
          color: t.ink,
          align: 'center',
          name: 'المنتج',
        }),
      ],
    };
  },
};

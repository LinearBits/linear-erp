import type { Frame, Gradient } from '../model.js';
import type { LabelTemplate } from '../types.js';
import { onSaleOnly } from '../elements.js';
import {
  BASMATI_RICE_DEFAULTS,
  arText,
  artboard,
  backdrop,
  fitToUnit,
  gradient,
  latinText,
  mirrorVertices,
  palette,
  path,
  theme,
  type Artboard,
  type TypeOptions,
  type Pt,
} from './kit.js';

const REF_W = 810;
const REF_H = 1440;
const MID = REF_W / 2;

const RED = theme('red', 'أحمر', {
  accent: '#ffd36b',
  accentInk: '#d40500',
  ink: '#ffffff',
  muted: '#ffd36b',
  paper: '#ec1b0f',
});
const WHITE = theme('white', 'أبيض', {
  accent: '#d80000',
  accentInk: '#ffffff',
  ink: '#d80000',
  muted: '#e09b1f',
  paper: '#ffffff',
});
const YELLOW = theme('yellow', 'أصفر', {
  accent: '#e0a82e',
  accentInk: '#ffffff',
  ink: '#ffffff',
  muted: '#b27812',
  paper: '#ffe12e',
});

interface Colours {
  background: Gradient;
  text: string;
  gold: Gradient;
  /** Warm tone for a hard drop under the lettering, or none. */
  depth: string | null;
}

const colours = palette<Colours>({
  [RED.id]: {
    background: gradient('#ec1b0f', '#d40500'),
    text: '#ffffff',
    gold: gradient('#ffd36b', '#e09b1f'),
    depth: null,
  },
  [WHITE.id]: {
    background: gradient('#ffffff', '#f4f4f4'),
    text: '#d80000',
    gold: gradient('#ffd36b', '#e09b1f'),
    depth: null,
  },
  [YELLOW.id]: {
    background: gradient('#ffe12e', '#f5cc00'),
    text: '#ffffff',
    gold: gradient('#e0a82e', '#b27812'),
    depth: '#cf9c00',
  },
});

/**
 * Places ref-px boxes in a centred column around a vertical anchor: the
 * anchor's y scales with the label height, while x (about the centre line)
 * and every offset from the anchor use the type scale, so ornaments stay
 * glued to the lettering they belong to on any label shape.
 */
function cluster(ab: Artboard, anchorY: number) {
  const x = (refX: number) => ab.size.widthMm / 2 + (refX - MID) * ab.px;
  const y = (refY: number) => anchorY * ab.sy + (refY - anchorY) * ab.px;
  return {
    box: (bx: number, by: number, bw: number, bh: number): Frame => ({
      xMm: x(bx),
      yMm: y(by),
      wMm: bw * ab.px,
      hMm: bh * ab.px,
    }),
    pin: (cx: number, cy: number, w: number, h: number, rot = 0): Frame => ({
      xMm: x(cx) - (w * ab.px) / 2,
      yMm: y(cy) - (h * ab.px) / 2,
      wMm: w * ab.px,
      hMm: h * ab.px,
      ...(rot ? { rotationDeg: rot } : {}),
    }),
  };
}

/**
 * Outline of a stroke along a smooth centreline whose width follows
 * `widthAt(t)`, t being 0..1 of the arc length, with optional round caps.
 * Each sample is pushed out along its own normal, so densely sampled curves
 * keep their full width on both sides.
 */
function ribbon(
  line: readonly Pt[],
  widthAt: (t: number) => number,
  caps: { start?: boolean | undefined; end?: boolean | undefined },
  capSegments = 16,
): Pt[] {
  const count = line.length;
  const along = [0];
  for (let i = 1; i < count; i += 1) {
    along.push(
      along[i - 1]! + Math.hypot(line[i]!.x - line[i - 1]!.x, line[i]!.y - line[i - 1]!.y),
    );
  }
  const total = along[count - 1] || 1;
  const normals = line.map((_, i) => {
    const a = line[Math.max(0, i - 1)];
    const b = line[Math.min(count - 1, i + 1)];
    const length = Math.hypot(b!.x - a!.x, b!.y - a!.y) || 1;
    return { x: -(b!.y - a!.y) / length, y: (b!.x - a!.x) / length };
  });
  const halves = along.map((d) => Math.max(0, widthAt(d / total)) / 2);
  const side = (sign: 1 | -1) =>
    line.map((point, i) => ({
      x: point.x + sign * normals[i]!.x * halves[i]!,
      y: point.y + sign * normals[i]!.y * halves[i]!,
    }));
  const cap = (i: number, from: number): Pt[] =>
    Array.from({ length: capSegments - 1 }, (_, s) => {
      const theta = from - (Math.PI * (s + 1)) / capSegments;
      return {
        x: line[i]!.x + Math.cos(theta) * halves[i]!,
        y: line[i]!.y + Math.sin(theta) * halves[i]!,
      };
    });
  const angleOf = (i: number) => Math.atan2(normals[i]!.y, normals[i]!.x);
  const outline = [
    ...side(1),
    ...(caps.end && halves[count - 1]! > 0 ? cap(count - 1, angleOf(count - 1)) : []),
    ...side(-1).reverse(),
    ...(caps.start && halves[0]! > 0 ? cap(0, angleOf(0) + Math.PI) : []),
  ];
  return outline.filter((point, i) => {
    const next = outline[(i + 1) % outline.length];
    return Math.hypot(point.x - next!.x, point.y - next!.y) > 1e-6;
  });
}

/**
 * A brush teardrop w x h px: a needle tip swelling into a round head on the
 * `head` side. The width eases into the head so the cap joins without a kink.
 */
function teardrop(w: number, h: number, head: 'left' | 'right'): Pt[] {
  const r = h / 2;
  const line = Array.from({ length: 25 }, (_, s) => ({
    x: ((w - r) * s) / 24,
    y: r,
  }));
  const vertices = fitToUnit(
    ribbon(line, (t) => h * Math.pow(Math.sin((t * Math.PI) / 2), 1.3), {
      end: true,
    }),
  );
  return head === 'left' ? mirrorVertices(vertices) : vertices;
}

/**
 * One half of the smile in a w x h px box: a round, full-bodied outer end at
 * the top-left sweeping down an elliptical arc to a needle tip at the
 * bottom-right, where it arrives flat. `mirror` gives the right half.
 */
function smileHalf(w: number, h: number, thickness: number, mirror: boolean): Pt[] {
  const from = (158 * Math.PI) / 180;
  const to = Math.PI / 2;
  const r = thickness / 2;
  const spanX = Math.cos(to) - Math.cos(from);
  const spanY = Math.sin(to) - Math.sin(from);
  const line = Array.from({ length: 49 }, (_, s) => {
    const theta = from + ((to - from) * s) / 48;
    return {
      x: r + ((Math.cos(theta) - Math.cos(from)) / spanX) * (w - r),
      y: r + ((Math.sin(theta) - Math.sin(from)) / spanY) * (h - r),
    };
  });
  const vertices = fitToUnit(
    ribbon(line, (t) => thickness * Math.pow(Math.cos((t * Math.PI) / 2), 0.8), { start: true }),
  );
  return mirror ? mirrorVertices(vertices) : vertices;
}

/** Left splash beside «خصم»; the right one mirrors it. Round heads aim at the word. */
const SPLASH = [
  { cx: 58, cy: 228, angle: 35 },
  { cx: 55, cy: 284, angle: 0 },
  { cx: 58, cy: 340, angle: -35 },
] as const;
const DASH_W = 74;
const DASH_H = 19;

export const PROMO_DISCOUNT_SMILE: LabelTemplate = {
  id: 'promo-discount-smile',
  name: 'ابتسامة الخصم',
  category: 'sale',
  description: 'ستوري طولية بكلمة «خصم» ونسبة خصم ضخمة تحتها ابتسامة ذهبية واسم المنتج في الأسفل.',
  bestFor: 'ستوري إنستجرام وحالة واتساب لعروض المنتج الواحد',
  tags: ['عربي', 'عطارة', 'ستوري', 'خصم', 'أرز', 'story', 'social', 'rtl'],
  defaultSizeId: 'story-9x16',
  suitedSizes: ['social', 'custom'],
  themes: [RED, WHITE, YELLOW],
  rtl: true,
  seedProduct: true,
  defaults: BASMATI_RICE_DEFAULTS,
  build(size, t) {
    const ab = artboard(size, REF_W, REF_H);
    const p = colours(t);
    /** Display lettering: faux-black in its own colour, dropped on themes with depth. */
    const ink = (faux: number, dy: number): Partial<TypeOptions> => ({
      ...(faux > 0 ? { fauxBlack: faux } : {}),
      ...(p.depth ? { shadow: { dy, color: p.depth } } : {}),
    });

    const head = cluster(ab, 250);
    const deal = cluster(ab, 790);
    const foot = cluster(ab, 1220);

    const splash = [
      ...SPLASH.map((ray) => ({ ...ray, side: 'right' as const })),
      ...SPLASH.map((ray) => ({
        cx: MID * 2 - ray.cx,
        cy: ray.cy,
        angle: -ray.angle,
        side: 'left' as const,
      })),
    ].map((ray, index) =>
      path(
        ab,
        `splash-${index + 1}`,
        head.pin(ray.cx, ray.cy, DASH_W, DASH_H, ray.angle),
        teardrop(DASH_W, DASH_H, ray.side),
        {
          gradient: p.gold,
          name: `رشة ${ray.side === 'right' ? 'يسار' : 'يمين'} ${(index % 3) + 1}`,
        },
      ),
    );

    return {
      background: backdrop(p.background),
      elements: [
        ...splash,
        onSaleOnly(
          arText(ab, 'headline', head.box(96, 58, 618, 400), 'خصم', {
            fontPx: 284,
            color: p.text,
            align: 'center',
            ...ink(0.036, 8),
            name: 'خصم',
          }),
        ),
        latinText(ab, 'pct', deal.box(5, 425, 800, 560), '{pctOff}%', {
          font: 'cairo',
          fontPx: 458,
          color: p.text,
          ...ink(0.025, 12),
          name: 'نسبة الخصم',
        }),
        path(ab, 'smile-left', deal.box(35, 928, 300, 90), smileHalf(300, 90, 40, false), {
          gradient: p.gold,
          name: 'ابتسامة يسار',
        }),
        path(ab, 'smile-right', deal.box(475, 928, 300, 90), smileHalf(300, 90, 40, true), {
          gradient: p.gold,
          name: 'ابتسامة يمين',
        }),
        arText(ab, 'footer', foot.box(10, 1117, 790, 200), 'على {nameAr}', {
          fontPx: 98,
          color: p.text,
          align: 'center',
          ...ink(0, 4),
          name: 'المنتج',
        }),
      ],
    };
  },
};

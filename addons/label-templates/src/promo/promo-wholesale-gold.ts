import type { Frame, LabelElement, ShapeElement } from '../model.js';
import type { LabelTemplate } from '../types.js';
import {
  arText,
  artboard,
  backdrop,
  fitToUnit,
  gradient,
  mirrorRays,
  palette,
  path,
  photo,
  rays,
  rng,
  shape,
  sticker3d,
  theme,
  type Artboard,
  type Box,
  type Paint,
  type Pt,
  type RaySpec,
} from './kit.js';

const REF_W = 1160;
const REF_H = 1450;
const AXIS = REF_W / 2;
/** On labels wider than the artwork the centre column stops widening here. */
const COLUMN_STRETCH = 1.25;

const FESTIVE_RED = theme('festive-red', 'أحمر احتفالي', {
  accent: '#f7d774',
  accentInk: '#8e0d12',
  ink: '#ffffff',
  muted: '#ffe38a',
  paper: '#d9141c',
});
const EMERALD_GOLD = theme('emerald-gold', 'زمردي ذهبي', {
  accent: '#f7d774',
  accentInk: '#0b4a2e',
  ink: '#ffffff',
  muted: '#ffe38a',
  paper: '#0e6b43',
});

const colours = palette({
  [FESTIVE_RED.id]: {
    background: gradient('#d9141c', '#b00d14'),
    glow: ['#ff5a4f', '#ff7a6e'],
    brushText: '#8e0d12',
    plaqueInner: gradient('#b5121b', '#7d080d'),
  },
  [EMERALD_GOLD.id]: {
    background: gradient('#0e6b43', '#07492c'),
    glow: ['#2fae74', '#2fae74'],
    brushText: '#0b4a2e',
    plaqueInner: gradient('#0b5a37', '#063a23'),
  },
});

const GOLD = gradient('#ffe38a', '#e9a92c');
const GOLD_RIM = gradient('#f7d774', '#c8921a');
const RIBBON_FACE = gradient('#fff0b0', '#e8a62a', 0);
const RIBBON_BACK = gradient('#c98d1e', '#7c4a08', 0);

/** A dash whose round head sits at (headX, headY), angled clockwise by `angle`. */
function ray(headX: number, headY: number, w: number, angle: number, h = 18): RaySpec {
  const rad = (angle * Math.PI) / 180;
  return {
    cx: headX - (w / 2) * Math.cos(rad),
    cy: headY - (w / 2) * Math.sin(rad),
    w,
    h,
    angle,
    head: 'right',
  };
}

/** Left flare of the headline block; the right one is its mirror image. */
const HEADLINE_RAYS: RaySpec[] = [
  ray(140, 58, 100, 32),
  ray(128, 148, 92, 12),
  ray(116, 272, 92, -10),
  ray(140, 372, 100, -30),
];
const PLAQUE_RAYS: RaySpec[] = [
  { cx: 44, cy: 1222, w: 56, h: 14, angle: 24 },
  { cx: 38, cy: 1285, w: 56, h: 14 },
  { cx: 44, cy: 1348, w: 56, h: 14, angle: -24 },
];
const PLAQUE_RAYS_BOTH = [...PLAQUE_RAYS, ...mirrorRays(PLAQUE_RAYS, AXIS)];

/** A soft radial glow: concentric ellipses stepping in from `outer` to `inner`. */
function glow(
  ab: Artboard,
  id: string,
  outer: Box,
  inner: readonly [w: number, h: number],
  steps: number,
  color: string,
  opacity: number,
): LabelElement[] {
  const [x, y, w, h] = outer;
  const cx = x + w / 2;
  const cy = y + h / 2;
  return Array.from({ length: steps }, (_, i) => {
    const t = steps > 1 ? i / (steps - 1) : 0;
    const sw = w + (inner[0] - w) * t;
    const sh = h + (inner[1] - h) * t;
    return shape(ab, `${id}-${i + 1}`, 'ellipse', [cx - sw / 2, cy - sh / 2, sw, sh], {
      fill: color,
      opacity,
    });
  });
}

/**
 * A dry-brush banner in a w x h px box: a gently uneven body whose ends
 * split into bristle clumps of different reach, longest mid-stroke.
 */
function brushBanner(w: number, h: number, seed: number): Pt[] {
  const random = rng(seed);
  const reach = Math.min(w * 0.07, 64);
  const clumps = 7;
  const phaseTop = random() * Math.PI * 2;
  const phaseBottom = random() * Math.PI * 2;
  const samples = 18;
  const top = (x: number) => 6 + 4 * Math.sin((x / w) * Math.PI * 2 + phaseTop);
  const bottom = (x: number) => h - 6 - 4 * Math.sin((x / w) * Math.PI * 1.6 + phaseBottom);

  const end = (side: 1 | -1): Pt[] => {
    const base = side > 0 ? w - reach : reach;
    const cuts = Array.from({ length: clumps + 1 }, (_, k) =>
      k === 0 || k === clumps ? k / clumps : (k + (random() - 0.5) * 0.5) / clumps,
    );
    const yAt = (t: number) => top(base) + (bottom(base) - top(base)) * t;
    const reaches = Array.from(
      { length: clumps },
      (_, k) =>
        reach * (0.35 + 0.65 * random()) * (0.55 + 0.45 * Math.sin(Math.PI * ((k + 0.5) / clumps))),
    );
    const points: Pt[] = [];
    reaches.forEach((ext, k) => {
      const y0 = yAt(cuts[k]!);
      const y1 = yAt(cuts[k + 1]!);
      if (k > 0) {
        const notch = Math.min(ext, reaches[k - 1]!) * (0.1 + 0.25 * random());
        points.push({ x: base + side * notch, y: y0 });
      }
      points.push({ x: base + side * ext * 0.72, y: y0 + (y1 - y0) * 0.2 });
      points.push({
        x: base + side * ext,
        y: y0 + (y1 - y0) * (0.42 + 0.16 * random()),
      });
      points.push({ x: base + side * ext * 0.72, y: y1 - (y1 - y0) * 0.2 });
    });
    return side > 0 ? points : points.reverse();
  };

  const outline: Pt[] = [];
  for (let s = 0; s <= samples; s += 1) {
    const x = reach + ((w - 2 * reach) * s) / samples;
    outline.push({
      x,
      y: top(x) + (s > 0 && s < samples ? (random() - 0.5) * 3 : 0),
    });
  }
  outline.push(...end(1));
  for (let s = samples; s >= 0; s -= 1) {
    const x = reach + ((w - 2 * reach) * s) / samples;
    outline.push({
      x,
      y: bottom(x) + (s > 0 && s < samples ? (random() - 0.5) * 3 : 0),
    });
  }
  outline.push(...end(-1));
  return fitToUnit(outline);
}

/** Catmull-Rom curve through `points`, `samples` segments long. */
function smoothCurve(points: readonly Pt[], samples: number): Pt[] {
  const last = points.length - 1;
  const at = (i: number) => points[Math.max(0, Math.min(last, i))];
  return Array.from({ length: samples + 1 }, (_, s) => {
    const u = (s / samples) * last;
    const i = Math.min(last - 1, Math.floor(u));
    const t = u - i;
    const [a, b, c, d] = [at(i - 1), at(i), at(i + 1), at(i + 2)];
    const blend = (p: number, q: number, r: number, z: number) =>
      0.5 *
      (2 * q +
        (r - p) * t +
        (2 * p - 5 * q + 4 * r - z) * t * t +
        (3 * q - p - 3 * r + z) * t * t * t);
    return { x: blend(a!.x, b!.x, c!.x, d!.x), y: blend(a!.y, b!.y, c!.y, d!.y) };
  });
}

interface StreamerSpec {
  /** Centreline control points, reference px. */
  points: readonly Pt[];
  /** Ribbon width in reference px. */
  width: number;
  /** Where the ribbon turns edge-on, as fractions of its length, 0 to 1. */
  flips: readonly number[];
}

/** How far a ribbon edge swings along the ribbon as it turns, in half-widths. */
const TWIST_SKEW = 0.18;
/** Length of each half of a twist, in ribbon widths. */
const TWIST_LENGTH = 0.8;
/** Depth of the swallowtail cut at either end, in half-widths. */
const NOTCH = 0.8;

/**
 * A twisting gold streamer: a flat ribbon along a smooth curve that turns
 * edge-on at each flip, so its faces alternate light and dark, with a
 * swallowtail cut at both ends. The ribbon keeps its shape at the type scale
 * around the centre of its points on any label.
 */
function streamer(
  ab: Artboard,
  id: string,
  spec: StreamerSpec,
  face: Paint,
  back: Paint,
): ShapeElement[] {
  const line = smoothCurve(spec.points, 240);
  const travel = [0];
  line.slice(1).forEach((point, i) => {
    travel.push(travel[i]! + Math.hypot(point.x - line[i]!.x, point.y - line[i]!.y));
  });
  const total = travel[travel.length - 1];
  const sample = (distance: number) => {
    let i = 1;
    while (i < line.length - 1 && travel[i]! < distance) i += 1;
    const span = travel[i]! - travel[i - 1]! || 1;
    const t = Math.min(1, Math.max(0, (distance - travel[i - 1]!) / span));
    const [a, b] = [line[i - 1], line[i]];
    const length = Math.hypot(b!.x - a!.x, b!.y - a!.y) || 1;
    return {
      point: { x: a!.x + (b!.x - a!.x) * t, y: a!.y + (b!.y - a!.y) * t },
      tangent: { x: (b!.x - a!.x) / length, y: (b!.y - a!.y) / length },
    };
  };
  const xs = spec.points.map((pt) => pt.x);
  const ys = spec.points.map((pt) => pt.y);
  const anchorX = (Math.min(...xs) + Math.max(...xs)) / 2;
  const anchorY = (Math.min(...ys) + Math.max(...ys)) / 2;

  const faces = spec.flips.length - 1;
  const halfAt = (u: number) => (spec.width / 2) * (0.85 + 0.15 * Math.sin(Math.PI * u));
  return spec.flips.slice(1).map((end, k) => {
    const start = spec.flips[k];
    const faceLength = (end - start!) * total!;
    const twist = Math.min(0.45, (TWIST_LENGTH * spec.width) / faceLength);
    const steps = 28;
    const plus: Pt[] = [];
    const minus: Pt[] = [];
    for (let s = 0; s <= steps; s += 1) {
      const v = s / steps;
      const u = start! + (end - start!) * v;
      const { point, tangent } = sample(u * total!);
      // The face lies flat between twists and turns a quarter at each end.
      const rise = k > 0 ? Math.min(1, v / twist) : 1;
      const fall = k < faces - 1 ? Math.min(1, (1 - v) / twist) : 1;
      const theta = rise < 1 ? (-Math.PI / 2) * (1 - rise) : (Math.PI / 2) * (1 - fall);
      const half = halfAt(u);
      const across = half * Math.cos(theta);
      const along = half * TWIST_SKEW * Math.sin(theta);
      const dx = -tangent.y * across + tangent.x * along;
      const dy = tangent.x * across + tangent.y * along;
      plus.push({ x: point.x + dx, y: point.y + dy });
      minus.push({ x: point.x - dx, y: point.y - dy });
    }
    const notch = (u: number, inward: 1 | -1): Pt => {
      const { point, tangent } = sample(u * total!);
      const depth = halfAt(u) * NOTCH * inward;
      return { x: point.x + tangent.x * depth, y: point.y + tangent.y * depth };
    };
    const outline = [
      ...plus,
      ...(k === faces - 1 ? [notch(end, -1)] : []),
      ...minus.reverse(),
      ...(k === 0 ? [notch(start!, 1)] : []),
    ];
    const oxs = outline.map((pt) => pt.x);
    const oys = outline.map((pt) => pt.y);
    const minX = Math.min(...oxs);
    const minY = Math.min(...oys);
    const w = Math.max(...oxs) - minX;
    const h = Math.max(...oys) - minY;
    return path(
      ab,
      `${id}-${k + 1}`,
      {
        cx: anchorX + ((minX + w / 2 - anchorX) * ab.px) / ab.sx,
        cy: anchorY + ((minY + h / 2 - anchorY) * ab.px) / ab.sy,
        w,
        h,
      },
      fitToUnit(outline),
      k % 2 === 0 ? face : back,
    );
  });
}

const STREAMER_LEFT: StreamerSpec = {
  points: [
    { x: -24, y: 596 },
    { x: 58, y: 650 },
    { x: 98, y: 748 },
    { x: 70, y: 852 },
    { x: 26, y: 944 },
    { x: 34, y: 1044 },
    { x: 88, y: 1118 },
    { x: 150, y: 1156 },
  ],
  width: 36,
  flips: [0, 0.2, 0.41, 0.6, 0.8, 1],
};

const STREAMER_RIGHT: StreamerSpec = {
  points: [
    { x: 1186, y: 528 },
    { x: 1118, y: 580 },
    { x: 1090, y: 668 },
    { x: 1118, y: 766 },
    { x: 1150, y: 852 },
    { x: 1134, y: 944 },
    { x: 1072, y: 996 },
  ],
  width: 32,
  flips: [0, 0.27, 0.52, 0.76, 1],
};

interface Confetto {
  cx: number;
  cy: number;
  angle: number;
  w?: number | undefined;
  cream?: boolean | undefined;
}

const CONFETTI: readonly Confetto[] = [
  { cx: 205, cy: 28, angle: -32 },
  { cx: 960, cy: 22, angle: 24, cream: true },
  { cx: 38, cy: 470, angle: 58 },
  { cx: 1125, cy: 430, angle: -40, cream: true },
  { cx: 18, cy: 800, angle: -20, w: 20 },
  { cx: 1050, cy: 830, angle: 70 },
  { cx: 104, cy: 985, angle: 35, cream: true },
  { cx: 1128, cy: 1105, angle: -62, w: 20 },
  { cx: 250, cy: 1410, angle: 28 },
  { cx: 470, cy: 1422, angle: -18, cream: true },
  { cx: 700, cy: 1410, angle: 52, w: 20 },
  { cx: 910, cy: 1424, angle: -36 },
];

/** A frame shrunk by `inset` mm on every side. */
function inset(frame: Frame, insetMm: number): Frame {
  return {
    xMm: frame.xMm + insetMm,
    yMm: frame.yMm + insetMm,
    wMm: Math.max(0, frame.wMm - 2 * insetMm),
    hMm: Math.max(0, frame.hMm - 2 * insetMm),
  };
}

export const PROMO_WHOLESALE_GOLD: LabelTemplate = {
  id: 'promo-wholesale-gold',
  name: 'أقل من سعر الجملة',
  category: 'ads',
  description:
    'ملصق احتفالي بأشعة ذهبية واسم المتجر بحروف بارزة وشريط فرشاة ومساحة كبيرة لصورة المنتج ولافتة لموعد العرض.',
  bestFor: 'عروض العطارة والبقالة بأسعار الجملة على إنستجرام وفيسبوك',
  tags: ['عربي', 'عطارة', 'سعر الجملة', 'عرض', 'خصم', 'poster', 'social', 'rtl'],
  defaultSizeId: 'social-4x5',
  suitedSizes: ['social', 'sign', 'custom'],
  themes: [FESTIVE_RED, EMERALD_GOLD],
  rtl: true,
  build(size, t) {
    const ab = artboard(size, REF_W, REF_H);
    const p = colours(t);
    const squeeze = Math.min(1, (ab.px * COLUMN_STRETCH) / ab.sx);
    const column = (x: number) => AXIS + (x - AXIS) * squeeze;
    const columnRays = (specs: readonly RaySpec[]) =>
      specs.map((spec) => ({ ...spec, cx: column(spec.cx) }));
    const bannerW = 950 * squeeze;
    const rim = ab.place([column(80), 1210, 1000 * squeeze, 150]);
    return {
      background: backdrop(p.background),
      elements: [
        ...glow(ab, 'glow-wide', [80, 300, 1000, 900], [420, 380], 12, p.glow[0]!, 0.022),
        ...glow(ab, 'glow-core', [230, 480, 700, 600], [220, 190], 9, p.glow[1]!, 0.018),
        ...rays(
          ab,
          'headline-rays',
          columnRays([...HEADLINE_RAYS, ...mirrorRays(HEADLINE_RAYS, AXIS)]),
          { gradient: GOLD },
        ),
        ...CONFETTI.map((c, i) =>
          shape(
            ab,
            `confetti-${i + 1}`,
            'rect',
            { cx: c.cx, cy: c.cy, w: c.w ?? 16, h: 6, rotationDeg: c.angle },
            { fill: c.cream ? '#fff3c4' : '#f5c451', radiusPx: 2 },
          ),
        ),
        ...streamer(
          ab,
          'streamer-left',
          STREAMER_LEFT,
          { gradient: RIBBON_FACE },
          { gradient: RIBBON_BACK },
        ),
        ...streamer(
          ab,
          'streamer-right',
          STREAMER_RIGHT,
          { gradient: RIBBON_FACE },
          { gradient: RIBBON_BACK },
        ),
        sticker3d(ab, 'store', { cx: AXIS, cy: 105, w: 960, h: 210 }, 'عطارة النور', {
          fontPx: 178,
          color: '#ffe38a',
          edge: '#c8921a',
          edgePx: 10,
          depth: '#7a4300',
          depthPx: 14,
        }),
        sticker3d(ab, 'discount', { cx: AXIS, cy: 286, w: 940, h: 170 }, 'خصم يصل إلى ٥٠٪', {
          fontPx: 113,
          color: '#ffffff',
          edge: '#e8b54a',
          edgePx: 8,
          depth: '#8a4b00',
          depthPx: 12,
        }),
        path(
          ab,
          'banner',
          [column(105), 393, bannerW, 144, -1.5],
          brushBanner((bannerW * ab.sx) / ab.px, (144 * ab.sy) / ab.px, 5),
          { gradient: gradient('#ffe9a8', '#f3c75a') },
        ),
        arText(
          ab,
          'headline',
          { cx: AXIS, cy: 469, w: 820, h: 118, rotationDeg: -1.5 },
          'أقل من سعر الجملة',
          {
            fontPx: 110,
            color: p.brushText,
            align: 'center',
            fauxBlack: true,
          },
        ),
        photo(ab, 'photo', [50, 552, 1060, 633]),
        ...rays(ab, 'plaque-rays', columnRays(PLAQUE_RAYS_BOTH), {
          gradient: GOLD,
        }),
        shape(ab, 'plaque-rim', 'rect', rim, {
          gradient: GOLD_RIM,
          radiusPx: 26,
        }),
        shape(ab, 'plaque', 'rect', inset(rim, ab.mm(12)), {
          gradient: p.plaqueInner,
          radiusPx: 20,
        }),
        shape(ab, 'plaque-line', 'rect', inset(rim, ab.mm(24)), {
          fill: 'transparent',
          stroke: { color: '#f2c14e', px: 2 },
          radiusPx: 16,
          opacity: 0.8,
        }),
        arText(
          ab,
          'date',
          { cx: AXIS, cy: 1285, w: 920, h: 104 },
          'اغتنم الفرصة يوم الأحد القادم',
          {
            fontPx: 84,
            color: '#ffffff',
            align: 'center',
            shadow: { blur: 8, color: '#ffcf6b' },
          },
        ),
      ],
    };
  },
};

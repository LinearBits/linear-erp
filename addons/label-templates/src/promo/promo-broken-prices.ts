import type { Frame, LabelElement } from '../model.js';
import type { LabelTemplate } from '../types.js';
import {
  type Artboard,
  type Pt,
  arText,
  artboard,
  backdrop,
  gradient,
  latinText,
  palette,
  path,
  placePolygon,
  rng,
  shape,
  sticker3d,
  taperedStroke,
  theme,
} from './kit.js';

const WHITE_WALL = theme('white-wall', 'جدار أبيض', {
  accent: '#e3151b',
  accentInk: '#ffffff',
  ink: '#2148c9',
  muted: '#3c3c44',
  paper: '#f4f4f7',
});
const DARK_CONCRETE = theme('dark-concrete', 'خرسانة داكنة', {
  accent: '#ff3b30',
  accentInk: '#ffffff',
  ink: '#f5c542',
  muted: '#111214',
  paper: '#3d4046',
});

const colours = palette({
  [WHITE_WALL.id]: {
    wall: gradient('#f4f4f7', '#dedee4'),
    glow: '#ffffff',
    glowOpacity: 0.5,
    top: { fill: '#2148c9', edge: '#1a3aa8', depth: '#0c2170' },
    bottom: { fill: '#e3151b', edge: '#b30c11', depth: '#7d060a' },
    cracks: '#3c3c44',
    debris: '#a7a7ae',
  },
  [DARK_CONCRETE.id]: {
    wall: gradient('#3d4046', '#26282c'),
    glow: '#ffffff',
    glowOpacity: 0.08,
    top: { fill: '#f5c542', edge: '#c99a1c', depth: '#6e5208' },
    bottom: { fill: '#ff3b30', edge: '#c4231a', depth: '#6d0f0a' },
    cracks: '#111214',
    debris: '#5a5d63',
  },
});

const REF = 1440;

type Line = ReadonlyArray<readonly [number, number]>;

interface CrackSpec {
  id: string;
  points: Line;
  root: number;
  tip: number;
  seed: number;
}

/** Hairline cracks radiating from the impact point under "الأسعار". */
const CRACKS: CrackSpec[] = [
  {
    id: 'crack-a',
    root: 5,
    tip: 1,
    seed: 3,
    points: [
      [690, 835],
      [640, 760],
      [600, 700],
      [560, 640],
      [520, 590],
      [470, 520],
      [440, 470],
      [395, 420],
      [330, 380],
      [260, 330],
      [200, 300],
      [140, 265],
      [80, 240],
      [20, 220],
    ],
  },
  {
    id: 'crack-b',
    root: 3,
    tip: 1,
    seed: 11,
    points: [
      [440, 470],
      [380, 520],
      [310, 560],
      [240, 600],
      [170, 650],
      [100, 690],
      [30, 720],
    ],
  },
  {
    id: 'crack-c',
    root: 5,
    tip: 1,
    seed: 5,
    points: [
      [690, 835],
      [640, 900],
      [560, 980],
      [480, 1050],
      [400, 1120],
      [320, 1200],
      [250, 1280],
      [180, 1360],
      [120, 1420],
    ],
  },
  {
    id: 'crack-d',
    root: 5,
    tip: 1,
    seed: 7,
    points: [
      [690, 835],
      [760, 820],
      [840, 830],
      [920, 850],
      [1000, 868],
      [1080, 895],
      [1160, 935],
      [1230, 1000],
      [1300, 1080],
      [1360, 1140],
      [1430, 1200],
    ],
  },
  {
    id: 'crack-e',
    root: 5,
    tip: 1,
    seed: 13,
    points: [
      [690, 835],
      [730, 760],
      [780, 690],
      [850, 610],
      [930, 540],
      [1020, 470],
      [1110, 400],
      [1200, 340],
      [1290, 290],
      [1380, 250],
      [1430, 230],
    ],
  },
  {
    id: 'crack-f',
    root: 4.5,
    tip: 1,
    seed: 17,
    points: [
      [690, 835],
      [700, 920],
      [720, 1000],
      [760, 1080],
      [800, 1160],
      [840, 1240],
      [900, 1330],
      [960, 1420],
    ],
  },
  {
    id: 'crack-g',
    root: 4,
    tip: 1,
    seed: 19,
    points: [
      [560, 640],
      [600, 540],
      [620, 430],
      [650, 330],
      [700, 230],
      [740, 140],
      [760, 40],
      [770, 10],
    ],
  },
  {
    id: 'crack-h',
    root: 3.4,
    tip: 1,
    seed: 23,
    points: [
      [1160, 935],
      [1190, 1030],
      [1215, 1120],
      [1250, 1220],
      [1290, 1320],
      [1330, 1430],
    ],
  },
  {
    id: 'crack-i',
    root: 2.6,
    tip: 1,
    seed: 29,
    points: [
      [1150, 40],
      [1180, 120],
      [1250, 160],
      [1330, 170],
      [1420, 200],
    ],
  },
  {
    id: 'crack-spur-1',
    root: 2.2,
    tip: 0.6,
    seed: 31,
    points: [
      [850, 610],
      [884, 652],
      [900, 704],
    ],
  },
  {
    id: 'crack-spur-3',
    root: 2.4,
    tip: 0.6,
    seed: 41,
    points: [
      [400, 1120],
      [356, 1098],
      [304, 1092],
      [262, 1102],
    ],
  },
  {
    id: 'crack-spur-4',
    root: 2,
    tip: 0.6,
    seed: 43,
    points: [
      [260, 330],
      [248, 286],
      [232, 246],
    ],
  },
  {
    id: 'crack-spur-5',
    root: 2,
    tip: 0.6,
    seed: 47,
    points: [
      [800, 1160],
      [846, 1172],
      [896, 1196],
    ],
  },
];

/**
 * A tapered crack whose width stays even on any label shape: the centreline
 * is laid out in type-scale px (so widths never stretch with one axis), then
 * mapped back to artboard px and cut at the artboard edge.
 */
function crackPath(ab: Artboard, spec: CrackSpec, fill: string): LabelElement {
  const kx = ab.sx / ab.px;
  const ky = ab.sy / ab.px;
  const random = rng(spec.seed);
  const dense: Pt[] = [];
  spec.points.forEach(([x, y], i) => {
    if (i > 0) {
      const [px, py] = spec.points[i - 1]!;
      for (const t of [1 / 3, 2 / 3]) {
        dense.push({ x: px + (x - px) * t, y: py + (y - py) * t });
      }
    }
    dense.push({ x, y });
  });
  const line = dense.map((point, i) => {
    const scaled = { x: point.x * kx, y: point.y * ky };
    if (i === 0 || i === dense.length - 1) return scaled;
    const prev = dense[i - 1];
    const next = dense[i + 1];
    const dx = (next!.x - prev!.x) * kx;
    const dy = (next!.y - prev!.y) * ky;
    const length = Math.hypot(dx, dy) || 1;
    const offset = (random() * 2 - 1) * 6;
    return {
      x: scaled.x + (-dy / length) * offset,
      y: scaled.y + (dx / length) * offset,
    };
  });
  const outline = taperedStroke(line, (t) => spec.root + (spec.tip - spec.root) * t, {
    miterLimit: 2,
  }).map((point) => ({ x: point.x / kx, y: point.y / ky }));
  const placed = placePolygon(ab, outline);
  return path(ab, spec.id, placed.box, placed.vertices, {
    fill,
    opacity: 0.85,
  });
}

/** Plaster chips knocked loose by the impact: [cx, cy, size, rotation]. */
const DEBRIS: ReadonlyArray<readonly [number, number, number, number]> = [
  [618, 554, 12, 18],
  [720, 542, 9, 52],
  [802, 571, 14, 30],
  [668, 566, 10, 71],
  [584, 612, 16, 12],
  [720, 628, 8, 44],
  [760, 590, 11, 63],
];

const CHIP: Pt[] = [
  { x: 0.08, y: 0.12 },
  { x: 0.86, y: 0 },
  { x: 1, y: 0.78 },
  { x: 0.3, y: 1 },
  { x: 0, y: 0.55 },
];

type RefBox = readonly [x: number, y: number, w: number, h: number];

/**
 * Label y (mm) of a reference y in the lettering stack. On a label taller
 * than square the stack spreads over only half of the extra height, so
 * "كسرنا الأسعار" and the "70 %" keep reading as one poster.
 */
function stackY(ab: Artboard, y: number): number {
  return (REF / 2) * ab.sy + (y - REF / 2) * ((ab.px + ab.sy) / 2);
}

/**
 * Places boxes that belong to one lock-up: the anchor follows the label
 * while the boxes keep the type scale around it, so the "70 %" block never
 * drifts apart on a stretched label.
 */
function lockup(ab: Artboard, anchorX: number, anchorY: number) {
  const x0 = anchorX * ab.sx;
  const y0 = stackY(ab, anchorY);
  return ([x, y, w, h]: RefBox): Frame => ({
    xMm: x0 + (x - anchorX) * ab.px,
    yMm: y0 + (y - anchorY) * ab.px,
    wMm: w * ab.px,
    hMm: h * ab.px,
  });
}

/** A single centred word: its own centre is the anchor. */
function centred(ab: Artboard, box: RefBox): Frame {
  return lockup(ab, box[0] + box[2] / 2, box[1] + box[3] / 2)(box);
}

export const PROMO_BROKEN_PRICES: LabelTemplate = {
  id: 'promo-broken-prices',
  name: 'كسرنا الأسعار',
  category: 'bold',
  description: 'بوست جريء بجدار متشقق وحروف بارزة ثلاثية الأبعاد زرقاء وحمراء ونسبة خصم كبيرة.',
  bestFor: 'حملات التخفيضات الكبرى وتصفية المخزون على السوشيال ميديا',
  tags: ['عربي', 'عطارة', 'كسرنا الأسعار', 'تخفيضات', 'خصومات', '3d', 'bold', 'social', 'rtl'],
  defaultSizeId: 'social-1x1',
  suitedSizes: ['social', 'custom'],
  themes: [WHITE_WALL, DARK_CONCRETE],
  rtl: true,
  build(size, t) {
    const ab = artboard(size, REF, REF);
    const p = colours(t);
    const deal = lockup(ab, 721, 1120);
    const glowSteps = 10;
    const glowStep = 1 - Math.pow(1 - p.glowOpacity, 1 / glowSteps);
    const glow = Array.from({ length: glowSteps }, (_, i) => {
      const k = 1 - (i * 0.72) / (glowSteps - 1);
      const w = 1120 * k;
      const h = 1040 * k;
      return shape(ab, `glow-${i + 1}`, 'ellipse', [720 - w / 2, 720 - h / 2, w, h], {
        fill: p.glow,
        opacity: glowStep,
        name: `vignette ${i + 1}`,
      });
    });
    return {
      background: backdrop(p.wall),
      elements: [
        ...glow,
        ...CRACKS.map((spec) => crackPath(ab, spec, p.cracks)),
        ...DEBRIS.map(([cx, cy, s, rot], i) =>
          path(
            ab,
            `debris-${i + 1}`,
            {
              xMm: cx * ab.sx - ab.mm(s) / 2,
              yMm: stackY(ab, cy) - ab.mm(s) / 2,
              wMm: ab.mm(s),
              hMm: ab.mm(s),
              rotationDeg: rot,
            },
            CHIP,
            {
              fill: p.debris,
              shadow: { dx: 1.5, dy: 2.5, color: p.cracks },
            },
          ),
        ),
        sticker3d(ab, 'brand', centred(ab, [306, 68, 840, 150]), 'عطارة النور', {
          fontPx: 124,
          color: p.top.fill,
          edge: p.top.edge,
          depth: p.top.depth,
          edgePx: 6,
          depthPx: 10,
        }),
        sticker3d(ab, 'headline', centred(ab, [250, 208, 940, 360]), 'كسرنا', {
          fontPx: 320,
          color: p.top.fill,
          edge: p.top.edge,
          depth: p.top.depth,
          edgePx: 10,
          depthPx: 22,
        }),
        sticker3d(ab, 'prices', centred(ab, [230, 542, 980, 320]), 'الأسعار', {
          fontPx: 252,
          color: p.bottom.fill,
          edge: p.bottom.edge,
          depth: p.bottom.depth,
          edgePx: 9,
          depthPx: 20,
        }),
        latinText(ab, 'discount', deal([324, 872, 470, 462]), '70', {
          font: 'oswald',
          fontPx: 474,
          lineHeight: 0.8,
          color: p.bottom.fill,
          align: 'center',
        }),
        latinText(ab, 'percent', deal([798, 1038, 340, 290]), '%', {
          font: 'oswald',
          fontPx: 310,
          lineHeight: 0.85,
          color: p.bottom.fill,
          align: 'center',
        }),
        arText(ab, 'discounts-word', deal([844, 895, 270, 90]), 'خصومات', {
          fontPx: 65,
          weight: 400,
          color: p.bottom.fill,
          align: 'right',
        }),
        arText(ab, 'up-to', deal([844, 958, 270, 80]), 'حتـــــــــى', {
          fontPx: 62,
          weight: 400,
          color: p.bottom.fill,
          align: 'right',
        }),
      ],
    };
  },
};

import type { Frame, Gradient, ShapeElement } from '../model.js';
import type { LabelTemplate, TemplateSizeContext } from '../types.js';
import { onSaleOnly } from '../elements.js';
import {
  BASMATI_RICE_DEFAULTS,
  arText,
  artboard,
  backdrop,
  fitToUnit,
  gradient,
  latinText,
  palette,
  path,
  quad,
  roundCorners,
  theme,
  type Artboard,
  type Paint,
  type Pt,
} from './kit.js';

const REF_W = 280;
const REF_H = 1400;
const MID = REF_W / 2;

const RED_GOLD = theme('red-gold', 'أحمر ذهبي', {
  accent: '#f7d774',
  accentInk: '#b50000',
  ink: '#ffffff',
  muted: '#c8921a',
  paper: '#d10000',
});
const GREEN_GOLD = theme('green-gold', 'أخضر ذهبي', {
  accent: '#f7d774',
  accentInk: '#064d29',
  ink: '#ffffff',
  muted: '#c8921a',
  paper: '#0b6b3a',
});

interface Colours {
  background: Gradient;
  gold: string;
  goldEdge: string;
  goldLeaf: Gradient;
  text: string;
  pillText: string;
  panel: string;
  /** Hard drop under the white discount copy, a deep tone of the backdrop. */
  heroShadow: string;
}

const colours = palette<Colours>({
  [RED_GOLD.id]: {
    background: gradient('#d10000', '#b50000'),
    gold: '#f7d774',
    goldEdge: '#c8921a',
    goldLeaf: gradient('#fbe6a2', '#e2aa3c'),
    text: '#ffffff',
    pillText: '#a80000',
    panel: '#b80000',
    heroShadow: '#860000',
  },
  [GREEN_GOLD.id]: {
    background: gradient('#0b6b3a', '#064d29'),
    gold: '#f7d774',
    goldEdge: '#c8921a',
    goldLeaf: gradient('#fbe6a2', '#e2aa3c'),
    text: '#ffffff',
    pillText: '#064d29',
    panel: '#085a30',
    heroShadow: '#043d20',
  },
});

/**
 * The four groups of the tower: content centre on the tower and a box that
 * holds them (ornaments included), in ref px.
 */
const GROUPS = {
  brand: { cy: 149, w: 200, h: 232 },
  deal: { cy: 527, w: 270, h: 404 },
  product: { cy: 952, w: 220, h: 335 },
  footer: { cy: 1271, w: 200, h: 166 },
} as const;
type GroupId = keyof typeof GROUPS;

/** Right-to-left reading order. */
const ORDER: readonly GroupId[] = ['brand', 'deal', 'product', 'footer'];

/** One row: every group side by side with room around them. */
const ROW_W = ORDER.reduce((sum, id) => sum + GROUPS[id].w, 0) + 180;
const ROW_H = Math.max(...ORDER.map((id) => GROUPS[id].h)) + 30;

/** Two by two: store and deal over product and footer. */
const GRID_RIGHT_W = Math.max(GROUPS.brand.w, GROUPS.product.w);
const GRID_LEFT_W = Math.max(GROUPS.deal.w, GROUPS.footer.w);
const GRID_TOP_H = Math.max(GROUPS.brand.h, GROUPS.deal.h);
const GRID_BOTTOM_H = Math.max(GROUPS.product.h, GROUPS.footer.h);
const GRID_W = GRID_RIGHT_W + GRID_LEFT_W + 100;
const GRID_H = GRID_TOP_H + GRID_BOTTOM_H + 100;

/** The tower is the design; another layout must set the type this much larger. */
const TOWER_PREFERENCE = 1.5;

/**
 * A group of elements that keeps its proportions on any label shape: ref px
 * around the group's centre map to mm at the type scale.
 */
function group(ab: Artboard, centreX: number, centreY: number, refY: number) {
  const x = (atX: number) => centreX + (atX - MID) * ab.px;
  const y = (atY: number) => centreY + (atY - refY) * ab.px;
  return {
    box: (bx: number, by: number, bw: number, bh: number): Frame => ({
      xMm: x(bx),
      yMm: y(by),
      wMm: bw * ab.px,
      hMm: bh * ab.px,
    }),
  };
}

type Group = ReturnType<typeof group>;

/**
 * The tower on tall labels. Wide labels set the groups right to left in one
 * row and squarish ones in a two-by-two grid, whenever that sets the type
 * clearly larger than the tower would.
 */
function layout(size: TemplateSizeContext): {
  ab: Artboard;
  groups: Record<GroupId, Group>;
} {
  const { widthMm: W, heightMm: H } = size;
  const column = artboard(size, REF_W, REF_H);
  const row = artboard(size, ROW_W, ROW_H);
  const grid = artboard(size, GRID_W, GRID_H);
  const groups = {} as Record<GroupId, Group>;
  const put = (ab: Artboard, id: GroupId, cx: number, cy: number) => {
    groups[id] = group(ab, cx, cy, GROUPS[id].cy);
  };

  const other = row.px >= grid.px ? row : grid;
  if (other.px <= column.px * TOWER_PREFERENCE) {
    for (const id of ORDER) put(column, id, W / 2, GROUPS[id].cy * column.sy);
    return { ab: column, groups };
  }

  const s = other.px;
  if (other === row) {
    const used = ORDER.reduce((sum, id) => sum + GROUPS[id].w, 0) * s;
    const gap = (W - used) / ORDER.length;
    let right = W - gap / 2;
    for (const id of ORDER) {
      const width = GROUPS[id].w * s;
      put(row, id, right - width / 2, H / 2);
      right -= width + gap;
    }
    return { ab: row, groups };
  }

  const gapX = (W - (GRID_RIGHT_W + GRID_LEFT_W) * s) / 2;
  const gapY = (H - (GRID_TOP_H + GRID_BOTTOM_H) * s) / 2;
  const rightX = W - gapX / 2 - (GRID_RIGHT_W * s) / 2;
  const leftX = gapX / 2 + (GRID_LEFT_W * s) / 2;
  const topY = gapY / 2 + (GRID_TOP_H * s) / 2;
  const bottomY = H - gapY / 2 - (GRID_BOTTOM_H * s) / 2;
  put(grid, 'brand', rightX, topY);
  put(grid, 'deal', leftX, topY);
  put(grid, 'product', rightX, bottomY);
  put(grid, 'footer', leftX, bottomY);
  return { ab: grid, groups };
}

/** An outline given in absolute reference px, framed by its bounding box. */
function outline(
  ab: Artboard,
  g: Group,
  id: string,
  points: readonly Pt[],
  paint: Paint,
): ShapeElement {
  const xs = points.map((point) => point.x);
  const ys = points.map((point) => point.y);
  const minX = Math.min(...xs);
  const minY = Math.min(...ys);
  const box = g.box(minX, minY, Math.max(...xs) - minX, Math.max(...ys) - minY);
  return path(ab, id, box, fitToUnit(points), paint);
}

const flipY = (points: readonly Pt[], axisY: number): Pt[] =>
  points.map((point) => ({ x: point.x, y: 2 * axisY - point.y })).reverse();

const flipX = (points: readonly Pt[]): Pt[] =>
  points.map((point) => ({ x: REF_W - point.x, y: point.y })).reverse();

/** Rounded rectangle outline in absolute px. */
function roundedRect(x: number, y: number, w: number, h: number, r: number) {
  return roundCorners(
    [
      { x, y },
      { x: x + w, y },
      { x: x + w, y: y + h },
      { x, y: y + h },
    ],
    r,
    16,
  );
}

/** Rhombus centred on cx, cy. */
const diamond = (cx: number, cy: number, w: number, h: number): Pt[] => [
  { x: cx, y: cy - h / 2 },
  { x: cx + w / 2, y: cy },
  { x: cx, y: cy + h / 2 },
  { x: cx - w / 2, y: cy },
];

/** Four-point sparkle with pinched, curved sides, centred on cx, cy. */
function sparkle(cx: number, cy: number, w: number, h: number, pinch = 0.12) {
  const tips = diamond(cx, cy, w, h);
  return tips.flatMap((from, i) => {
    const to = tips[(i + 1) % tips.length];
    const control = {
      x: cx + Math.sign(from.x - cx + to!.x - cx) * pinch * w,
      y: cy + Math.sign(from.y - cy + to!.y - cy) * pinch * h,
    };
    return quad(from, control, to!, 0, 1, 8);
  });
}

/** Points along a Bézier curve (any degree) through its control points. */
function bezier(controls: readonly Pt[], steps: number): Pt[] {
  const result: Pt[] = [];
  for (let s = 0; s <= steps; s += 1) {
    let level = controls.map((point) => ({ ...point }));
    const t = s / steps;
    while (level.length > 1) {
      level = level.slice(1).map((point, i) => ({
        x: level[i]!.x + (point.x - level[i]!.x) * t,
        y: level[i]!.y + (point.y - level[i]!.y) * t,
      }));
    }
    result.push(level[0]!);
  }
  return result;
}

/**
 * A blade leaf along a Bézier curve: pointed at both ends, fullest before
 * the middle, offset along the curve's normals so the outline stays smooth.
 */
function leaf(controls: readonly Pt[], width: number): Pt[] {
  const steps = 32;
  const line = bezier(controls, steps);
  const left: Pt[] = [];
  const right: Pt[] = [];
  line.forEach((point, i) => {
    const prev = line[Math.max(0, i - 1)];
    const next = line[Math.min(steps, i + 1)];
    const length = Math.hypot(next!.x - prev!.x, next!.y - prev!.y) || 1;
    const nx = -(next!.y - prev!.y) / length;
    const ny = (next!.x - prev!.x) / length;
    const half = (width / 2) * Math.max(0, Math.sin(Math.PI * Math.pow(i / steps, 0.75)));
    left.push({ x: point.x + nx * half, y: point.y + ny * half });
    right.push({ x: point.x - nx * half, y: point.y - ny * half });
  });
  return [...left, ...right.slice(1, -1).reverse()];
}

/**
 * Fleuron hugging a frame edge at `edgeY`: a sparkle, a pendant diamond
 * toward the frame and two arching leaves. "above" sits over the edge.
 */
function fleuron(
  ab: Artboard,
  g: Group,
  id: string,
  label: string,
  edgeY: number,
  side: 'above' | 'below',
  paint: Paint,
): ShapeElement[] {
  const cy = edgeY - 40;
  const left = leaf(
    [
      { x: MID - 11, y: cy + 3 },
      { x: MID - 26, y: cy + 14 },
      { x: MID - 40, y: cy - 12 },
      { x: MID - 58, y: cy + 1 },
    ],
    4.5,
  );
  const parts: Array<[string, string, Pt[]]> = [
    ['leaf-left', 'ورقة يسرى', left],
    ['leaf-right', 'ورقة يمنى', flipX(left)],
    ['sparkle', 'نجمة', sparkle(MID, cy, 20, 30)],
    ['diamond', 'معين', diamond(MID, edgeY - 15, 8, 11)],
  ];
  return parts.map(([part, partName, points]) =>
    outline(ab, g, `${id}-${part}`, side === 'above' ? points : flipY(points, edgeY), {
      ...paint,
      name: `${label}: ${partName}`,
    }),
  );
}

/** Gold divider: tapered rules, a centre diamond and tiny sparkles. */
function divider(
  ab: Artboard,
  g: Group,
  id: string,
  label: string,
  cy: number,
  p: Colours,
): ShapeElement[] {
  const rule: Pt[] = [
    { x: 60, y: cy - 0.6 },
    { x: 122, y: cy - 2 },
    { x: 122, y: cy + 2 },
    { x: 60, y: cy + 0.6 },
  ];
  const parts: Array<[string, string, Pt[]]> = [
    ['rule-right', 'خط أيمن', flipX(rule)],
    ['rule-left', 'خط أيسر', rule],
    ['diamond', 'معين', diamond(MID, cy, 28, 28)],
    ['dot-left', 'نقطة يسرى', diamond(54, cy, 6, 6)],
    ['dot-right', 'نقطة يمنى', diamond(REF_W - 54, cy, 6, 6)],
    ['spark-top', 'نجمة علوية', sparkle(MID, cy - 24, 7, 10)],
    ['spark-bottom', 'نجمة سفلية', sparkle(MID, cy + 24, 7, 10)],
  ];
  return parts.map(([part, partName, points]) =>
    outline(ab, g, `${id}-${part}`, points, {
      gradient: p.goldLeaf,
      name: `${label}: ${partName}`,
    }),
  );
}

export const PROMO_DISCOUNT_TOWER: LabelTemplate = {
  id: 'promo-discount-tower',
  name: 'برج الخصم',
  category: 'sale',
  description:
    'بانر طولي بإطار ذهبي مزخرف لاسم المتجر ونسبة خصم كبيرة وفواصل ذهبية حول اسم المنتج.',
  bestFor: 'الشريط الجانبي للمواقع وواجهات المحلات الضيقة',
  tags: ['عربي', 'عطارة', 'خصم', 'بانر طولي', 'skyscraper', 'web banner', 'social', 'rtl'],
  defaultSizeId: 'skyscraper-1x5',
  suitedSizes: ['social', 'custom'],
  themes: [RED_GOLD, GREEN_GOLD],
  rtl: true,
  seedProduct: true,
  defaults: BASMATI_RICE_DEFAULTS,
  build(size, t) {
    const { ab, groups } = layout(size);
    const { brand, deal, product, footer } = groups;
    const p = colours(t);
    const goldPaint = { gradient: p.goldLeaf, name: 'زخرفة ذهبية' };

    return {
      background: backdrop(p.background),
      elements: [
        ...fleuron(ab, brand, 'fleuron-top', 'زخرفة أعلى الإطار', 88, 'above', goldPaint),
        ...fleuron(ab, brand, 'fleuron-under', 'زخرفة أسفل الإطار', 210, 'below', goldPaint),
        outline(ab, brand, 'frame-outer', roundedRect(58, 88, 164, 122, 18), {
          stroke: { color: p.gold, px: 5 },
          name: 'إطار خارجي',
        }),
        outline(ab, brand, 'frame-inner', roundedRect(66, 96, 148, 106, 12), {
          fill: p.panel,
          stroke: { color: p.gold, px: 2 },
          name: 'إطار داخلي',
        }),
        arText(ab, 'store', brand.box(70, 95, 140, 98), 'عطارة\nالنور', {
          fontPx: 44,
          color: p.gold,
          align: 'center',
          lineHeight: 0.95,
          stroke: { color: p.goldEdge, px: 1 },
          name: 'اسم المتجر',
        }),
        onSaleOnly(
          arText(ab, 'headline', deal.box(14, 370.5, 252, 115), 'خصم', {
            fontPx: 111,
            color: p.text,
            align: 'center',
            fauxBlack: true,
            shadow: { dy: 5, color: p.heroShadow },
            name: 'خصم',
          }),
        ),
        latinText(ab, 'pct', deal.box(10, 525.5, 260, 155), '{pctOff}%', {
          font: 'cairo',
          fontPx: 145,
          color: p.text,
          fauxBlack: true,
          shadow: { dy: 5, color: p.heroShadow },
          name: 'نسبة الخصم',
        }),
        outline(ab, deal, 'glint-1', sparkle(44, 392, 14, 22), {
          ...goldPaint,
          name: 'لمعة كبيرة فوق الخصم',
        }),
        outline(ab, deal, 'glint-2', sparkle(70, 366, 7, 11), {
          ...goldPaint,
          name: 'لمعة صغيرة فوق الخصم',
        }),
        outline(ab, deal, 'glint-3', sparkle(244, 700, 14, 22), {
          ...goldPaint,
          name: 'لمعة كبيرة تحت النسبة',
        }),
        outline(ab, deal, 'glint-4', sparkle(216, 724, 7, 11), {
          ...goldPaint,
          name: 'لمعة صغيرة تحت النسبة',
        }),
        ...divider(ab, product, 'divider-top', 'الفاصل العلوي', 813, p),
        arText(ab, 'product', product.box(25, 854, 230, 175), 'على {nameAr}', {
          fontPx: 57,
          color: p.text,
          align: 'center',
          lineHeight: 1.05,
          name: 'المنتج',
        }),
        ...divider(ab, product, 'divider-bottom', 'الفاصل السفلي', 1090, p),
        outline(ab, footer, 'pill', roundedRect(48, 1243, 184, 56, 28), {
          gradient: p.goldLeaf,
          name: 'شريط العرض',
        }),
        outline(ab, footer, 'pill-line', roundedRect(52.5, 1247.5, 175, 47, 23.5), {
          stroke: { color: p.goldEdge, px: 1 },
          name: 'خط الشريط',
        }),
        arText(ab, 'limited', footer.box(68, 1250.5, 144, 34), 'لفترة محدودة', {
          fontPx: 23,
          color: p.pillText,
          align: 'center',
          fauxBlack: true,
          name: 'مدة العرض',
        }),
        ...fleuron(ab, footer, 'fleuron-base', 'زخرفة القاعدة', 1299, 'below', goldPaint),
      ],
    };
  },
};

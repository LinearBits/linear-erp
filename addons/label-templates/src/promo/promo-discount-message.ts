import type { ShapeElement } from '../model.js';
import type { LabelTemplate, TemplateSizeContext } from '../types.js';
import {
  type Artboard,
  type Box,
  type Pin,
  arText,
  artboard,
  backdrop,
  gradient,
  mirrorVertices,
  palette,
  path,
  quad,
  shape,
  theme,
  toVertices,
} from './kit.js';

const FIRE_RED = theme('fire-red', 'أحمر ناري', {
  accent: '#bd0909',
  accentInk: '#ffffff',
  ink: '#ffffff',
  muted: '#ffffff',
  paper: '#e3170f',
});
const NIGHT_NAVY = theme('night-navy', 'كحلي ليلي', {
  accent: '#f5c542',
  accentInk: '#0b1f45',
  ink: '#ffffff',
  muted: '#f5c542',
  paper: '#173a7a',
});
const SOUQ_GREEN = theme('souq-green', 'أخضر السوق', {
  accent: '#ffe27a',
  accentInk: '#08622f',
  ink: '#ffffff',
  muted: '#ffe27a',
  paper: '#0e8a47',
});

const colours = palette({
  [FIRE_RED.id]: {
    background: gradient('#e3170f', '#bd0909'),
    lineOne: '#ffffff',
    lineTwo: '#ffffff',
  },
  [NIGHT_NAVY.id]: {
    background: gradient('#173a7a', '#0b1f45'),
    lineOne: '#ffffff',
    lineTwo: '#f5c542',
  },
  [SOUQ_GREEN.id]: {
    background: gradient('#0e8a47', '#08622f'),
    lineOne: '#ffffff',
    lineTwo: '#ffe27a',
  },
});

const REF_W = 1600;
const REF_H = 533.33;

/**
 * Typed as plain "50%": after Arabic letters the digits take the line's
 * right-to-left order, so the sign lands at the far left in the canvas, SVG
 * and PDF alike. Every layout keeps Arabic on the number's line for that.
 */
const HEADLINE = 'استمتع بخصومات تصل إلى 50%';
const STORE = 'من عطارة النور';

/**
 * The composition at one uniform scale, centred on the label: spare width or
 * height becomes margin instead of stretching the gaps, so the store name and
 * its flourishes stay locked together on any size.
 */
interface Stage {
  ab: Artboard;
  box(x: number, y: number, w: number, h: number): Box;
  pin(cx: number, cy: number, w: number, h: number): Pin;
  /** The label's top and bottom edges on the reference board. */
  top: number;
  bottom: number;
}

function stage(size: TemplateSizeContext, refW: number, refH: number): Stage {
  const scale = Math.min(size.widthMm / refW, size.heightMm / refH);
  const uniform = Number.isFinite(scale) && scale > 0;
  const boardW = uniform ? size.widthMm / scale : refW;
  const boardH = uniform ? size.heightMm / scale : refH;
  const ox = (boardW - refW) / 2;
  const oy = (boardH - refH) / 2;
  return {
    ab: artboard(size, boardW, boardH),
    box: (x, y, w, h) => [x + ox, y + oy, w, h],
    pin: (cx, cy, w, h) => ({ cx: cx + ox, cy: cy + oy, w, h }),
    top: -oy,
    bottom: refH + oy,
  };
}

const GLOW_STEPS = 5;

/** A soft bloom behind the copy: faint white ellipses stacked towards the centre. */
function glow(size: TemplateSizeContext): ShapeElement[] {
  const ab = artboard(size, REF_W, REF_H);
  return Array.from({ length: GLOW_STEPS }, (_, i) => {
    const k = 1 - (0.48 * i) / (GLOW_STEPS - 1);
    const w = 1200 * k;
    const h = 533 * k;
    return shape(ab, `glow-${i + 1}`, 'ellipse', [REF_W / 2 - w / 2, REF_H / 2 - h / 2, w, h], {
      fill: '#ffffff',
      opacity: 0.01,
    });
  });
}

const PINCH = 0.1;
const SPARK_PX = 40;
const THICK_PX = 6;
/** The sparkle's width as a share of its height. */
const SPARK_ASPECT = 0.76;

/**
 * A flourish pointing right, in reference px: a rule tapering from a hairline
 * tip into a four-point sparkle. One piece, so it never reads as a loose
 * glyph beside the text.
 */
function flourishOutline(ruleW: number, spark: number, thick: number) {
  const h = spark;
  const a = (spark * SPARK_ASPECT) / 2;
  const w = ruleW + 2 * a;
  const c = { x: w - a, y: h / 2 };
  const top = { x: c.x, y: 0 };
  const right = { x: w, y: c.y };
  const bottom = { x: c.x, y: h };
  const left = { x: c.x - a, y: c.y };
  const bow = (dx: number, dy: number) => ({
    x: c.x + dx * PINCH * 2 * a,
    y: c.y + dy * PINCH * h,
  });
  // Where the lower-left arm narrows to the rule's thickness.
  const lowerY = (t: number) =>
    (1 - t) ** 2 * bottom.y + 2 * (1 - t) * t * bow(-1, 1).y + t * t * left.y;
  let lo = 0;
  let hi = 1;
  for (let i = 0; i < 30; i += 1) {
    const mid = (lo + hi) / 2;
    if (lowerY(mid) > c.y + thick / 2) lo = mid;
    else hi = mid;
  }
  const lowerLeft = [
    ...quad(bottom, bow(-1, 1), left, 0, lo, 8),
    quad(bottom, bow(-1, 1), left, lo, 1, 1)[0]!,
  ];
  const upperLeft = lowerLeft
    .slice(1)
    .reverse()
    .map((point) => ({ x: point!.x, y: h - point!.y }));
  const points = [
    ...quad(top, bow(1, -1), right, 0, 1, 8),
    ...quad(right, bow(1, 1), bottom, 0, 1, 8),
    ...lowerLeft,
    { x: 0, y: c.y },
    ...upperLeft,
  ];
  return { vertices: toVertices(points, w, h), w, h };
}

interface FlourishSpec {
  /** Centre of the store name. */
  cx: number;
  /** Optical middle of the store name's letters. */
  cy: number;
  /** Half the store frame's width; the sparkle tips sit just outside it. */
  half: number;
  /** Size of the ornament relative to the banner. */
  scale: number;
  ruleW: number;
}

/** Sparkle-tipped rules framing the store name, mirrored about its centre. */
function flourish(
  st: Stage,
  color: string,
  { cx, cy, half, scale, ruleW }: FlourishSpec,
): ShapeElement[] {
  const { vertices, w, h } = flourishOutline(ruleW, SPARK_PX * scale, THICK_PX * scale);
  const at = half + 6 * scale + w / 2;
  const paint = { fill: color };
  return [
    path(st.ab, 'flourish-right', st.pin(cx + at, cy, w, h), mirrorVertices(vertices), paint),
    path(st.ab, 'flourish-left', st.pin(cx - at, cy, w, h), vertices, paint),
  ];
}

interface DropSpec {
  cx: number;
  /** Where the top flourish's sparkle points down at the headline. */
  above: number;
  /** Where the bottom flourish's sparkle points up at the store name. */
  below: number;
  scale: number;
}

/** Gap between an upright flourish's hairline end and the label edge. */
const DROP_MARGIN = 70;

/**
 * Upright flourishes hanging from the top edge and rising from the bottom,
 * so a skyscraper's spare height reads as part of the design.
 */
function drops(st: Stage, color: string, { cx, above, below, scale }: DropSpec): ShapeElement[] {
  const spark = SPARK_PX * scale;
  const upright = (id: string, tip: number, end: number) => {
    const length = Math.abs(end - tip);
    const { vertices } = flourishOutline(
      Math.max(0, length - spark * SPARK_ASPECT),
      spark,
      THICK_PX * scale,
    );
    const down = end < tip;
    return path(
      st.ab,
      id,
      st.pin(cx, (tip + end) / 2, spark, length),
      vertices.map((vertex) => ({
        x: vertex.y,
        y: down ? vertex.x : 1 - vertex.x,
      })),
      { fill: color },
    );
  };
  return [
    upright('flourish-top', above, st.top + DROP_MARGIN),
    upright('flourish-bottom', below, st.bottom - DROP_MARGIN),
  ];
}

interface Layout {
  /** Reference board, fitted to the label at one scale and centred. */
  board: readonly [w: number, h: number];
  headline: {
    box: readonly [x: number, y: number, w: number, h: number];
    copy: string;
    fontPx: number;
    lineHeight: number;
  };
  store: {
    box: readonly [x: number, y: number, w: number, h: number];
    fontPx: number;
  };
  flourish: FlourishSpec;
  drops?: DropSpec | undefined;
}

/*
 * Each headline size leaves 3–5% of its frame free on the widest line, so
 * the copy is drawn at its set size rather than shrunk by autoFit.
 */

/** The reference banner: one full-width line over the store name. */
const BANNER: Layout = {
  board: [REF_W, REF_H],
  headline: {
    box: [16, 78, 1568, 170],
    copy: HEADLINE,
    fontPx: 110,
    lineHeight: 1,
  },
  store: { box: [455, 282, 690, 150], fontPx: 100 },
  flourish: { cx: 800, cy: 372, half: 345, scale: 1, ruleW: 240 },
};

/** Squarer labels: the headline breaks before "تصل" into two lines. */
const STACK: Layout = {
  board: [1000, 700],
  headline: {
    box: [40, 97, 920, 320],
    copy: HEADLINE.replace(' تصل', '\nتصل'),
    fontPx: 112,
    lineHeight: 1.15,
  },
  store: { box: [224, 437, 552, 130], fontPx: 80 },
  flourish: { cx: 500, cy: 514, half: 276, scale: 0.8, ruleW: 120 },
};

/** Stories: three stacked lines, still ending on "إلى 50%". */
const TOWER: Layout = {
  board: [1000, 1400],
  headline: {
    box: [40, 285, 920, 600],
    copy: HEADLINE.replace(' بخصومات ', '\nبخصومات\n'),
    fontPx: 160,
    lineHeight: 1.12,
  },
  store: { box: [182.5, 942, 635, 130], fontPx: 92 },
  flourish: { cx: 500, cy: 1021, half: 317.5, scale: 0.92, ruleW: 80 },
};

/**
 * Skyscrapers: four lines, so the widest is "بخصومات" and the type grows, with
 * upright flourishes filling the height above and below.
 */
const SPIRE: Layout = {
  board: [1000, 2250],
  headline: {
    box: [40, 510, 920, 960],
    copy: HEADLINE.replace(' بخصومات ', '\nبخصومات\n').replace(' إلى', '\nإلى'),
    fontPx: 205,
    lineHeight: 1.1,
  },
  store: { box: [195, 1550, 610, 130], fontPx: 88 },
  flourish: { cx: 500, cy: 1628, half: 305, scale: 0.9, ruleW: 80 },
  drops: { cx: 500, above: 489, below: 1763, scale: 0.9 },
};

function layoutFor(size: TemplateSizeContext): Layout {
  const aspect = size.widthMm / size.heightMm;
  if (aspect >= 2.2) return BANNER;
  if (aspect >= 0.75) return STACK;
  return aspect >= 0.45 ? TOWER : SPIRE;
}

export const PROMO_DISCOUNT_MESSAGE: LabelTemplate = {
  id: 'promo-discount-message',
  name: 'استمتع بالخصومات',
  category: 'sale',
  description: 'بانر ويب بخلفية حمراء وسطرين عربيين عريضين يعلنان خصومات تصل إلى 50% باسم المتجر.',
  bestFor: 'غلاف صفحة المتجر وبانرات المواقع وفيسبوك',
  tags: ['عربي', 'عطارة', 'خصومات', 'بانر', 'web banner', 'sale', 'social', 'rtl'],
  defaultSizeId: 'banner-3x1',
  suitedSizes: ['social', 'custom'],
  themes: [FIRE_RED, NIGHT_NAVY, SOUQ_GREEN],
  rtl: true,
  build(size, t) {
    const p = colours(t);
    const layout = layoutFor(size);
    const { board, headline, store } = layout;
    const st = stage(size, board[0], board[1]);
    return {
      background: backdrop(p.background),
      elements: [
        ...glow(size),
        arText(st.ab, 'headline', st.box(...headline.box), headline.copy, {
          fontPx: headline.fontPx,
          lineHeight: headline.lineHeight,
          color: p.lineOne,
          align: 'center',
          fauxBlack: 0.03,
        }),
        ...(layout.drops ? drops(st, p.lineTwo, layout.drops) : []),
        ...flourish(st, p.lineTwo, layout.flourish),
        arText(st.ab, 'store', st.box(...store.box), STORE, {
          fontPx: store.fontPx,
          color: p.lineTwo,
          align: 'center',
          fauxBlack: true,
        }),
      ],
    };
  },
};

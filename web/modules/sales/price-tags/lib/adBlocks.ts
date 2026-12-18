import type {
  Frame,
  LabelBackground,
  LabelData,
  LabelElement,
  Mm,
  PriceElement,
  ShapeElement,
  TextElement,
  TextStyle,
} from '../types';
import { usedTokens } from './bindings';
import {
  contrastRatio,
  customBrandPalette,
  hexMix,
  inkOn,
  paintStops,
  type BrandPalette,
} from './brandKit';
import { DEFAULT_PRICE_STYLE, DEFAULT_TEXT_STYLE, makeId } from './elementFactory';
import { shapeOutlinePoints } from './labelRender';
import { baselineInLineBox } from './textLayout';

export type AdBlockKind =
  | 'headline'
  | 'price-lockup'
  | 'discount-badge'
  | 'cta-ribbon'
  | 'fine-print';

/** Wording of blocks and badges: English, Arabic, or Arabic over English. */
export type BlockLanguage = 'en' | 'ar' | 'bilingual';

export const AD_BLOCK_MIME = 'application/x-pricetag-ad-block';

export interface AdBlockDefinition {
  id: AdBlockKind;
  name: string;
  description: string;
}

export const AD_BLOCKS: readonly AdBlockDefinition[] = [
  {
    id: 'headline',
    name: 'Campaign headline',
    description: 'Bold, editable promotion copy',
  },
  {
    id: 'price-lockup',
    name: 'Price lockup',
    description: 'Was price, new price and colour panel',
  },
  {
    id: 'discount-badge',
    name: 'Discount badge',
    description: 'Ready-made percentage starburst',
  },
  {
    id: 'cta-ribbon',
    name: 'Call to action',
    description: 'A polished shop-now ribbon',
  },
  {
    id: 'fine-print',
    name: 'Offer details',
    description: 'Small-print terms and end date',
  },
];

export interface BlockContext {
  widthMm: Mm;
  heightMm: Mm;
  at?: { xMm: Mm; yMm: Mm } | undefined;
  /**
   * What the label already carries. Without a drop point the block looks for
   * the clearest spot among these instead of burying them at the centre.
   */
  existing?: readonly LabelElement[] | undefined;
  /** Wording of the blocks that carry copy; English when unset. */
  language?: BlockLanguage | undefined;
  /** Project brand kit; only a customised kit recolours the block. */
  brandColors?: BrandPalette | undefined;
  /** The design's own backdrop, which copy landing on bare paper reads on. */
  background?: LabelBackground | undefined;
  /** Whether empty photo slots show the bound product's photo. */
  productPhoto?: boolean | undefined;
}

/* ------------------------------------------------------------ surfaces */

const PAPER = '#ffffff';

/** The colours the backdrop shows; white paper when there is none. */
function backdropColours(background: LabelBackground | undefined): string[] {
  const stops = background
    ? paintStops(background.fill, background.gradient).filter((stop) => stop.alpha > 0)
    : [];
  return stops.length > 0 ? stops.map((stop) => hexMix(PAPER, stop.hex, stop.alpha)) : [PAPER];
}

function channelDistance(a: string, b: string): number {
  let most = 0;
  for (const at of [1, 3, 5]) {
    const channel = (hex: string) => Number.parseInt(hex.slice(at, at + 2), 16);
    most = Math.max(most, Math.abs(channel(a) - channel(b)));
  }
  return most;
}

/**
 * How far a shape's paint stands out as a coloured or dark surface: 0 for
 * the backdrop's own colour or a white mat, 1 for black on white.
 * See-through paint counts for less.
 */
function standsOut(shape: ShapeElement, backdrop: readonly string[]): number {
  const opacity = shape.opacity ?? 1;
  const plain = [...backdrop, PAPER];
  let most = 0;
  for (const stop of paintStops(shape.fill, shape.gradient)) {
    const nearest = Math.min(...plain.map((paper) => channelDistance(stop.hex, paper)));
    most = Math.max(most, (nearest / 255) * stop.alpha * opacity);
  }
  return most;
}

/** Share of its frame a shape paints: all of a rectangle, less of the rest. */
function paintedShare(shape: ShapeElement): number {
  const points = shapeOutlinePoints(shape);
  if (!points) return shape.shape === 'ellipse' ? Math.PI / 4 : 1;
  const frameArea = shape.frame.wMm * shape.frame.hMm;
  let twice = 0;
  for (const [index, a] of points.entries()) {
    const b = points[(index + 1) % points.length];
    twice += a.xMm * b!.yMm - b!.xMm * a.yMm;
  }
  return frameArea > 0 ? Math.min(1, Math.abs(twice) / 2 / frameArea) : 0;
}

/** A shape as the sampler reads it: where it paints and with what. */
interface Layer {
  /** Centre, half size and turn of the frame. */
  cx: Mm;
  cy: Mm;
  rx: Mm;
  ry: Mm;
  cos: number;
  sin: number;
  /** How far the turned frame reaches from its centre along each axis. */
  reachX: Mm;
  reachY: Mm;
  /** The painted outline about the centre, when it is not the whole frame. */
  outline: 'rect' | 'ellipse' | ReadonlyArray<{ x: Mm; y: Mm }>;
  stops: Array<{ hex: string; alpha: number }>;
  opaque: boolean;
}

/** Even-odd test of a point against a polygon. */
function insidePolygon(x: Mm, y: Mm, points: ReadonlyArray<{ x: Mm; y: Mm }>): boolean {
  let inside = false;
  for (let i = 0, j = points.length - 1; i < points.length; j = i, i += 1) {
    const a = points[i];
    const b = points[j];
    if (a!.y > y !== b!.y > y && x < ((b!.x - a!.x) * (y - a!.y)) / (b!.y - a!.y) + a!.x) {
      inside = !inside;
    }
  }
  return inside;
}

/** Whether a layer paints a point, allowing for its turn and outline. */
function paintsAt(layer: Layer, x: Mm, y: Mm): boolean {
  const px = x - layer.cx;
  const py = y - layer.cy;
  if (Math.abs(px) > layer.reachX || Math.abs(py) > layer.reachY) return false;
  const dx = px * layer.cos + py * layer.sin;
  const dy = py * layer.cos - px * layer.sin;
  if (Math.abs(dx) > layer.rx || Math.abs(dy) > layer.ry) return false;
  if (layer.outline === 'rect') return true;
  if (layer.outline === 'ellipse') {
    return (dx / layer.rx) ** 2 + (dy / layer.ry) ** 2 <= 1;
  }
  return insidePolygon(dx, dy, layer.outline);
}

const layerCache = new WeakMap<readonly LabelElement[], Layer[]>();

/** The shown shapes that paint anything, bottom first, parsed once per design. */
function layersOf(existing: readonly LabelElement[]): Layer[] {
  const cached = layerCache.get(existing);
  if (cached) return cached;
  const layers: Layer[] = [];
  for (const shape of existing) {
    if (shape.type !== 'shape' || shape.hidden) continue;
    const opacity = shape.opacity ?? 1;
    const stops = paintStops(shape.fill, shape.gradient).map((stop) => ({
      hex: stop.hex,
      alpha: stop.alpha * opacity,
    }));
    if (stops.every((stop) => stop.alpha < 0.01)) continue;
    const { xMm, yMm, wMm, hMm, rotationDeg = 0 } = shape.frame;
    const rad = (rotationDeg * Math.PI) / 180;
    const cos = Math.cos(rad);
    const sin = Math.sin(rad);
    const cx = xMm + wMm / 2;
    const cy = yMm + hMm / 2;
    const points = shapeOutlinePoints(shape);
    layers.push({
      cx,
      cy,
      rx: wMm / 2,
      ry: hMm / 2,
      cos,
      sin,
      reachX: (Math.abs(wMm * cos) + Math.abs(hMm * sin)) / 2,
      reachY: (Math.abs(wMm * sin) + Math.abs(hMm * cos)) / 2,
      outline: points
        ? points.map((point) => ({ x: point.xMm - cx, y: point.yMm - cy }))
        : shape.shape === 'ellipse'
          ? 'ellipse'
          : 'rect',
      stops,
      opaque: stops.every((stop) => stop.alpha >= 0.99),
    });
  }
  layerCache.set(existing, layers);
  return layers;
}

/**
 * The layers seen at a point, top first: every see-through shape down to
 * the first opaque one. The backdrop shows below when none is opaque.
 */
function stackAt(x: Mm, y: Mm, layers: readonly Layer[]): number[] {
  const stack: number[] = [];
  for (let index = layers.length - 1; index >= 0; index -= 1) {
    const layer = layers[index];
    if (!paintsAt(layer!, x, y)) continue;
    stack.push(index);
    if (layer!.opaque) break;
  }
  return stack;
}

/** The colours a stack of layers shows, each blended over what it lets through. */
function blend(
  stack: readonly number[],
  layers: readonly Layer[],
  backdrop: readonly string[],
): string[] {
  let colours = [...backdrop];
  for (let level = stack.length - 1; level >= 0; level -= 1) {
    const { stops } = layers[stack[level]!]!;
    const next = new Set<string>();
    for (const stop of stops) {
      if (stop.alpha >= 0.99) {
        next.add(stop.hex);
        continue;
      }
      for (const under of colours) {
        next.add(hexMix(under, stop.hex, stop.alpha));
      }
    }
    colours = [...next];
  }
  return colours;
}

/**
 * `count` positions across a span, the first and last just inside its ends,
 * where a bar the copy straddles is most likely to show.
 */
function samples(start: Mm, extent: Mm, count: number): Mm[] {
  const inset = Math.min(0.25, extent / 4);
  return Array.from(
    { length: count },
    (_, index) => start + inset + ((extent - 2 * inset) * index) / Math.max(1, count - 1),
  );
}

/** A colour under less of a frame than this is a detail, not a surface. */
const SURFACE_SHARE = 0.1;

/**
 * The colours showing under a frame, sampled about every 1.5 mm, or on a
 * grid of at most 16 × 6 points for a quick look. Colours under less than a
 * tenth of it, like a thin rule, are left out unless nothing else shows.
 * Photos and codes are left out too; blocks keep off them anyway.
 */
export function coloursUnder(frame: Frame, context: BlockContext, quick = false): string[] {
  const layers = layersOf(context.existing ?? []);
  const backdrop = backdropColours(context.background);
  const across = (extent: Mm, most: number) =>
    Math.min(most, Math.max(2, Math.ceil(extent / 1.5) + 1));
  const xs = samples(frame.xMm, frame.wMm, across(frame.wMm, quick ? 16 : 48));
  const ys = samples(frame.yMm, frame.hMm, across(frame.hMm, quick ? 6 : 24));
  const blends = new Map<string, readonly string[]>();
  const counts = new Map<string, number>();
  for (const y of ys) {
    for (const x of xs) {
      const stack = stackAt(x, y, layers);
      const key = stack.join(',');
      let colours = blends.get(key);
      if (!colours) {
        colours = blend(stack, layers, backdrop);
        blends.set(key, colours);
      }
      for (const colour of colours) {
        counts.set(colour, (counts.get(colour) ?? 0) + 1);
      }
    }
  }
  const points = xs.length * ys.length;
  const surfaces = [...counts]
    .filter(([, count]) => count >= points * SURFACE_SHARE)
    .map(([colour]) => colour);
  return surfaces.length > 0 ? surfaces : [...counts.keys()];
}

/**
 * Ink for copy that sits straight on the design: `preferred` while it reads
 * on everything under the frame, else white or near-black, whichever does.
 */
export function inkUnder(frame: Frame, context: BlockContext, preferred: string): string {
  return inkOn(coloursUnder(frame, context), [preferred, PAPER, INK]);
}

/* ------------------------------------------------------------ placement */

/** What a click-inserted block must not cover: the price and the name first. */
const NAME_TOKENS = new Set(['name', 'nameAr', 'brand']);

/**
 * What covering a square millimetre of an element costs. Copy, codes and
 * photos are expensive; a shape costs more the more it stands out from the
 * paper, so a dark bar is avoided while a paper-coloured mat is free, as is
 * an empty photo slot with no product photo to show.
 */
function coverCost(
  element: LabelElement,
  context: BlockContext,
  backdrop: readonly string[],
): number {
  switch (element.type) {
    case 'price':
      return 8;
    case 'text':
      return usedTokens(element.content).some((token) => NAME_TOKENS.has(token)) ? 8 : 3;
    case 'barcode':
    case 'qrcode':
      return 4;
    case 'image':
      return element.src !== '' || context.productPhoto ? 4 : 0;
    case 'shape':
      return ((2 * Math.max(0, standsOut(element, backdrop) - 0.1)) / 0.9) * paintedShare(element);
    default:
      return 1;
  }
}

/** Weighted area of `frame` that lands on what is already on the label. */
function coveredArea(
  frame: Frame,
  obstacles: ReadonlyArray<{ frame: Frame; cost: number }>,
): number {
  let total = 0;
  for (const { frame: other, cost } of obstacles) {
    const overlapX =
      Math.min(frame.xMm + frame.wMm, other.xMm + other.wMm) - Math.max(frame.xMm, other.xMm);
    if (overlapX <= 0) continue;
    const overlapY =
      Math.min(frame.yMm + frame.hMm, other.yMm + other.hMm) - Math.max(frame.yMm, other.yMm);
    if (overlapY <= 0) continue;
    total += overlapX * overlapY * cost;
  }
  return total;
}

/** True when the block would land byte-identically on an existing element. */
function coincides(frame: Frame, existing: readonly LabelElement[]): boolean {
  return existing.some(
    (element) =>
      Math.abs(element.frame.xMm - frame.xMm) < 0.5 &&
      Math.abs(element.frame.yMm - frame.yMm) < 0.5 &&
      Math.abs(element.frame.wMm - frame.wMm) < 0.5 &&
      Math.abs(element.frame.hMm - frame.hMm) < 0.5,
  );
}

const STEPS = [0, 0.125, 0.25, 0.375, 0.5, 0.625, 0.75, 0.875, 1] as const;

/**
 * Anchor positions along one axis: the default, a margin-inset grid, and
 * where a block fits inside or beside each larger element, within the
 * margins.
 */
function anchors(
  span: Mm,
  size: Mm,
  preferred: Mm,
  edges: ReadonlyArray<readonly [start: Mm, extent: Mm]>,
): Mm[] {
  const max = Math.max(0, span - size);
  const margin = Math.min(span * 0.04, 3, max / 2);
  const inset = STEPS.map((step) => margin + (max - 2 * margin) * step);
  for (const [start, extent] of edges) {
    for (const value of [start, start + extent - size, start + extent, start - size]) {
      if (value >= margin && value <= max - margin) inset.push(value);
    }
  }
  const values = [Math.min(Math.max(0, preferred), max), ...inset];
  return [...new Set(values.map((value) => Math.round(value * 1e6) / 1e6))];
}

/**
 * Never stack a twin, then cover as little as possible, then keep clear of
 * an empty photo slot's drop hint where there is room, then stay central.
 */
type Rank = [stacked: number, covered: number, onHint: number, drift: number];

function compareRanks(a: Rank, b: Rank): number {
  if (a[0] !== b[0]) return a[0] - b[0];
  if (Math.abs(a[1] - b[1]) > 1e-6) return a[1] - b[1];
  if (a[2] !== b[2]) return a[2] - b[2];
  return Math.abs(a[3] - b[3]) > 1e-9 ? a[3] - b[3] : 0;
}

/**
 * Where the canvas draws "Drop product photo" in an empty slot: the middle of
 * it, which a block that can sit elsewhere in the free space keeps off.
 */
function dropHint({ xMm, yMm, wMm, hMm }: Frame): Frame {
  return {
    xMm: xMm + wMm * 0.3,
    yMm: yMm + hMm * 0.35,
    wMm: wMm * 0.4,
    hMm: hMm * 0.3,
  };
}

/** Only the largest elements lend their edges, which keeps busy designs quick. */
const EDGE_ELEMENTS = 16;

/** At most this many spots are checked for an ink that reads. */
const INK_CHECKS = 160;

/**
 * Copy a block sets straight on the design: the ink it would like and the
 * contrast it needs there, 3:1 for large type and 4.5:1 for small print.
 */
export interface BareCopy {
  ink: string;
  floor: number;
}

/**
 * What bare copy costs where no ink reaches its floor on everything under
 * it: up to the price of covering the whole block with plain copy, for
 * surfaces nothing reads on.
 */
function unreadableCost(frame: Frame, context: BlockContext, copy: BareCopy): number {
  const colours = coloursUnder(frame, context, true);
  const chosen = inkOn(colours, [copy.ink, PAPER, INK]);
  const worst = Math.min(...colours.map((colour) => contrastRatio(chosen, colour)));
  const shortfall = Math.min(1, Math.max(0, (copy.floor - worst) / (copy.floor - 1)));
  return shortfall * frame.wMm * frame.hMm * 3;
}

/**
 * The clearest of those positions, preferring the default one on ties, so an
 * empty label still centres the block and repeats never stack perfectly.
 * Bare copy also looks for a spot where one ink reads on everything
 * underneath, rather than straddling a dark bar and pale paper.
 */
function clearestFrame(
  context: BlockContext,
  width: Mm,
  height: Mm,
  preferred: { xMm: Mm; yMm: Mm },
  bare?: BareCopy,
): Frame {
  const existing = context.existing ?? [];
  const backdrop = backdropColours(context.background);
  const shown = existing.filter((element) => !element.hidden);
  const obstacles = shown
    .map((element) => ({
      frame: element.frame,
      cost: coverCost(element, context, backdrop),
    }))
    .filter((obstacle) => obstacle.cost > 0);
  const hints = context.productPhoto
    ? []
    : shown
        .filter((element) => element.type === 'image' && element.src === '')
        .map((slot) => ({ frame: dropHint(slot.frame), cost: 1 }));
  const largest = [...shown]
    .sort((a, b) => b.frame.wMm * b.frame.hMm - a.frame.wMm * a.frame.hMm)
    .slice(0, EDGE_ELEMENTS);
  const xAnchors = anchors(
    context.widthMm,
    width,
    preferred.xMm,
    largest.map(({ frame }) => [frame.xMm, frame.wMm] as const),
  );
  const yAnchors = anchors(
    context.heightMm,
    height,
    preferred.yMm,
    largest.map(({ frame }) => [frame.yMm, frame.hMm] as const),
  );
  const candidates: Array<{ frame: Frame; rank: Rank }> = [];
  for (const yMm of yAnchors) {
    for (const xMm of xAnchors) {
      const frame: Frame = { xMm, yMm, wMm: width, hMm: height };
      candidates.push({
        frame,
        rank: [
          coincides(frame, existing) ? 1 : 0,
          coveredArea(frame, obstacles),
          coveredArea(frame, hints) > 0 ? 1 : 0,
          Math.hypot(xMm - preferred.xMm, yMm - preferred.yMm),
        ],
      });
    }
  }
  // A stable sort keeps the default position first among equals.
  candidates.sort((a, b) => compareRanks(a.rank, b.rank));
  const [first] = candidates;
  if (!bare) return first!.frame;
  let best = first;
  let bestCost = Number.POSITIVE_INFINITY;
  for (const candidate of candidates.slice(0, INK_CHECKS)) {
    const [stacked, covered] = candidate.rank;
    if (stacked !== first!.rank[0] || covered > bestCost) break;
    const penalty = unreadableCost(candidate.frame, context, bare);
    if (covered + penalty < bestCost - 1e-6) {
      best = candidate;
      bestCost = covered + penalty;
    }
    // Sorted as they are, nothing later can beat a spot that reads.
    if (penalty === 0) break;
  }
  return best!.frame;
}

/**
 * `fraction` of a label side, raised to `floorMm` on small stock so the wording
 * stays legible, but never past `capFraction` of the side.
 */
export function sideShare(sideMm: Mm, fraction: number, floorMm: Mm, capFraction: number): Mm {
  return Math.max(sideMm * fraction, Math.min(sideMm * capFraction, floorMm));
}

/**
 * A block the given fractions of the label, raised to `minWidthMm` and
 * `minHeightMm` on small stock (never past 90 % of the width or 60 % of the
 * height), so its copy does not shrink to the type floor.
 */
function frameAt(
  context: BlockContext,
  widthFraction: number,
  heightFraction: number,
  minWidthMm: Mm,
  minHeightMm: Mm,
  bare?: BareCopy,
): Frame {
  return placeBlock(
    context,
    sideShare(context.widthMm, widthFraction, minWidthMm, 0.9),
    sideShare(context.heightMm, heightFraction, minHeightMm, 0.6),
    0,
    0,
    bare,
  );
}

/**
 * A frame of the given size centred on the drop point, kept on the label.
 * Clicked rather than dropped, it looks for the clearest spot instead, so it
 * neither buries the price and name nor stacks on the block added before it.
 * `bare` describes copy the block sets straight on the design.
 */
export function placeBlock(
  context: BlockContext,
  widthMm: Mm,
  heightMm: Mm,
  offsetX = 0,
  offsetY = 0,
  bare?: BareCopy,
): Frame {
  const width = Math.min(widthMm, context.widthMm);
  const height = Math.min(heightMm, context.heightMm);
  const centerX = context.at?.xMm ?? context.widthMm / 2;
  const centerY = context.at?.yMm ?? context.heightMm / 2;
  const preferred = {
    xMm: Math.min(
      Math.max(0, centerX - width / 2 + offsetX * context.widthMm),
      Math.max(0, context.widthMm - width),
    ),
    yMm: Math.min(
      Math.max(0, centerY - height / 2 + offsetY * context.heightMm),
      Math.max(0, context.heightMm - height),
    ),
  };
  if (context.at || !context.existing?.length) {
    return { ...preferred, wMm: width, hMm: height };
  }
  return clearestFrame(context, width, height, preferred, bare);
}

/* ------------------------------------------------------------ wording */

export type Script = 'en' | 'ar';

/** Line height of Arabic copy in blocks and badges. */
export const AR_LINE_HEIGHT = 1.15;

/** How far below the baseline Cairo's deepest letters (ي, ج, خ) reach, in em. */
export const CAIRO_INK_DESCENT_EM = 0.5;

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

interface Wording {
  en: string;
  ar: string;
}

const HEADLINE: Wording = { en: 'YOUR BIG OFFER', ar: 'عرضك الكبير' };

const CALL_TO_ACTION: Wording = { en: 'SHOP THE OFFER', ar: 'تسوق العرض' };

const OFFER_DETAILS: Wording = {
  en: 'Offer valid while stocks last · Ends {validUntil}',
  ar: 'العرض ساري حتى نفاد الكمية · ينتهي {validUntil}',
};

const DISCOUNT: Wording = { en: '-{pctOff}%\nOFF', ar: 'خصم\n{pctOff}٪' };

/** Arabic is joined script: Cairo, right to left and never letter-spaced. */
const ARABIC_STYLE: Partial<TextStyle> = {
  fontToken: 'cairo',
  rtl: true,
  letterSpacing: 0,
  lineHeight: AR_LINE_HEIGHT,
};

/* ------------------------------------------------------------ paint */

const INK = '#111827';

interface BlockPaint {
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
function blockPaint(brandColors: BrandPalette | undefined): BlockPaint {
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

/* ------------------------------------------------------------ elements */

function shape(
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

function price(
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
function turnedWith(frame: Frame, block: Frame): Frame {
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
function wordingTexts(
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

export function buildAdBlock(kind: AdBlockKind, context: BlockContext): LabelElement[] {
  const paint = blockPaint(context.brandColors);
  const language = context.language ?? 'en';
  const bilingual = language === 'bilingual';
  switch (kind) {
    case 'headline': {
      const frame = frameAt(context, 0.78, bilingual ? 0.2 : 0.12, 22, bilingual ? 12 : 8, {
        ink: paint.headline,
        floor: 3,
      });
      return wordingTexts('Campaign headline', frame, HEADLINE, language, {
        fontToken: 'archivo',
        color: inkUnder(frame, context, paint.headline),
        letterSpacing: -20,
      });
    }

    case 'price-lockup': {
      const panelFrame = frameAt(context, 0.58, 0.22, 26, 10);
      const wasFrame: Frame = {
        xMm: panelFrame.xMm + panelFrame.wMm * 0.06,
        yMm: panelFrame.yMm + panelFrame.hMm * 0.13,
        wMm: panelFrame.wMm * 0.3,
        hMm: panelFrame.hMm * 0.7,
      };
      const nowFrame: Frame = {
        xMm: panelFrame.xMm + panelFrame.wMm * 0.34,
        yMm: panelFrame.yMm + panelFrame.hMm * 0.06,
        wMm: panelFrame.wMm * 0.61,
        hMm: panelFrame.hMm * 0.84,
      };
      // Arabic wording prints the amounts in Arabic-Indic digits with the
      // currency after them, as the Arabic templates and the discount do.
      const digits: Partial<PriceElement['style']> =
        language === 'ar' ? { arabicNumerals: true, currencyPosition: 'after' } : {};
      return [
        shape('Price panel', panelFrame, paint.panel, { radiusMm: 3 }),
        price('Was price', wasFrame, 'oldPrice', {
          color: paint.wasInk,
          centsStyle: 'inline',
          fontToken: 'inter',
          weight: 400,
          strikethrough: true,
          ...digits,
        }),
        price('Offer price', nowFrame, 'price', {
          color: paint.panelInk,
          align: 'center',
          ...digits,
        }),
      ];
    }

    case 'discount-badge': {
      const badgeFrame = {
        ...frameAt(context, 0.25, 0.25, 14, 12),
        rotationDeg: -8,
      };
      const burst = shape('Discount badge', badgeFrame, paint.badge, {
        shape: 'starburst',
        points: 16,
      });
      const style: Partial<TextStyle> = {
        fontToken: 'archivo',
        color: paint.badgeInk,
        lineHeight: 0.9,
      };
      if (!bilingual) {
        return [burst, ...wordingTexts('Discount', badgeFrame, DISCOUNT, language, style)];
      }
      // Two stacked rows keep to the burst's solid middle (its inner points
      // sit at 62 % of the radius) and tilt with it as one block.
      const body: Frame = {
        xMm: badgeFrame.xMm + badgeFrame.wMm * 0.07,
        yMm: badgeFrame.yMm + badgeFrame.hMm * 0.07,
        wMm: badgeFrame.wMm * 0.86,
        hMm: badgeFrame.hMm * 0.86,
      };
      return [
        burst,
        ...wordingTexts('Discount', body, DISCOUNT, language, style).map((copy) => ({
          ...copy,
          frame: turnedWith(copy.frame, badgeFrame),
        })),
      ];
    }

    case 'cta-ribbon': {
      const ribbonFrame = frameAt(context, 0.55, bilingual ? 0.16 : 0.1, 22, bilingual ? 12 : 8);
      // Two rows keep clear of the pill's rounded top and bottom.
      const copyFrame = bilingual
        ? {
            ...ribbonFrame,
            yMm: ribbonFrame.yMm + ribbonFrame.hMm * 0.1,
            hMm: ribbonFrame.hMm * 0.8,
          }
        : ribbonFrame;
      return [
        shape('Call to action', ribbonFrame, paint.ribbon, { radiusMm: 99 }),
        ...wordingTexts('Call to action', copyFrame, CALL_TO_ACTION, language, {
          fontToken: 'oswald',
          color: paint.ribbonInk,
          letterSpacing: 120,
        }),
      ];
    }

    case 'fine-print':
    default: {
      const frame = frameAt(
        context,
        0.76,
        bilingual ? 0.1 : 0.06,
        bilingual ? 30 : 22,
        bilingual ? 10 : 4,
        { ink: paint.details, floor: 4.5 },
      );
      return wordingTexts('Offer details', frame, OFFER_DETAILS, language, {
        color: inkUnder(frame, context, paint.details),
        weight: 400,
        sizePt: Math.max(7, Math.min(14, context.heightMm * 0.035)),
      });
    }
  }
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

/**
 * The block as it inserts, on the smallest shelf label, where its floors keep
 * it compact enough to read as a thumbnail.
 */
export function adBlockPreviewData(
  kind: AdBlockKind,
  language: BlockLanguage,
  brandColors?: BrandPalette,
): LabelData {
  const block = AD_BLOCKS.find((candidate) => candidate.id === kind);
  return previewCard(
    block?.name ?? kind,
    buildAdBlock(kind, { widthMm: 38, heightMm: 25, language, brandColors }),
  );
}

export function isAdBlockKind(value: string): value is AdBlockKind {
  return AD_BLOCKS.some((block) => block.id === value);
}

import type { Frame, LabelBackground, LabelElement, Mm, ShapeElement } from '../types';
import { usedTokens } from './bindings';
import { contrastRatio, hexMix, inkOn, paintStops } from './brandKit';
import { shapeOutlinePoints } from './labelRender';
import type { BlockContext } from './adBlockTypes';
import { INK, PAPER } from './adBlockWording';

/** The colours the backdrop shows; white paper when there is none. */
export function backdropColours(background: LabelBackground | undefined): string[] {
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
function unreadableCost(
  frame: Frame,
  context: BlockContext,
  copy: BareCopy,
  sampleColours: (frame: Frame, context: BlockContext, quick: boolean) => string[],
): number {
  const colours = sampleColours(frame, context, true);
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
export function clearestFrame(
  context: BlockContext,
  width: Mm,
  height: Mm,
  preferred: { xMm: Mm; yMm: Mm },
  sampleColours: (frame: Frame, context: BlockContext, quick: boolean) => string[],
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
    const penalty = unreadableCost(candidate.frame, context, bare, sampleColours);
    if (covered + penalty < bestCost - 1e-6) {
      best = candidate;
      bestCost = covered + penalty;
    }
    // Sorted as they are, nothing later can beat a spot that reads.
    if (penalty === 0) break;
  }
  return best!.frame;
}

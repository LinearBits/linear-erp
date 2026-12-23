import type { Frame, LabelData, LabelElement, Mm, PriceElement, TextStyle } from '../types';
import { hexMix, inkOn, paintStops, type BrandPalette } from './brandKit';
import { shapeOutlinePoints } from './labelRender';
import { backdropColours, clearestFrame, type BareCopy } from './adBlockPlacement';
import {
  AD_BLOCKS,
  AD_BLOCK_MIME,
  isAdBlockKind,
  type AdBlockDefinition,
  type AdBlockKind,
  type BlockContext,
  type BlockLanguage,
} from './adBlockTypes';
import {
  AR_LINE_HEIGHT,
  CALL_TO_ACTION,
  CAIRO_INK_DESCENT_EM,
  DISCOUNT,
  HEADLINE,
  INK,
  OFFER_DETAILS,
  PAPER,
  arabicDescenderReserve,
  blockPaint,
  previewCard,
  price,
  scriptRows,
  shape,
  sideShare,
  turnedWith,
  wordingTexts,
  type Script,
} from './adBlockWording';

export {
  AD_BLOCKS,
  AD_BLOCK_MIME,
  AR_LINE_HEIGHT,
  CAIRO_INK_DESCENT_EM,
  arabicDescenderReserve,
  isAdBlockKind,
  previewCard,
  scriptRows,
  sideShare,
};
export type { AdBlockDefinition, AdBlockKind, BlockContext, BlockLanguage, Script };

/* ------------------------------------------------------------ surfaces */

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

export type { BareCopy };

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
  return clearestFrame(context, width, height, preferred, coloursUnder, bare);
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

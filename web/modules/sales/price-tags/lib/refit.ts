import type {
  DropShadow,
  Frame,
  ImageElement,
  LabelBackground,
  LabelElement,
  LineElement,
  Mm,
  PriceElement,
  PunchHole,
  ShapeElement,
  Stroke,
  TextElement,
  TextStroke,
  TextStyle,
} from '../types';
import { getLabelSize } from '../catalog/sizes';

export interface RefitSize {
  widthMm: Mm;
  heightMm: Mm;
}

const MIN_SIZE_PT = 0.1;

function roundHundredth(value: number): Mm {
  return Math.round(value * 100) / 100;
}

function roundPt(value: number): number {
  return Math.round(value * 10) / 10;
}

/**
 * Boxes follow each axis. A tilted box would shear under two different
 * factors, so it keeps its shape instead: it scales by `su` about its centre,
 * and the centre follows each axis.
 */
function scaleFrame(frame: Frame, sx: number, sy: number, su: number): Frame {
  const tilted = (frame.rotationDeg ?? 0) % 180 !== 0;
  const wMm = frame.wMm * (tilted ? su : sx);
  const hMm = frame.hMm * (tilted ? su : sy);
  const next: Frame = tilted
    ? {
        xMm: roundHundredth((frame.xMm + frame.wMm / 2) * sx - wMm / 2),
        yMm: roundHundredth((frame.yMm + frame.hMm / 2) * sy - hMm / 2),
        wMm: roundHundredth(wMm),
        hMm: roundHundredth(hMm),
      }
    : {
        xMm: roundHundredth(frame.xMm * sx),
        yMm: roundHundredth(frame.yMm * sy),
        wMm: roundHundredth(wMm),
        hMm: roundHundredth(hMm),
      };
  if (frame.rotationDeg !== undefined) next.rotationDeg = frame.rotationDeg;
  return next;
}

function scaleStroke(stroke: Stroke, s: number): Stroke {
  return { ...stroke, widthMm: roundHundredth(stroke.widthMm * s) };
}

function scaleTextStroke(stroke: TextStroke, s: number): TextStroke {
  return { ...stroke, widthMm: roundHundredth(stroke.widthMm * s) };
}

function scaleShadow(shadow: DropShadow, s: number): DropShadow {
  return {
    ...shadow,
    dxMm: roundHundredth(shadow.dxMm * s),
    dyMm: roundHundredth(shadow.dyMm * s),
    blurMm: roundHundredth(shadow.blurMm * s),
  };
}

function textStylePatch(style: TextStyle, s: number): Partial<TextStyle> {
  const patch: Partial<TextStyle> = {
    sizePt: Math.max(MIN_SIZE_PT, roundPt(style.sizePt * s)),
  };
  if (style.stroke) patch.stroke = scaleTextStroke(style.stroke, s);
  if (style.shadow) patch.shadow = scaleShadow(style.shadow, s);
  return patch;
}

function scaleTextBackground(
  background: { fill: string; radiusMm: Mm; paddingMm: Mm },
  s: number,
): { fill: string; radiusMm: Mm; paddingMm: Mm } {
  return {
    ...background,
    radiusMm: roundHundredth(background.radiusMm * s),
    paddingMm: roundHundredth(background.paddingMm * s),
  };
}

function scaleElement(element: LabelElement, sx: number, sy: number, su: number): LabelElement {
  const frame = scaleFrame(element.frame, sx, sy, su);

  switch (element.type) {
    case 'text':
    case 'price': {
      const next = {
        ...element,
        frame,
        style: { ...element.style, ...textStylePatch(element.style, su) },
      } as TextElement | PriceElement;
      if (element.background) {
        next.background = scaleTextBackground(element.background, su);
      }
      return next;
    }
    case 'shape': {
      const next: ShapeElement = { ...element, frame };
      if (element.radiusMm !== undefined) {
        next.radiusMm = roundHundredth(element.radiusMm * su);
      }
      if (element.stroke) next.stroke = scaleStroke(element.stroke, su);
      if (element.shadow) next.shadow = scaleShadow(element.shadow, su);
      return next;
    }
    case 'line': {
      const next: LineElement = {
        ...element,
        frame,
        stroke: scaleStroke(element.stroke, su),
      };
      return next;
    }
    case 'image': {
      const next: ImageElement = { ...element, frame };
      if (element.radiusMm !== undefined) {
        next.radiusMm = roundHundredth(element.radiusMm * su);
      }
      return next;
    }
    default:
      return { ...element, frame };
  }
}

/** Per-axis and uniform factors, or null when nothing should be scaled. */
function refitScale(from: RefitSize, to: RefitSize): { sx: number; sy: number; su: number } | null {
  const usable =
    Number.isFinite(from.widthMm) &&
    Number.isFinite(from.heightMm) &&
    Number.isFinite(to.widthMm) &&
    Number.isFinite(to.heightMm) &&
    from.widthMm > 0 &&
    from.heightMm > 0 &&
    to.widthMm > 0 &&
    to.heightMm > 0;
  if (!usable) return null;

  const sx = to.widthMm / from.widthMm;
  const sy = to.heightMm / from.heightMm;
  if (sx === 1 && sy === 1) return null;
  return { sx, sy, su: Math.sqrt(sx * sy) };
}

/**
 * Rescales a design from one label size to another. Positions and boxes follow
 * each axis; type, strokes and radii follow the geometric mean of the two
 * factors, so glyphs and corners never distort and a resize followed by its
 * reverse cancels exactly instead of ratcheting type down.
 */
export function refitElements(
  elements: LabelElement[],
  from: RefitSize,
  to: RefitSize,
): LabelElement[] {
  const scale = refitScale(from, to);
  if (!scale) return elements.map((element) => ({ ...element }));
  return elements.map((element) => scaleElement(element, scale.sx, scale.sy, scale.su));
}

/**
 * The label's own border width and corner radius on the new size, scaled by
 * the same geometric mean as element strokes and radii.
 */
export function refitBackground(
  background: LabelBackground,
  from: RefitSize,
  to: RefitSize,
): LabelBackground {
  const next = { ...background };
  const scale = refitScale(from, to);
  if (!scale) return next;
  if (background.borderWidthMm !== undefined) {
    next.borderWidthMm = roundHundredth(background.borderWidthMm * scale.su);
  }
  if (background.radiusMm !== undefined) {
    next.radiusMm = roundHundredth(background.radiusMm * scale.su);
  }
  return next;
}

export interface StockExtras {
  punchHole?: PunchHole | undefined;
  foldLine?: boolean | undefined;
}

/**
 * The punch hole and fold line a design keeps on a stock: catalog stock
 * without one drops it, while stock that has one and custom sizes keep the
 * design's own.
 */
export function stockExtras(sizeId: string | null, extras: StockExtras): StockExtras {
  const stock = getLabelSize(sizeId);
  return {
    punchHole: stock && !stock.punchHole ? undefined : extras.punchHole,
    foldLine: stock && !stock.foldLine ? undefined : extras.foldLine,
  };
}

import type {
  DropShadow,
  Frame,
  Gradient,
  HAlign,
  LabelData,
  LabelElement,
  Mm,
  PriceElement,
  Product,
  ProjectSettings,
  PunchHole,
  ShapeElement,
  TextElement,
  TextStyle,
} from '../types';
import { drawnTextLayout } from './labelRender';

/** What the design prints with, so text is mirrored as the canvas draws it. */
export interface MirrorContext {
  product: Product | null;
  settings: ProjectSettings;
}

const MM_SCALE = 1e6;
const UNIT_SCALE = 1e9;
const DEGREE_SCALE = 1e6;

function snap(value: number, scale: number): number {
  const snapped = Math.round(value * scale) / scale;
  return snapped === 0 ? 0 : snapped;
}

/**
 * Applies a reflection so that reflecting twice gives the input back bit for
 * bit wherever doubles allow it. Plain subtraction drifts (1 - (1 - 0.1) is
 * 0.09999999999999998), so a value is paired with, in order of preference:
 *  1. the value on a fine decimal grid nearest its reflection, when the two
 *     agree up to rounding noise (typed, snapped and rounded geometry);
 *  2. its plain reflection, when that reflects straight back to it;
 *  3. the grid partner, when that has no exact pair of its own.
 * Each rule picks the same pair from either end, so both ends round-trip.
 * The only values that cannot are rounding noise of a grid value (they come
 * back as that value) and values no reflection can reach exactly.
 */
function reflectExactly(value: number, reflect: (value: number) => number, scale: number): number {
  const tolerance = 1 / (scale * 1000);
  const raw = reflect(value);
  const partner = snap(raw, scale);
  const partnerReflection = reflect(partner);
  const gridPair = snap(partnerReflection, scale) === value;
  if (
    gridPair &&
    Math.abs(raw - partner) <= tolerance &&
    Math.abs(partnerReflection - value) <= tolerance
  )
    return partner;
  if (reflect(raw) === value) return raw;
  if (gridPair && reflect(partnerReflection) !== partner) return partner;
  return raw;
}

export function mirrorX(xMm: Mm, wMm: Mm, labelWidthMm: Mm): Mm {
  const travel = labelWidthMm - wMm;
  return reflectExactly(xMm, (x) => travel - x, MM_SCALE);
}

function mirrorFrame(frame: Frame, labelWidthMm: Mm): Frame {
  const next: Frame = {
    ...frame,
    xMm: mirrorX(frame.xMm, frame.wMm, labelWidthMm),
  };
  if (frame.rotationDeg) next.rotationDeg = -frame.rotationDeg;
  return next;
}

export function mirrorAlign<T extends HAlign>(align: T): T {
  if (align === 'left') return 'right' as T;
  if (align === 'right') return 'left' as T;
  return align;
}

/** A gradient's direction reflected left to right, kept within 0..360°. */
export function mirrorGradientAngle(angleDeg: number): number {
  return reflectExactly(
    angleDeg,
    (angle) => {
      const reflected = 180 - angle;
      if (reflected < 0) return reflected + 360;
      if (reflected >= 360) return reflected - 360;
      return reflected;
    },
    DEGREE_SCALE,
  );
}

function mirrorGradient(gradient: Gradient | undefined): Gradient | undefined {
  return gradient ? { ...gradient, angleDeg: mirrorGradientAngle(gradient.angleDeg) } : gradient;
}

function mirrorShadow(shadow: DropShadow | undefined): DropShadow | undefined {
  return shadow?.dxMm ? { ...shadow, dxMm: -shadow.dxMm } : shadow;
}

/**
 * Text with no explicit direction that reads right to left is drawn
 * right-aligned whether it is stored as left or right, so only an explicit
 * RTL flag can put it on the left. Such elements take the mirror of their
 * drawn alignment plus that flag; mirroring them twice draws the original
 * again but keeps the flag.
 */
function mirrorTextStyle<T extends TextStyle>(
  element: TextElement | PriceElement,
  style: T,
  context: MirrorContext,
): T {
  const drawn =
    style.rtl === undefined && style.align !== 'center'
      ? drawnTextLayout(element, context.product, context.settings)
      : null;
  const next: T = drawn?.rtl
    ? { ...style, align: mirrorAlign(drawn.align), rtl: true }
    : { ...style, align: mirrorAlign(style.align) };
  if (style.shadow) next.shadow = mirrorShadow(style.shadow);
  return next;
}

/**
 * Path outline points reflected inside the frame (x → 1 − x) and reversed,
 * so the outline keeps its winding. Malformed entries ride along untouched.
 */
export function mirrorVertices<T>(vertices: readonly T[]): T[] {
  return vertices
    .map((vertex) => {
      if (!vertex || typeof vertex !== 'object') return vertex;
      const { x } = vertex as { x?: unknown };
      if (typeof x !== 'number' || !Number.isFinite(x)) return vertex;
      return { ...vertex, x: reflectExactly(x, (v) => 1 - v, UNIT_SCALE) };
    })
    .reverse();
}

function mirrorShape(shape: ShapeElement, frame: Frame): ShapeElement {
  const next: ShapeElement = { ...shape, frame };
  if (shape.gradient) next.gradient = mirrorGradient(shape.gradient);
  if (shape.shadow) next.shadow = mirrorShadow(shape.shadow);
  if (Array.isArray(shape.vertices)) {
    next.vertices = mirrorVertices(shape.vertices);
  }
  return next;
}

/**
 * One element reflected across the vertical centre line of the label.
 * Rectangles, ellipses, starbursts, ribbons and triangles are drawn
 * symmetric about their own centre, so moving the frame is enough for them
 * to face the other way. Photos, barcodes and QR codes only move: flipping
 * them would mirror a product shot or make a code unscannable.
 */
export function mirrorElement(
  element: LabelElement,
  labelWidthMm: Mm,
  context: MirrorContext,
): LabelElement {
  const frame = mirrorFrame(element.frame, labelWidthMm);
  switch (element.type) {
    case 'text':
      return {
        ...element,
        frame,
        style: mirrorTextStyle(element, element.style, context),
      };
    case 'price':
      return {
        ...element,
        frame,
        style: mirrorTextStyle(element, element.style, context),
      };
    case 'shape':
      return mirrorShape(element, frame);
    default:
      return { ...element, frame };
  }
}

function mirrorPunchHole(punchHole: PunchHole | undefined): PunchHole | undefined {
  return punchHole ? { ...punchHole, align: mirrorAlign(punchHole.align) } : punchHole;
}

/**
 * The design flipped horizontally for a right-to-left market. Copy is never
 * reversed or translated; mirroring the result again gives the input back,
 * except that right-to-left text without an explicit direction keeps the
 * RTL flag it needed to be drawn on the other side.
 */
export function mirrorLabelData(data: LabelData, context: MirrorContext): LabelData {
  const next: LabelData = {
    ...data,
    background: data.background.gradient
      ? {
          ...data.background,
          gradient: mirrorGradient(data.background.gradient),
        }
      : data.background,
    elements: data.elements.map((element) => mirrorElement(element, data.size.widthMm, context)),
  };
  if (data.punchHole) next.punchHole = mirrorPunchHole(data.punchHole);
  return next;
}

import type { LabelStock } from '../catalog/labelPrinters';
import type { Frame, Mm, ResolvedLabel, ResolvedTextPrimitive } from '../types';
import { ptToMm } from './units';

type QuarterTurn = 0 | 90 | 180 | 270;
export type LabelRotation = 'auto' | QuarterTurn;
/** Actual size, fitted to the label's edges, or fitted inside its printable area. */
export type LabelScaling = 'actual' | 'label' | 'printable';

export interface LabelPlacementOptions {
  rotation: LabelRotation;
  scaling: LabelScaling;
}

/** Design mm to page mm, both y-down: x' = a·x + c·y + e, y' = b·x + d·y + f. */
export interface Affine {
  a: number;
  b: number;
  c: number;
  d: number;
  e: Mm;
  f: Mm;
}

export interface MmRect {
  xMm: Mm;
  yMm: Mm;
  wMm: Mm;
  hMm: Mm;
}

/** One design on one label page. Preview and PDF both draw from this. */
export interface LabelPlacement {
  pageWidthMm: Mm;
  pageHeightMm: Mm;
  rotationDeg: QuarterTurn;
  scale: number;
  transform: Affine;
  designRect: MmRect;
  /**
   * The label and its printable area are circles inscribed in the page and in
   * `printableRect`, so artwork fits by its diagonal, not by its sides.
   */
  round: boolean;
  printableRect: MmRect;
}

export const IDENTITY_AFFINE: Affine = { a: 1, b: 0, c: 0, d: 1, e: 0, f: 0 };

const EPSILON = 1e-6;
const EDGE_TOLERANCE_MM = 0.25;
const TURNS: Record<QuarterTurn, readonly [cos: number, sin: number]> = {
  0: [1, 0],
  90: [0, 1],
  180: [-1, 0],
  270: [0, -1],
};

const unsigned = (value: number): number => (value === 0 ? 0 : value);

export function isIdentityAffine(transform: Affine): boolean {
  return (Object.keys(IDENTITY_AFFINE) as Array<keyof Affine>).every(
    (key) => Math.abs(transform[key] - IDENTITY_AFFINE[key]) < EPSILON,
  );
}

export function applyAffine(transform: Affine, xMm: Mm, yMm: Mm): { xMm: Mm; yMm: Mm } {
  return {
    xMm: transform.a * xMm + transform.c * yMm + transform.e,
    yMm: transform.b * xMm + transform.d * yMm + transform.f,
  };
}

function boundsOf(points: ReadonlyArray<{ xMm: Mm; yMm: Mm }>): MmRect {
  const xs = points.map((point) => point.xMm);
  const ys = points.map((point) => point.yMm);
  const xMm = Math.min(...xs);
  const yMm = Math.min(...ys);
  return { xMm, yMm, wMm: Math.max(...xs) - xMm, hMm: Math.max(...ys) - yMm };
}

function corners(rect: MmRect): Array<{ xMm: Mm; yMm: Mm }> {
  const right = rect.xMm + rect.wMm;
  const bottom = rect.yMm + rect.hMm;
  return [
    { xMm: rect.xMm, yMm: rect.yMm },
    { xMm: right, yMm: rect.yMm },
    { xMm: rect.xMm, yMm: bottom },
    { xMm: right, yMm: bottom },
  ];
}

/** The bounding box of a rectangle once transformed. */
function transformRect(transform: Affine, rect: MmRect): MmRect {
  return boundsOf(corners(rect).map((point) => applyAffine(transform, point.xMm, point.yMm)));
}

function positive(value: number): number {
  return Number.isFinite(value) && value > EPSILON ? value : 1;
}

/** How much of a design the stock holds; 1 or more means it fits whole. */
function coverage(stock: LabelStock, widthMm: Mm, heightMm: Mm, scaling: LabelScaling): number {
  const across = stock.widthMm / widthMm;
  // Tape grows with the design, so turning it never buys more than a fit.
  if (stock.lengthMm === null) return Math.min(1, across);
  const fit = Math.min(across, stock.lengthMm / heightMm);
  return scaling === 'actual' ? Math.min(1, fit) : fit;
}

function autoTurn(
  stock: LabelStock,
  widthMm: Mm,
  heightMm: Mm,
  scaling: LabelScaling,
): QuarterTurn {
  const upright = coverage(stock, widthMm, heightMm, scaling);
  const turned = coverage(stock, heightMm, widthMm, scaling);
  return turned > upright + EPSILON ? 90 : 0;
}

function turnAndScale(
  turn: QuarterTurn,
  scale: number,
  design: { widthMm: Mm; heightMm: Mm },
  topLeft: { xMm: Mm; yMm: Mm },
): Affine {
  const [cos, sin] = TURNS[turn];
  const linear: Affine = {
    a: unsigned(cos * scale),
    b: unsigned(sin * scale),
    c: unsigned(-sin * scale),
    d: unsigned(cos * scale),
    e: 0,
    f: 0,
  };
  const box = transformRect(linear, {
    xMm: 0,
    yMm: 0,
    wMm: design.widthMm,
    hMm: design.heightMm,
  });
  return {
    ...linear,
    e: unsigned(topLeft.xMm - box.xMm),
    f: unsigned(topLeft.yMm - box.yMm),
  };
}

/** The largest scale that keeps a design inside a circle of this diameter. */
function inscribedScale(diameterMm: Mm, widthMm: Mm, heightMm: Mm): number {
  return diameterMm / Math.hypot(widthMm, heightMm);
}

/**
 * Lays one design on one label. Cut labels keep the roll's page; continuous
 * tape is as long as the design plus the unprinted strip at each end. Round
 * labels take the largest rectangle that fits inside the circle, so no corner
 * lands on the liner.
 */
export function placeLabel(
  stock: LabelStock,
  design: { widthMm: Mm; heightMm: Mm },
  options: LabelPlacementOptions,
): LabelPlacement {
  const widthMm = positive(design.widthMm);
  const heightMm = positive(design.heightMm);
  const rotationDeg =
    options.rotation === 'auto'
      ? autoTurn(stock, widthMm, heightMm, options.scaling)
      : options.rotation;
  const sideways = rotationDeg === 90 || rotationDeg === 270;
  const turnedW = sideways ? heightMm : widthMm;
  const turnedH = sideways ? widthMm : heightMm;
  const margins = stock.marginsMm;
  const round = stock.kind === 'round';
  const pageWidthMm = stock.widthMm;
  const printableW = Math.max(EPSILON, pageWidthMm - margins.left - margins.right);
  const toPrintable = options.scaling === 'printable';

  let pageHeightMm: Mm;
  let scale: number;
  let designRect: MmRect;
  if (stock.lengthMm === null) {
    const areaX = toPrintable ? margins.left : 0;
    const areaW = toPrintable ? printableW : pageWidthMm;
    scale = options.scaling === 'actual' ? 1 : areaW / turnedW;
    const wMm = turnedW * scale;
    const hMm = turnedH * scale;
    pageHeightMm = hMm + margins.top + margins.bottom;
    designRect = { xMm: areaX + (areaW - wMm) / 2, yMm: margins.top, wMm, hMm };
  } else {
    pageHeightMm = stock.lengthMm;
    const area: MmRect = toPrintable
      ? {
          xMm: margins.left,
          yMm: margins.top,
          wMm: printableW,
          hMm: Math.max(EPSILON, pageHeightMm - margins.top - margins.bottom),
        }
      : { xMm: 0, yMm: 0, wMm: pageWidthMm, hMm: pageHeightMm };
    scale =
      options.scaling === 'actual'
        ? 1
        : round
          ? inscribedScale(Math.min(area.wMm, area.hMm), turnedW, turnedH)
          : Math.min(area.wMm / turnedW, area.hMm / turnedH);
    const wMm = turnedW * scale;
    const hMm = turnedH * scale;
    designRect = {
      xMm: area.xMm + (area.wMm - wMm) / 2,
      yMm: area.yMm + (area.hMm - hMm) / 2,
      wMm,
      hMm,
    };
  }

  return {
    pageWidthMm,
    pageHeightMm,
    rotationDeg,
    scale,
    transform: turnAndScale(rotationDeg, scale, { widthMm, heightMm }, designRect),
    designRect,
    round,
    printableRect: {
      xMm: margins.left,
      yMm: margins.top,
      wMm: Math.max(0, pageWidthMm - margins.left - margins.right),
      hMm: Math.max(0, pageHeightMm - margins.top - margins.bottom),
    },
  };
}

function rotateAboutFrame(rect: MmRect, frame: Frame): MmRect {
  const deg = frame.rotationDeg ?? 0;
  if (!deg) return rect;
  const rad = (deg * Math.PI) / 180;
  const cos = Math.cos(rad);
  const sin = Math.sin(rad);
  const cx = frame.xMm + frame.wMm / 2;
  const cy = frame.yMm + frame.hMm / 2;
  return boundsOf(
    corners(rect).map(({ xMm, yMm }) => ({
      xMm: cx + (xMm - cx) * cos - (yMm - cy) * sin,
      yMm: cy + (xMm - cx) * sin + (yMm - cy) * cos,
    })),
  );
}

/** The em boxes of a text block's lines, placed as the renderers align them. */
function textBox(text: ResolvedTextPrimitive): MmRect | null {
  const widths = text.lines.map((line) => line.widthMm).filter((w) => w > 0);
  if (widths.length === 0) return null;
  const padding = text.background?.paddingMm ?? 0;
  const innerX = text.frame.xMm + padding;
  const innerY = text.frame.yMm + padding;
  const innerW = Math.max(0, text.frame.wMm - padding * 2);
  const innerH = Math.max(0, text.frame.hMm - padding * 2);
  const emMm = ptToMm(text.sizePt);
  const lineMm = emMm * text.lineHeight;
  const blockH = text.lines.length * lineMm;
  const top =
    text.valign === 'top'
      ? innerY
      : text.valign === 'bottom'
        ? innerY + innerH - blockH
        : innerY + (innerH - blockH) / 2;
  const leading = Math.max(0, (lineMm - emMm) / 2);
  const lefts = widths.map((w) =>
    text.align === 'left'
      ? innerX
      : text.align === 'right'
        ? innerX + innerW - w
        : innerX + (innerW - w) / 2,
  );
  const left = Math.min(...lefts);
  const right = Math.max(...lefts.map((x, index) => x + widths[index]!));
  return {
    xMm: left,
    yMm: top + leading,
    wMm: right - left,
    hMm: Math.max(0, blockH - leading * 2),
  };
}

/** Where a label's text, codes and photos sit. Fills, shapes and rules are left out. */
export function contentBoundsMm(label: ResolvedLabel): MmRect | null {
  const boxes: MmRect[] = [];
  for (const primitive of label.primitives) {
    const box =
      primitive.kind === 'text'
        ? textBox(primitive)
        : primitive.kind === 'modules' || (primitive.kind === 'image' && primitive.src !== '')
          ? {
              xMm: primitive.frame.xMm,
              yMm: primitive.frame.yMm,
              wMm: primitive.frame.wMm,
              hMm: primitive.frame.hMm,
            }
          : null;
    if (box) boxes.push(rotateAboutFrame(box, primitive.frame));
  }
  return boxes.length > 0 ? boundsOf(boxes.flatMap(corners)) : null;
}

/** True when a label's text, codes or photos reach into the strip the printer skips. */
export function contentOutsidePrintable(label: ResolvedLabel, placement: LabelPlacement): boolean {
  const content = contentBoundsMm(label);
  if (!content) return false;
  const box = transformRect(placement.transform, content);
  const area = placement.printableRect;
  if (placement.round) {
    const radius = Math.min(area.wMm, area.hMm) / 2 + EDGE_TOLERANCE_MM;
    const cx = area.xMm + area.wMm / 2;
    const cy = area.yMm + area.hMm / 2;
    return corners(box).some((point) => Math.hypot(point.xMm - cx, point.yMm - cy) > radius);
  }
  return (
    box.xMm < area.xMm - EDGE_TOLERANCE_MM ||
    box.yMm < area.yMm - EDGE_TOLERANCE_MM ||
    box.xMm + box.wMm > area.xMm + area.wMm + EDGE_TOLERANCE_MM ||
    box.yMm + box.hMm > area.yMm + area.hMm + EDGE_TOLERANCE_MM
  );
}

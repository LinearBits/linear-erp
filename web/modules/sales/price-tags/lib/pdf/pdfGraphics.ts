import type { PatternData, jsPDF } from 'jspdf';
import type { DropShadow, Frame, Gradient, Mm, Stroke } from '../../types';
import { gradientVector } from '../gradient';

export type Rgb = [number, number, number];

export const TEXT_FALLBACK: Rgb = [17, 20, 24];
export const MARK_COLOR: Rgb = [154, 164, 176];
export const MARK_WIDTH: Mm = 0.2;
export const ALIGN_INK: Rgb = [92, 101, 112];
export const ALIGN_CROSS: Rgb = [11, 87, 208];
export const ALIGN_FOOTER_PT = 7;

export function colorRgb(color: string | undefined): Rgb | null {
  if (!color) return null;
  const value = color.trim().toLowerCase();
  if (value === '' || value === 'none' || value === 'transparent') return null;
  if (value.startsWith('#')) {
    const hex = value.slice(1);
    if (hex.length === 3 || hex.length === 4) {
      const r = parseInt(hex.charAt(0) + hex.charAt(0), 16);
      const g = parseInt(hex.charAt(1) + hex.charAt(1), 16);
      const b = parseInt(hex.charAt(2) + hex.charAt(2), 16);
      if ([r, g, b].some(Number.isNaN)) return null;
      if (hex.length === 4 && parseInt(hex.charAt(3) + hex.charAt(3), 16) === 0) return null;
      return [r, g, b];
    }
    if (hex.length === 6 || hex.length === 8) {
      const r = parseInt(hex.slice(0, 2), 16);
      const g = parseInt(hex.slice(2, 4), 16);
      const b = parseInt(hex.slice(4, 6), 16);
      if ([r, g, b].some(Number.isNaN)) return null;
      if (hex.length === 8 && parseInt(hex.slice(6, 8), 16) === 0) return null;
      return [r, g, b];
    }
    return null;
  }
  const match = value.match(
    /^rgba?\(\s*([\d.]+)\s*[,\s]\s*([\d.]+)\s*[,\s]\s*([\d.]+)(?:\s*[,/]\s*([\d.]+%?))?\s*\)$/,
  );
  if (match) {
    if (match[4] !== undefined && parseFloat(match[4]) === 0) return null;
    return [Math.round(+match[1]!), Math.round(+match[2]!), Math.round(+match[3]!)];
  }
  if (value === 'white') return [255, 255, 255];
  if (value === 'black') return [0, 0, 0];
  return null;
}

export function colorAlpha(color: string | undefined): number {
  if (!color) return 1;
  const value = color.trim().toLowerCase();
  if (value.startsWith('#')) {
    const hex = value.slice(1);
    if (hex.length === 4) {
      return parseInt(hex.charAt(3) + hex.charAt(3), 16) / 255;
    }
    if (hex.length === 8) return parseInt(hex.slice(6, 8), 16) / 255;
    return 1;
  }
  const match = value.match(/^rgba?\([^,/]+[,\s][^,/]+[,\s][^,/]+[,/]\s*([\d.]+%?)\s*\)$/);
  if (!match) return 1;
  const raw = match[1];
  const parsed = raw!.endsWith('%') ? parseFloat(raw!) / 100 : parseFloat(raw!);
  return Number.isFinite(parsed) ? Math.min(1, Math.max(0, parsed)) : 1;
}

function dashPattern(dash: Stroke['dash']): number[] {
  if (dash === 'dashed') return [1.5, 1];
  if (dash === 'dotted') return [0.4, 0.8];
  return [];
}

export function setOpacity(doc: jsPDF, opacity: number): void {
  const host = doc as unknown as {
    GState: new (options: Record<string, number>) => unknown;
    setGState: (state: unknown) => void;
  };
  try {
    host.setGState(new host.GState({ opacity, 'stroke-opacity': opacity }));
  } catch {
    return;
  }
}

export function withOpacity(doc: jsPDF, opacity: number, draw: () => void): void {
  const faded = opacity < 1;
  if (faded) setOpacity(doc, opacity);
  draw();
  if (faded) setOpacity(doc, 1);
}

export function withAlpha(doc: jsPDF, base: number, alpha: number, draw: () => void): void {
  if (alpha >= 1) {
    draw();
    return;
  }
  setOpacity(doc, base * alpha);
  draw();
  setOpacity(doc, base);
}

function shapeStyle(hasFill: boolean, hasStroke: boolean): 'F' | 'S' | 'FD' | null {
  if (hasFill && hasStroke) return 'FD';
  if (hasFill) return 'F';
  if (hasStroke) return 'S';
  return null;
}

let gradientSeq = 0;

/**
 * jsPDF only exposes addShadingPattern in advanced API mode, so the
 * registration is fenced off and the painting stays in compatibility mode.
 */
export function registerGradient(
  doc: jsPDF,
  gradient: Gradient,
  frame: Frame,
  ox: Mm,
  oy: Mm,
): PatternData {
  const axis = gradientVector(gradient, {
    ...frame,
    xMm: frame.xMm + ox,
    yMm: frame.yMm + oy,
  });
  const k = doc.internal.scaleFactor;
  const pageHeight = doc.internal.pageSize.getHeight();
  const key = `pricetag-gradient-${(gradientSeq += 1)}`;
  const from = colorRgb(gradient.from) ?? [255, 255, 255];
  const to = colorRgb(gradient.to) ?? [255, 255, 255];
  doc.advancedAPI(() => {
    doc.addShadingPattern(
      key,
      doc.ShadingPattern(
        'axial',
        [axis.x1 * k, (pageHeight - axis.y1) * k, axis.x2 * k, (pageHeight - axis.y2) * k],
        [
          { offset: 0, color: from },
          { offset: 1, color: to },
        ],
      ),
    );
  });
  return { key, matrix: doc.unitMatrix };
}

/** A blurred shadow rasterised before drawing, placed in label mm. */
export interface ShadowImage {
  src: string;
  frame: Frame;
}

export type ShadowBaked = { shadowImage?: ShadowImage | undefined };

export function drawShadowImage(
  doc: jsPDF,
  image: ShadowImage | undefined,
  ox: Mm,
  oy: Mm,
): boolean {
  if (!image) return false;
  try {
    doc.addImage(
      image.src,
      'PNG',
      ox + image.frame.xMm,
      oy + image.frame.yMm,
      image.frame.wMm,
      image.frame.hMm,
      undefined,
      'FAST',
    );
    return true;
  } catch {
    return false;
  }
}

export function applyStroke(doc: jsPDF, stroke: Stroke): void {
  const color = colorRgb(stroke.color) ?? TEXT_FALLBACK;
  doc.setDrawColor(color[0], color[1], color[2]);
  doc.setLineWidth(Math.max(0.05, stroke.widthMm));
  doc.setLineDashPattern(dashPattern(stroke.dash), 0);
}

export function resetDash(doc: jsPDF): void {
  doc.setLineDashPattern([], 0);
}

export function drawFrameRect(
  doc: jsPDF,
  x: Mm,
  y: Mm,
  w: Mm,
  h: Mm,
  radiusMm: Mm,
  style: 'F' | 'S' | 'FD' | null,
): void {
  const radius = Math.max(0, Math.min(radiusMm, Math.min(w, h) / 2));
  if (radius > 0.01) doc.roundedRect(x, y, w, h, radius, radius, style);
  else doc.rect(x, y, w, h, style);
}

export function withRotation(
  doc: jsPDF,
  frame: Frame | null,
  ox: Mm,
  oy: Mm,
  draw: () => void,
): void {
  const deg = frame?.rotationDeg;
  if (!deg) {
    draw();
    return;
  }
  const k = doc.internal.scaleFactor;
  const cx = (ox + frame.xMm + frame.wMm / 2) * k;
  const cy = (doc.internal.pageSize.getHeight() - (oy + frame.yMm + frame.hMm / 2)) * k;
  // PDF space is y-up, so negate to keep positive degrees clockwise on paper.
  const rad = (-deg * Math.PI) / 180;
  const cos = Math.cos(rad);
  const sin = Math.sin(rad);
  doc.saveGraphicsState();
  doc.setCurrentTransformationMatrix(
    doc.Matrix(cos, sin, -sin, cos, cx - cx * cos + cy * sin, cy - cx * sin - cy * cos),
  );
  draw();
  doc.restoreGraphicsState();
}

export type ShapePath = (dx: Mm, dy: Mm, style: 'F' | 'S' | 'FD' | null) => void;

export interface ShapePaintable extends ShadowBaked {
  frame: Frame;
  fill?: string | undefined;
  gradient?: Gradient | undefined;
  stroke?: Stroke | undefined;
  shadow?: DropShadow | undefined;
  opacity: number;
}

/** The offset copy takes the shape's own paint, so an outline casts a ring. */
function paintShapeShadow(
  doc: jsPDF,
  shape: ShapePaintable,
  style: 'F' | 'S' | 'FD',
  path: ShapePath,
  ox: Mm,
  oy: Mm,
): void {
  if (drawShadowImage(doc, shape.shadowImage, ox, oy)) return;
  const { shadow, stroke } = shape;
  if (!shadow) return;
  const rgb = colorRgb(shadow.color);
  if (!rgb) return;
  withAlpha(doc, shape.opacity, colorAlpha(shadow.color), () => {
    doc.setFillColor(rgb[0], rgb[1], rgb[2]);
    if (stroke) applyStroke(doc, { ...stroke, color: shadow.color });
    path(shadow.dxMm, shadow.dyMm, style);
  });
}

/**
 * The canvas and SVG fade a shape as one group, so its fill hides the shadow
 * beneath it. PDF fades every paint on its own, so a faded filled shape casts
 * its shadow only outside its outline: through an even-odd clip of the outline
 * inside a box the shadow cannot reach past.
 */
function paintShadowOutside(
  doc: jsPDF,
  shape: ShapePaintable,
  style: 'F' | 'FD',
  path: ShapePath,
  ox: Mm,
  oy: Mm,
): void {
  const { frame, shadow, stroke } = shape;
  // Outline points stay inside the frame, and neither the offset, the blur
  // nor a mitred outline carries the shadow further than this.
  const reach =
    frame.wMm +
    frame.hMm +
    1 +
    (shadow ? Math.abs(shadow.dxMm) + Math.abs(shadow.dyMm) + 2 * Math.max(0, shadow.blurMm) : 0) +
    (stroke ? 2 * Math.max(0.05, stroke.widthMm) : 0);
  doc.saveGraphicsState();
  doc.rect(
    ox + frame.xMm - reach,
    oy + frame.yMm - reach,
    frame.wMm + reach * 2,
    frame.hMm + reach * 2,
    null,
  );
  path(0, 0, null);
  doc.clipEvenOdd();
  doc.discardPath();
  paintShapeShadow(doc, shape, style, path, ox, oy);
  doc.restoreGraphicsState();
}

export function paintShape(
  doc: jsPDF,
  shape: ShapePaintable,
  path: ShapePath,
  ox: Mm,
  oy: Mm,
): void {
  const fill = colorRgb(shape.fill);
  const style = shapeStyle(
    fill !== null || shape.gradient !== undefined,
    shape.stroke !== undefined,
  );
  if (!style) return;

  withOpacity(doc, shape.opacity, () => {
    // An outline alone hides nothing, so its shadow is not cut back.
    if (shape.shadow && shape.opacity < 1 && style !== 'S') {
      paintShadowOutside(doc, shape, style, path, ox, oy);
    } else {
      paintShapeShadow(doc, shape, style, path, ox, oy);
    }
    if (shape.gradient) {
      const pattern = registerGradient(doc, shape.gradient, shape.frame, ox, oy);
      path(0, 0, null);
      doc.fill(pattern);
      if (shape.stroke) {
        applyStroke(doc, shape.stroke);
        path(0, 0, 'S');
      }
    } else {
      if (fill) doc.setFillColor(fill[0], fill[1], fill[2]);
      if (shape.stroke) applyStroke(doc, shape.stroke);
      path(0, 0, style);
    }
    resetDash(doc);
  });
}

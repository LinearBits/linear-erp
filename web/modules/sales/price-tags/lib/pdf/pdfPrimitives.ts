import type { jsPDF } from 'jspdf';
import type { AppRuntime } from '@/lib/runtime/appRuntimeTypes';
import { currentAppRuntime } from '@/lib/runtime/currentAppRuntime';
import type {
  Frame,
  Mm,
  ResolvedImagePrimitive,
  ResolvedLabel,
  ResolvedPrimitive,
  ResolvedRectPrimitive,
} from '../../types';
import { isIdentityAffine, type LabelPlacement } from '../labelPrinterLayout';
import { bleedArtworkFrame, hasBleed, NO_BLEED, type LabelBleed } from '../sheetMath';
import {
  applyStroke,
  colorRgb,
  drawFrameRect,
  paintShape,
  registerGradient,
  resetDash,
  setOpacity,
  withOpacity,
  withRotation,
  type ShapePath,
} from './pdfGraphics';
import { drawModulesPrimitive, drawTextPrimitive } from './pdfText';

export type LabelPage = Pick<LabelPlacement, 'pageWidthMm' | 'pageHeightMm' | 'transform'>;

function imageFrameForFit(
  frame: Frame,
  fit: ResolvedImagePrimitive['fit'],
  sourceWidth: number,
  sourceHeight: number,
): Frame {
  if (
    fit === 'fill' ||
    !Number.isFinite(sourceWidth) ||
    !Number.isFinite(sourceHeight) ||
    sourceWidth <= 0 ||
    sourceHeight <= 0 ||
    frame.wMm <= 0 ||
    frame.hMm <= 0
  ) {
    return { ...frame, rotationDeg: undefined };
  }

  const sourceRatio = sourceWidth / sourceHeight;
  const frameRatio = frame.wMm / frame.hMm;
  const matchWidth = fit === 'contain' ? sourceRatio >= frameRatio : sourceRatio < frameRatio;
  const wMm = matchWidth ? frame.wMm : frame.hMm * sourceRatio;
  const hMm = matchWidth ? frame.wMm / sourceRatio : frame.hMm;
  return {
    xMm: frame.xMm + (frame.wMm - wMm) / 2,
    yMm: frame.yMm + (frame.hMm - hMm) / 2,
    wMm,
    hMm,
  };
}

export function drawImagePrimitive(doc: jsPDF, p: ResolvedImagePrimitive, ox: Mm, oy: Mm): void {
  if (!p.src) return;
  const format = p.src.startsWith('data:image/png')
    ? 'PNG'
    : p.src.startsWith('data:image/webp')
      ? 'WEBP'
      : 'JPEG';
  try {
    const properties = doc.getImageProperties(p.src);
    const imageFrame = imageFrameForFit(
      p.frame,
      p.fit,
      Number(properties.width),
      Number(properties.height),
    );
    const radius = Math.max(0, Math.min(p.radiusMm, p.frame.wMm / 2, p.frame.hMm / 2));

    doc.saveGraphicsState();
    try {
      if (radius > 0.01) {
        doc.roundedRect(
          ox + p.frame.xMm,
          oy + p.frame.yMm,
          p.frame.wMm,
          p.frame.hMm,
          radius,
          radius,
          null,
        );
      } else {
        doc.rect(ox + p.frame.xMm, oy + p.frame.yMm, p.frame.wMm, p.frame.hMm, null);
      }
      doc.clip();
      doc.discardPath();
      doc.addImage(
        p.src,
        format,
        ox + imageFrame.xMm,
        oy + imageFrame.yMm,
        imageFrame.wMm,
        imageFrame.hMm,
        undefined,
        'FAST',
      );
    } finally {
      doc.restoreGraphicsState();
    }
  } catch {
    return;
  }
}

function drawPrimitive(
  doc: jsPDF,
  primitive: ResolvedPrimitive,
  ox: Mm,
  oy: Mm,
  runtime: AppRuntime = currentAppRuntime(),
): void {
  withRotation(doc, primitive.frame, ox, oy, () =>
    drawPrimitiveBody(doc, primitive, ox, oy, runtime),
  );
}

function drawPrimitiveBody(
  doc: jsPDF,
  primitive: ResolvedPrimitive,
  ox: Mm,
  oy: Mm,
  runtime: AppRuntime = currentAppRuntime(),
): void {
  switch (primitive.kind) {
    case 'text':
      withOpacity(doc, primitive.opacity, () => drawTextPrimitive(doc, primitive, ox, oy, runtime));
      return;
    case 'rect': {
      const path: ShapePath = (dx, dy, style) =>
        drawFrameRect(
          doc,
          ox + primitive.frame.xMm + dx,
          oy + primitive.frame.yMm + dy,
          primitive.frame.wMm,
          primitive.frame.hMm,
          primitive.radiusMm,
          style,
        );
      paintShape(doc, primitive, path, ox, oy);
      return;
    }
    case 'ellipse': {
      const path: ShapePath = (dx, dy, style) =>
        doc.ellipse(
          ox + primitive.frame.xMm + primitive.frame.wMm / 2 + dx,
          oy + primitive.frame.yMm + primitive.frame.hMm / 2 + dy,
          primitive.frame.wMm / 2,
          primitive.frame.hMm / 2,
          style,
        );
      paintShape(doc, primitive, path, ox, oy);
      return;
    }
    case 'polygon': {
      if (primitive.points.length < 2) return;
      const segments = primitive.points
        .slice(1)
        .map((point, i) => [
          point.xMm - primitive.points[i]!.xMm,
          point.yMm - primitive.points[i]!.yMm,
        ]);
      const path: ShapePath = (dx, dy, style) =>
        doc.lines(
          segments,
          ox + primitive.points[0]!.xMm + dx,
          oy + primitive.points[0]!.yMm + dy,
          [1, 1],
          style,
          true,
        );
      paintShape(doc, primitive, path, ox, oy);
      return;
    }
    case 'line':
      withOpacity(doc, primitive.opacity, () => {
        applyStroke(doc, primitive.stroke);
        doc.line(
          ox + primitive.x1Mm,
          oy + primitive.y1Mm,
          ox + primitive.x2Mm,
          oy + primitive.y2Mm,
        );
        resetDash(doc);
      });
      return;
    case 'image':
      withOpacity(doc, primitive.opacity, () => drawImagePrimitive(doc, primitive, ox, oy));
      return;
    case 'modules':
      withOpacity(doc, primitive.opacity, () =>
        drawModulesPrimitive(doc, primitive, ox, oy, runtime),
      );
      return;
  }
}

/** Full-bleed artwork grown into a sheet bleed; a gradient keeps its axis. */
function drawBledRect(
  doc: jsPDF,
  primitive: ResolvedRectPrimitive,
  grown: Frame,
  ox: Mm,
  oy: Mm,
): void {
  const path: ShapePath = (dx, dy, style) =>
    drawFrameRect(doc, ox + grown.xMm + dx, oy + grown.yMm + dy, grown.wMm, grown.hMm, 0, style);
  paintShape(doc, primitive, path, ox, oy);
}

/**
 * Draws a label with its top-left at the origin, clipped to its outline. A
 * sheet bleed grows a square label's clip, background and full-bleed bands
 * past the trim, so a cut just outside the mark leaves no paper edge; the
 * border stays on the trim.
 */
export function drawLabel(
  doc: jsPDF,
  resolved: ResolvedLabel,
  originX: Mm,
  originY: Mm,
  bleed: LabelBleed = NO_BLEED,
  runtime: AppRuntime = currentAppRuntime(),
): void {
  doc.saveGraphicsState();
  try {
    // Skia cuts mitred joins off at 4 on screen, where PDF's default of 10
    // lets a thin join in a stroked glyph spike. jsPDF scales it like a length.
    doc.setLineMiterLimit(4 / doc.internal.scaleFactor);
    const { background } = resolved;
    const radius = background.radiusMm ?? 0;
    const trim = (style: 'F' | 'S' | null) =>
      drawFrameRect(doc, originX, originY, resolved.widthMm, resolved.heightMm, radius, style);
    const bled = hasBleed(bleed);
    const outline = bled
      ? (style: 'F' | null) =>
          doc.rect(
            originX - bleed.left,
            originY - bleed.top,
            resolved.widthMm + bleed.left + bleed.right,
            resolved.heightMm + bleed.top + bleed.bottom,
            style,
          )
      : trim;
    outline(null);
    doc.clip();
    doc.discardPath();

    const fill = colorRgb(background.fill);
    if (fill) {
      doc.setFillColor(fill[0], fill[1], fill[2]);
      outline('F');
    }
    if (background.gradient) {
      const frame: Frame = {
        xMm: 0,
        yMm: 0,
        wMm: resolved.widthMm,
        hMm: resolved.heightMm,
      };
      // The axis stays on the trim; the shading extends its end colours
      // into the bleed.
      const pattern = registerGradient(doc, background.gradient, frame, originX, originY);
      outline(null);
      doc.fill(pattern);
    }
    const border = colorRgb(background.borderColor);
    if (border) {
      // Only the border's inner half shows, as on the canvas, bleed or not.
      if (bled) {
        doc.saveGraphicsState();
        trim(null);
        doc.clip();
        doc.discardPath();
      }
      doc.setDrawColor(border[0], border[1], border[2]);
      doc.setLineWidth(Math.max(0.05, background.borderWidthMm ?? 0.3));
      resetDash(doc);
      trim('S');
      if (bled) doc.restoreGraphicsState();
    }

    for (const primitive of resolved.primitives) {
      const grown = bled ? bleedArtworkFrame(primitive, resolved, bleed) : null;
      if (grown && primitive.kind === 'rect') drawBledRect(doc, primitive, grown, originX, originY);
      else drawPrimitive(doc, primitive, originX, originY, runtime);
    }

    if (resolved.punchHole) {
      const hole = resolved.punchHole;
      const r = hole.diameterMm / 2;
      const cx =
        hole.align === 'left'
          ? originX + 4 + r
          : hole.align === 'right'
            ? originX + resolved.widthMm - 4 - r
            : originX + resolved.widthMm / 2;
      const cy = originY + hole.offsetMm;
      doc.setFillColor(255, 255, 255);
      setOpacity(doc, 0.7);
      doc.circle(cx, cy, r, 'F');
      doc.setDrawColor(17, 20, 24);
      doc.setLineWidth(0.2);
      doc.setLineDashPattern([1, 1], 0);
      setOpacity(doc, 0.45);
      doc.circle(cx, cy, r, 'S');
      setOpacity(doc, 1);
      resetDash(doc);
    }

    if (resolved.foldLine) {
      doc.setDrawColor(17, 20, 24);
      doc.setLineWidth(0.2);
      doc.setLineDashPattern([1.5, 1], 0);
      setOpacity(doc, 0.35);
      const x = originX + resolved.widthMm / 2;
      doc.line(x, originY, x, originY + resolved.heightMm);
      setOpacity(doc, 1);
      resetDash(doc);
    }
  } finally {
    doc.restoreGraphicsState();
  }
}

/**
 * Draws a label through its page transform. The design keeps its own
 * coordinates and one cm operator turns and scales the lot, so rotated
 * primitives, clips and shadings stay exactly as they draw unplaced.
 */
export function drawLabelPage(
  doc: jsPDF,
  label: ResolvedLabel,
  page: LabelPage,
  runtime: AppRuntime = currentAppRuntime(),
): void {
  const t = page.transform;
  if (isIdentityAffine(t)) {
    drawLabel(doc, label, 0, 0, NO_BLEED, runtime);
    return;
  }
  // The transform maps y-down mm; PDF space is y-up points on this page.
  const k = doc.internal.scaleFactor;
  const h = page.pageHeightMm;
  doc.saveGraphicsState();
  doc.setCurrentTransformationMatrix(
    doc.Matrix(t.a, -t.b, -t.c, t.d, (t.c * h + t.e) * k, (h - t.d * h - t.f) * k),
  );
  drawLabel(doc, label, 0, 0, NO_BLEED, runtime);
  doc.restoreGraphicsState();
}

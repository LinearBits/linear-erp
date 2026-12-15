import type { Frame, Gradient, Mm } from '../types';

export interface GradientVector {
  x1: Mm;
  y1: Mm;
  x2: Mm;
  y2: Mm;
}

function angleOf(gradient: Gradient): number {
  return Number.isFinite(gradient.angleDeg) ? gradient.angleDeg : 0;
}

function trim(value: number): string {
  return String(Math.round(value * 1000) / 1000);
}

/** CSS measures its gradient angle from "up", ours from "right". */
export function cssGradient(gradient: Gradient): string {
  return `linear-gradient(${trim(angleOf(gradient) + 90)}deg, ${gradient.from}, ${gradient.to})`;
}

/**
 * The CSS gradient that paints `box` with a gradient laid out on `frame`: the
 * axis stays on the frame and the end colours carry on past it, as a PDF
 * shading extends them. Both boxes share one coordinate space.
 */
export function cssGradientOver(gradient: Gradient, frame: Frame, box: Frame): string {
  const inner = gradientVector(gradient, frame);
  const outer = gradientVector(gradient, box);
  const dx = outer.x2 - outer.x1;
  const dy = outer.y2 - outer.y1;
  const lengthSq = dx * dx + dy * dy;
  if (!(lengthSq > 0)) return cssGradient(gradient);
  const stop = (x: Mm, y: Mm) =>
    `${trim((((x - outer.x1) * dx + (y - outer.y1) * dy) / lengthSq) * 100)}%`;
  return (
    `linear-gradient(${trim(angleOf(gradient) + 90)}deg, ` +
    `${gradient.from} ${stop(inner.x1, inner.y1)}, ` +
    `${gradient.to} ${stop(inner.x2, inner.y2)})`
  );
}

export function gradientVector(gradient: Gradient, frame: Frame): GradientVector {
  const radians = (angleOf(gradient) * Math.PI) / 180;
  const dx = Math.cos(radians);
  const dy = Math.sin(radians);
  const width = Math.max(0, frame.wMm);
  const height = Math.max(0, frame.hMm);
  const length = Math.abs(width * dx) + Math.abs(height * dy);
  const cx = frame.xMm + width / 2;
  const cy = frame.yMm + height / 2;
  const halfX = (dx * length) / 2;
  const halfY = (dy * length) / 2;
  return {
    x1: cx - halfX,
    y1: cy - halfY,
    x2: cx + halfX,
    y2: cy + halfY,
  };
}

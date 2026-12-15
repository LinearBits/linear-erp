import type { Frame, Gradient, ShapeElement, ShapeKind, Stroke } from '../model.js';
import { MAX_PATH_VERTICES } from '../model.js';
import {
  clamp,
  clampFrame,
  finite,
  shadowMm,
  toVertices,
  unclippedFrame,
  type Artboard,
  type Box,
  type HardShadow,
  type Ink,
  type Place,
  type Pt,
} from './artboard.js';

export interface Paint {
  /** Defaults to the gradient's first stop, else transparent. */
  fill?: string | undefined;
  gradient?: Gradient | undefined;
  stroke?: (Ink & { dash?: Stroke['dash'] | undefined }) | undefined;
  shadow?: HardShadow | undefined;
  opacity?: number | undefined;
  name?: string | undefined;
}

export function paintProps(ab: Artboard, paint: Paint): Partial<ShapeElement> {
  return {
    fill: paint.fill ?? paint.gradient?.from ?? 'transparent',
    ...(paint.gradient ? { gradient: { ...paint.gradient } } : {}),
    ...(paint.stroke
      ? {
          stroke: {
            color: paint.stroke.color,
            widthMm: ab.mm(paint.stroke.px),
            dash: paint.stroke.dash ?? 'solid',
          },
        }
      : {}),
    ...(paint.shadow ? { shadow: shadowMm(ab, paint.shadow) } : {}),
    ...(paint.opacity !== undefined ? { opacity: paint.opacity } : {}),
  };
}

export function shape(
  ab: Artboard,
  id: string,
  kind: Exclude<ShapeKind, 'path'>,
  place: Place,
  paint: Paint & { radiusPx?: number | undefined; points?: number | undefined },
): ShapeElement {
  return {
    id,
    type: 'shape',
    name: paint.name ?? id,
    frame: ab.place(place),
    shape: kind,
    fill: 'transparent',
    ...paintProps(ab, paint),
    ...(paint.radiusPx !== undefined ? { radiusMm: ab.mm(paint.radiusPx) } : {}),
    ...(paint.points !== undefined ? { points: paint.points } : {}),
  };
}

export function path(
  ab: Artboard,
  id: string,
  place: Place,
  vertices: readonly Pt[],
  paint: Paint,
): ShapeElement {
  const raw = unclippedFrame(ab, place);
  const frame = clampFrame(raw, ab.size);
  return {
    id,
    type: 'shape',
    name: paint.name ?? id,
    frame,
    shape: 'path',
    fill: 'transparent',
    vertices: fitOutline(raw, frame, vertices),
    ...paintProps(ab, paint),
  };
}

export function collapsed(): Pt[] {
  return [
    { x: 0, y: 0 },
    { x: 0, y: 0 },
    { x: 0, y: 0 },
  ];
}

export function fitOutline(raw: Frame, frame: Frame, vertices: readonly Pt[]): Pt[] {
  const unit = vertices.map((vertex) => ({
    x: clamp(finite(vertex.x), 0, 1),
    y: clamp(finite(vertex.y), 0, 1),
  }));
  const cut = (
    [
      [raw.xMm, frame.xMm],
      [raw.yMm, frame.yMm],
      [raw.wMm, frame.wMm],
      [raw.hMm, frame.hMm],
    ] as const
  ).some(([asked, placed]) => !(Math.abs(asked - placed) <= 1e-6));
  if (!cut) return thinOutline(unit);
  if (frame.wMm <= 0 || frame.hMm <= 0) return collapsed();
  const inside = clipPolygon(
    unit.map((vertex) => ({
      x: finite(raw.xMm) + vertex.x * finite(raw.wMm),
      y: finite(raw.yMm) + vertex.y * finite(raw.hMm),
    })),
    frame.xMm,
    frame.yMm,
    frame.xMm + frame.wMm,
    frame.yMm + frame.hMm,
  );
  if (inside.length < 3) return collapsed();
  return thinOutline(
    toVertices(
      inside.map((point) => ({
        x: point.x - frame.xMm,
        y: point.y - frame.yMm,
      })),
      frame.wMm,
      frame.hMm,
    ),
  );
}

export function thinOutline(vertices: Pt[]): Pt[] {
  if (vertices.length <= MAX_PATH_VERTICES) return vertices;
  const step = vertices.length / MAX_PATH_VERTICES;
  return Array.from({ length: MAX_PATH_VERTICES }, (_, i) => vertices[Math.floor(i * step)]!);
}

export function clipPolygon(points: readonly Pt[], x0: number, y0: number, x1: number, y1: number): Pt[] {
  const atX =
    (x: number) =>
    (a: Pt, b: Pt): Pt => ({
      x,
      y: a.y + ((b.y - a.y) * (x - a.x)) / (b.x - a.x),
    });
  const atY =
    (y: number) =>
    (a: Pt, b: Pt): Pt => ({
      x: a.x + ((b.x - a.x) * (y - a.y)) / (b.y - a.y),
      y,
    });
  const sides: Array<[(point: Pt) => boolean, (a: Pt, b: Pt) => Pt]> = [
    [(point) => point.x >= x0, atX(x0)],
    [(point) => point.x <= x1, atX(x1)],
    [(point) => point.y >= y0, atY(y0)],
    [(point) => point.y <= y1, atY(y1)],
  ];
  let result = points.map((point) => ({ ...point }));
  for (const [inside, cross] of sides) {
    const input = result;
    result = [];
    input.forEach((current, i) => {
      const previous = input[(i + input.length - 1) % input.length];
      if (inside(current)) {
        if (!inside(previous!)) result.push(cross(previous!, current));
        result.push(current);
      } else if (inside(previous!)) {
        result.push(cross(previous!, current));
      }
    });
  }
  return result;
}

export function placePolygon(
  ab: Artboard,
  points: readonly Pt[],
): { box: Box; frame: Frame; vertices: Pt[] } {
  const inside = clipPolygon(
    points.map((point) => ({ x: finite(point.x), y: finite(point.y) })),
    0,
    0,
    ab.refW,
    ab.refH,
  );
  if (inside.length < 3) {
    return {
      box: [0, 0, 0, 0],
      frame: ab.frame(0, 0, 0, 0),
      vertices: collapsed(),
    };
  }
  const xs = inside.map((point) => point.x);
  const ys = inside.map((point) => point.y);
  const minX = Math.min(...xs);
  const minY = Math.min(...ys);
  const w = Math.max(...xs) - minX;
  const h = Math.max(...ys) - minY;
  const box: Box = [minX, minY, w, h];
  return {
    box,
    frame: ab.frame(minX, minY, w, h),
    vertices: toVertices(
      inside.map((point) => ({ x: point.x - minX, y: point.y - minY })),
      w,
      h,
    ),
  };
}

export function polygon(
  ab: Artboard,
  id: string,
  points: readonly Pt[],
  paint: Paint,
): ShapeElement {
  const placed = placePolygon(ab, points);
  return path(ab, id, placed.box, placed.vertices, paint);
}

export function roundCorners(
  points: readonly Pt[],
  radius: number | readonly number[],
  segments = 6,
): Pt[] {
  const count = points.length;
  if (count < 3) return points.map((point) => ({ ...point }));
  const result: Pt[] = [];
  for (let i = 0; i < count; i += 1) {
    const corner = points[i];
    const r = Math.max(0, typeof radius === 'number' ? radius : (radius[i] ?? 0));
    const prev = points[(i + count - 1) % count];
    const next = points[(i + 1) % count];
    const toPrev = { x: prev!.x - corner!.x, y: prev!.y - corner!.y };
    const toNext = { x: next!.x - corner!.x, y: next!.y - corner!.y };
    const lenPrev = Math.hypot(toPrev.x, toPrev.y);
    const lenNext = Math.hypot(toNext.x, toNext.y);
    if (r === 0 || lenPrev === 0 || lenNext === 0) {
      result.push({ ...corner! });
      continue;
    }
    const a = { x: toPrev.x / lenPrev, y: toPrev.y / lenPrev };
    const b = { x: toNext.x / lenNext, y: toNext.y / lenNext };
    const angle = Math.acos(clamp(a.x * b.x + a.y * b.y, -1, 1));
    if (angle < 1e-6 || Math.PI - angle < 1e-6) {
      result.push({ ...corner! });
      continue;
    }
    const tangent = Math.min(r / Math.tan(angle / 2), lenPrev / 2, lenNext / 2);
    const effective = tangent * Math.tan(angle / 2);
    const start = { x: corner!.x + a.x * tangent, y: corner!.y + a.y * tangent };
    const end = { x: corner!.x + b.x * tangent, y: corner!.y + b.y * tangent };
    const bisector = { x: a.x + b.x, y: a.y + b.y };
    const bisectorLen = Math.hypot(bisector.x, bisector.y);
    const centreDistance = effective / Math.sin(angle / 2);
    const centre = {
      x: corner!.x + (bisector.x / bisectorLen) * centreDistance,
      y: corner!.y + (bisector.y / bisectorLen) * centreDistance,
    };
    const from = Math.atan2(start.y - centre.y, start.x - centre.x);
    let sweep = Math.atan2(end.y - centre.y, end.x - centre.x) - from;
    while (sweep > Math.PI) sweep -= Math.PI * 2;
    while (sweep < -Math.PI) sweep += Math.PI * 2;
    for (let s = 0; s <= segments; s += 1) {
      const theta = from + (sweep * s) / segments;
      result.push({
        x: centre.x + Math.cos(theta) * effective,
        y: centre.y + Math.sin(theta) * effective,
      });
    }
  }
  return result;
}

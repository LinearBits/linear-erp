import type { Frame, ShapeElement } from '../model.js';
import { finite, toVertices, type Artboard, type Box, type Pt } from './artboard.js';
import { path, placePolygon, roundCorners, type Paint } from './shapes.js';

export { toVertices };

export function rng(seed: number): () => number {
  let state = Math.floor(finite(seed)) >>> 0;
  return () => {
    state = (state + 0x6d2b79f5) >>> 0;
    let t = state;
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

export function mirrorVertices(vertices: readonly Pt[]): Pt[] {
  return vertices.map((vertex) => ({ x: 1 - vertex.x, y: vertex.y })).reverse();
}

export interface TaperOptions {
  /** Semicircular cap at the first point. */
  roundStart?: boolean | undefined;
  /** Semicircular cap at the last point. */
  roundEnd?: boolean | undefined;
  /** Arc points per cap. Default 10. */
  capSegments?: number | undefined;
  /** Outer joins longer than this many half-widths are bevelled. Default 2. */
  miterLimit?: number | undefined;
}

export interface SideVertex {
  point: Pt;
  source: number;
}

export function taperedStroke(
  centerline: readonly Pt[],
  widthAt: (t: number) => number,
  opts: TaperOptions = {},
): Pt[] {
  const line = centerline.filter(
    (point, i) =>
      i === 0 || Math.hypot(point.x - centerline[i - 1]!.x, point.y - centerline[i - 1]!.y) > 1e-9,
  );
  if (line.length < 2) return line.map((point) => ({ ...point }));
  const miterLimit = opts.miterLimit ?? 2;
  const capSegments = opts.capSegments ?? 10;
  const last = line.length - 1;
  const lengths = line
    .slice(1)
    .map((point, i) => Math.hypot(point.x - line[i]!.x, point.y - line[i]!.y));
  const total = lengths.reduce((sum, value) => sum + value, 0);
  const dirs = line.slice(1).map((point, i) => ({
    x: (point.x - line[i]!.x) / lengths[i]!,
    y: (point.y - line[i]!.y) / lengths[i]!,
  }));
  const normal = (d: Pt): Pt => ({ x: -d.y, y: d.x });
  let travelled = 0;
  const halves = line.map((_, i) => {
    if (i > 0) travelled += lengths[i - 1]!;
    return Math.max(0, widthAt(total > 0 ? travelled / total : 0)) / 2;
  });

  // Signed turn at each interior point (positive towards +normal, which
  // makes the left side the inner one) and how far back along each
  // neighbouring segment its inner miter lands: half * tan(turn / 2).
  const turns = line.map((_, i) => {
    if (i === 0 || i === last) return 0;
    const [d1, d2] = [dirs[i - 1], dirs[i]];
    return Math.atan2(d1!.x * d2!.y - d1!.y * d2!.x, d1!.x * d2!.x + d1!.y * d2!.y);
  });
  const cosHalf = turns.map((turn) => Math.max(1e-6, Math.cos(turn / 2)));
  const sinHalf = turns.map((turn) => Math.abs(Math.sin(turn / 2)));
  const retreats = turns.map((_, i) => (halves[i]! * sinHalf[i]!) / cosHalf[i]!);
  const innerSide = turns.map((turn) => (turn > 0 ? 1 : -1));
  // A segment's length is all the room the inner miters at its two ends
  // have; when both turn the same way they split it in proportion.
  const room = (i: number, j: number, segment: number): number => {
    const shared = j > 0 && j < last && innerSide[j] === innerSide[i] ? retreats[j] : 0;
    const wanted = retreats[i]! + shared!;
    return wanted <= segment ? retreats[i]! : (segment * retreats[i]!) / wanted;
  };

  const left: SideVertex[] = [];
  const right: SideVertex[] = [];
  for (let i = 0; i <= last; i += 1) {
    const p = line[i];
    const half = halves[i];
    const offset = (side: number, dir: Pt, reach: number): SideVertex => ({
      point: { x: p!.x + side * dir.x * reach, y: p!.y + side * dir.y * reach },
      source: i,
    });
    if (i === 0 || i === last) {
      const n = normal(dirs[i === 0 ? 0 : i - 1]!);
      left.push(offset(1, n, half!));
      right.push(offset(-1, n, half!));
      continue;
    }
    const n1 = normal(dirs[i - 1]!);
    const n2 = normal(dirs[i]!);
    const side = innerSide[i];
    const m = { x: n1.x + n2.x, y: n1.y + n2.y };
    const mLen = Math.hypot(m.x, m.y);
    // A full reversal has no bisector; its inner side folds back along the
    // incoming segment.
    const mHat =
      mLen < 1e-9
        ? { x: -side! * dirs[i - 1]!.x, y: -side! * dirs[i - 1]!.y }
        : { x: m.x / mLen, y: m.y / mLen };
    const miter = half! / cosHalf[i]!;
    const limit = Math.min(room(i, i - 1, lengths[i - 1]!), room(i, i + 1, lengths[i]!));
    const innerReach = retreats[i]! <= limit ? miter : limit / Math.max(1e-9, sinHalf[i]!);
    const inner = [offset(side!, mHat, innerReach)];
    const outer =
      miter <= half! * miterLimit
        ? [offset(-side!, mHat, miter)]
        : [offset(-side!, n1, half!), offset(-side!, n2, half!)];
    (side === 1 ? left : right).push(...inner);
    (side === 1 ? right : left).push(...outer);
  }

  const cap = (centre: Pt, dir: Pt, half: number, atStart: boolean): Pt[] => {
    if (half <= 0) return [];
    const n = normal(dir);
    const base = Math.atan2(n.y, n.x);
    const points: Pt[] = [];
    for (let s = 1; s < capSegments; s += 1) {
      const theta = atStart
        ? base + Math.PI - (Math.PI * s) / capSegments
        : base - (Math.PI * s) / capSegments;
      points.push({
        x: centre.x + Math.cos(theta) * half,
        y: centre.y + Math.sin(theta) * half,
      });
    }
    return points;
  };

  const startHalf = halves[0];
  const endHalf = halves[last];
  const outline = untangle(left, line);
  if (opts.roundEnd) {
    outline.push(...cap(line[last]!, dirs[last - 1]!, endHalf!, false));
  }
  const rightBack = untangle(right, line).reverse();
  // A zero-width end collapses both sides onto one point.
  if (endHalf === 0) rightBack.shift();
  outline.push(...rightBack);
  if (startHalf === 0) outline.pop();
  if (opts.roundStart) {
    outline.push(...cap(line[0]!, dirs[0]!, startHalf!, true));
  }
  return outline;
}

export function crossing(a: Pt, b: Pt, c: Pt, d: Pt): Pt | null {
  const orient = (p: Pt, q: Pt, r: Pt) => (q.x - p.x) * (r.y - p.y) - (q.y - p.y) * (r.x - p.x);
  const oc = orient(a, b, c);
  const od = orient(a, b, d);
  if (oc * od >= 0 || orient(c, d, a) * orient(c, d, b) >= 0) return null;
  const t = oc / (oc - od);
  return { x: c.x + (d.x - c.x) * t, y: c.y + (d.y - c.y) * t };
}

export function crossesItself(points: readonly Pt[]): boolean {
  for (let i = 0; i + 1 < points.length; i += 1) {
    for (let j = i + 2; j + 1 < points.length; j += 1) {
      if (crossing(points[i]!, points[i + 1]!, points[j]!, points[j + 1]!)) {
        return true;
      }
    }
  }
  return false;
}

export function untangle(side: readonly SideVertex[], line: readonly Pt[]): Pt[] {
  const vertices = side.slice();
  for (let a = 0; a + 3 < vertices.length; a += 1) {
    for (let b = vertices.length - 2; b >= a + 2; b -= 1) {
      const hit = crossing(
        vertices[a]!.point,
        vertices[a + 1]!.point,
        vertices[b]!.point,
        vertices[b + 1]!.point,
      );
      if (!hit || crossesItself(line.slice(vertices[a]!.source, vertices[b + 1]!.source + 1))) {
        continue;
      }
      vertices.splice(a + 1, b - a, { point: hit, source: vertices[b]!.source });
      break;
    }
  }
  return vertices.map((vertex) => vertex.point);
}

export function crack(
  ab: Artboard,
  points: readonly Pt[],
  rootWidthPx: number,
  tipWidthPx: number,
  opts: { jitter?: number | undefined; seed?: number | undefined } = {},
): { box: Box; frame: Frame; vertices: Pt[] } {
  const random = rng(opts.seed ?? 1);
  const jitter = opts.jitter ?? 0;
  const line = points.map((point, i) => {
    if (jitter === 0 || i === 0 || i === points.length - 1) return { ...point };
    const prev = points[i - 1];
    const next = points[i + 1];
    const dx = next!.x - prev!.x;
    const dy = next!.y - prev!.y;
    const length = Math.hypot(dx, dy) || 1;
    const offset = (random() * 2 - 1) * jitter;
    return {
      x: point.x + (-dy / length) * offset,
      y: point.y + (dx / length) * offset,
    };
  });
  const outline = taperedStroke(line, (t) => rootWidthPx + (tipWidthPx - rootWidthPx) * t, {
    miterLimit: 2,
  });
  return placePolygon(ab, outline);
}

export function wedge(opts: {
  w: number;
  h: number;
  radius?: number | undefined;
  segments?: number | undefined;
}): Pt[] {
  const { w, h } = opts;
  const r = opts.radius ?? 0;
  const corners = [
    { x: 0, y: 0 },
    { x: w, y: 0 },
    { x: 0, y: h },
  ];
  return toVertices(roundCorners(corners, [0, r, r], opts.segments ?? 8), w, h);
}

export function fitToUnit(points: readonly Pt[]): Pt[] {
  const xs = points.map((point) => point.x);
  const ys = points.map((point) => point.y);
  const minX = Math.min(...xs);
  const minY = Math.min(...ys);
  return toVertices(
    points.map((point) => ({ x: point.x - minX, y: point.y - minY })),
    Math.max(...xs) - minX,
    Math.max(...ys) - minY,
  );
}

export function quad(a: Pt, c: Pt, b: Pt, from: number, to: number, steps: number): Pt[] {
  return Array.from({ length: steps }, (_, s) => {
    const t = from + ((to - from) * s) / steps;
    const u = 1 - t;
    return {
      x: u * u * a.x + 2 * u * t * c.x + t * t * b.x,
      y: u * u * a.y + 2 * u * t * c.y + t * t * b.y,
    };
  });
}

export function brush(opts: {
  w: number;
  h: number;
  seed?: number | undefined;
  tear?: number | undefined;
  teeth?: number | undefined;
  wave?: number | undefined;
}): Pt[] {
  const { w, h } = opts;
  const random = rng(opts.seed ?? 7);
  const tear = w * (opts.tear ?? 0.08);
  const teeth = Math.max(2, Math.round(opts.teeth ?? 6));
  const wave = h * (opts.wave ?? 0.04);
  const phaseTop = random() * Math.PI * 2;
  const phaseBottom = random() * Math.PI * 2;
  const edgeSamples = 12;
  const top = (x: number) => wave * (0.5 + 0.5 * Math.sin((x / w) * Math.PI * 3 + phaseTop));
  const bottom = (x: number) =>
    h - wave * (0.5 + 0.5 * Math.sin((x / w) * Math.PI * 2.5 + phaseBottom));

  const end = (side: 'left' | 'right'): Pt[] => {
    const points: Pt[] = [];
    const steps = teeth * 2;
    for (let k = 1; k < steps; k += 1) {
      const t = (k + (random() - 0.5) * 0.6) / steps;
      const bite = k % 2 === 1 ? tear * (0.55 + random() * 0.45) : tear * random() * 0.2;
      const x = side === 'right' ? w - bite : bite;
      const y = top(x) + (bottom(x) - top(x)) * t;
      points.push({ x, y });
    }
    return side === 'right' ? points : points.reverse();
  };

  const outline: Pt[] = [];
  const startX = tear * 0.15;
  const endX = w - tear * 0.15;
  for (let s = 0; s <= edgeSamples; s += 1) {
    const x = startX + ((endX - startX) * s) / edgeSamples;
    outline.push({ x, y: top(x) });
  }
  outline.push(...end('right'));
  for (let s = edgeSamples; s >= 0; s -= 1) {
    const x = startX + ((endX - startX) * s) / edgeSamples;
    outline.push({ x, y: bottom(x) });
  }
  outline.push(...end('left'));
  return fitToUnit(outline);
}

export function dash(opts: { w: number; h: number; head?: 'left' | 'right' | undefined }): Pt[] {
  const { w, h } = opts;
  const radius = Math.min(h / 2, w / 2);
  const centerline: Pt[] = [];
  const steps = 12;
  for (let s = 0; s <= steps; s += 1) {
    centerline.push({ x: ((w - radius) * s) / steps, y: h / 2 });
  }
  const outline = taperedStroke(centerline, (t) => radius * 2 * Math.pow(t, 0.9), {
    roundEnd: true,
    capSegments: 12,
  });
  const vertices = fitToUnit(outline);
  return opts.head === 'left' ? mirrorVertices(vertices) : vertices;
}

export interface RaySpec {
  /** Centre of the dash on the reference artboard. */
  cx: number;
  cy: number;
  /** Length and thickness in reference px. */
  w: number;
  h: number;
  /** Clockwise degrees about the centre. Default 0. */
  angle?: number | undefined;
  /** Which end is round. Default "right". */
  head?: 'left' | 'right' | undefined;
}

export function rays(
  ab: Artboard,
  id: string,
  specs: readonly RaySpec[],
  paint: Paint,
): ShapeElement[] {
  return specs.map((spec, index) =>
    path(
      ab,
      `${id}-${index + 1}`,
      {
        cx: spec.cx,
        cy: spec.cy,
        w: spec.w,
        h: spec.h,
        rotationDeg: spec.angle,
      },
      dash({ w: spec.w, h: spec.h, head: spec.head }),
      paint,
    ),
  );
}

export function mirrorRays(specs: readonly RaySpec[], axisX: number): RaySpec[] {
  return specs.map((spec) => ({
    ...spec,
    cx: axisX * 2 - spec.cx,
    angle: spec.angle ? -spec.angle : 0,
    head: spec.head === 'left' ? 'right' : 'left',
  }));
}

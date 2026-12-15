import { MAX_PATH_VERTICES } from '@linearbits/label-templates';
import type { ShapeElement, ShapeKind } from '../types';

export type PathVertex = { x: number; y: number };

export const SHAPE_KIND_IDS: readonly ShapeKind[] = [
  'rect',
  'ellipse',
  'starburst',
  'ribbon',
  'triangle',
  'path',
  'hexagon',
  'octagon',
  'pentagon',
  'chevron',
  'star',
  'diamond',
  'cross',
  'arrow-right',
  'arrow-left',
  'arrow-up',
  'arrow-down',
  'parallelogram',
  'trapezoid',
  'heart',
  'cloud',
  'speech-bubble',
  'pill',
  'ring',
  'semicircle',
  'callout',
  'kite',
  'rhombus',
  'decagon',
  'heptagon',
];

const unit = (value: number): number => Math.min(1, Math.max(0, value));

/**
 * Finite vertices clamped into the frame, or undefined when fewer than three
 * survive — a "path" shape without an outline draws as a rectangle.
 */
export function sanitizePathVertices(raw: unknown): PathVertex[] | undefined {
  if (!Array.isArray(raw)) return undefined;
  const vertices: PathVertex[] = [];
  for (const entry of raw) {
    if (vertices.length >= MAX_PATH_VERTICES) break;
    if (!entry || typeof entry !== 'object') continue;
    const { x, y } = entry as Record<string, unknown>;
    if (typeof x !== 'number' || typeof y !== 'number') continue;
    if (!Number.isFinite(x) || !Number.isFinite(y)) continue;
    vertices.push({ x: unit(x), y: unit(y) });
  }
  return vertices.length >= 3 ? vertices : undefined;
}

export function hasPathOutline(shape: Pick<ShapeElement, 'vertices'>): boolean {
  return sanitizePathVertices(shape.vertices) !== undefined;
}

/**
 * Repairs the geometry of a loaded shape: unknown kinds become rectangles,
 * vertices are cleaned, and a path left without an outline becomes the
 * rectangle it would draw as anyway. Other element types pass through.
 */
export function sanitizeShapeGeometry<T extends object>(element: T): T {
  const candidate = element as Record<string, unknown>;
  if (candidate.type !== 'shape') return element;
  const { vertices: rawVertices, ...rest } = candidate;
  const vertices = sanitizePathVertices(rawVertices);
  const known = SHAPE_KIND_IDS.includes(candidate.shape as ShapeKind);
  const shape = !known || (candidate.shape === 'path' && !vertices) ? 'rect' : candidate.shape;
  return (vertices ? { ...rest, shape, vertices } : { ...rest, shape }) as T;
}

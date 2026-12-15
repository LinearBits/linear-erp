import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import { MAX_PATH_VERTICES, STOCK_SIZES } from '../dist/index.js';

export const ARABIC = /[؀-ۿ]/;

export const ptToMm = (pt) => (pt * 25.4) / 72;

function lookup(row, path) {
  return path.split('.').reduce((value, key) => value?.[key], row);
}

/** A test title with `%s`/`%d` filled from the row's values and `$a.b` from its fields. */
function title(template, row, index) {
  const args = Array.isArray(row) ? [...row] : [row];
  const filled = template.replace(/%[sdifjo#%]/g, (token) => {
    if (token === '%%') return '%';
    if (token === '%#') return String(index);
    const value = args.shift();
    if (token === '%j' || token === '%o') return JSON.stringify(value);
    return String(value);
  });
  if (!row || typeof row !== 'object' || Array.isArray(row)) return filled;
  return filled.replace(/\$([A-Za-z_]\w*(?:\.\w+)*)/g, (_, path) => String(lookup(row, path)));
}

/** One test per row; an array row is spread into the test's arguments. */
export const itEach = (rows) => (name, fn) =>
  rows.forEach((row, index) =>
    it(title(name, row, index), () => (Array.isArray(row) ? fn(...row) : fn(row))),
  );

export const describeEach = (rows) => (name, fn) =>
  rows.forEach((row, index) =>
    describe(title(name, row, index), () => (Array.isArray(row) ? fn(...row) : fn(row))),
  );

export function above(actual, bound, message) {
  assert.ok(actual > bound, message ?? `expected ${actual} > ${bound}`);
}

export function atLeast(actual, bound, message) {
  assert.ok(actual >= bound, message ?? `expected ${actual} >= ${bound}`);
}

export function below(actual, bound, message) {
  assert.ok(actual < bound, message ?? `expected ${actual} < ${bound}`);
}

export function atMost(actual, bound, message) {
  assert.ok(actual <= bound, message ?? `expected ${actual} <= ${bound}`);
}

/** Equal to `digits` decimal places, as vitest's toBeCloseTo. */
export function closeTo(actual, expected, digits = 2, message) {
  const tolerance = 10 ** -digits / 2;
  assert.ok(
    Math.abs(actual - expected) < tolerance,
    message ?? `expected ${actual} to be within ${tolerance} of ${expected}`,
  );
}

export function includes(collection, item, message) {
  assert.ok(
    collection.includes(item),
    message ?? `expected ${JSON.stringify(collection)} to include ${JSON.stringify(item)}`,
  );
}

export function excludes(collection, item, message) {
  assert.ok(
    !collection.includes(item),
    message ?? `expected ${JSON.stringify(collection)} not to include ${JSON.stringify(item)}`,
  );
}

/**
 * A path outline the PriceTag Studio loader keeps as it is: finite vertices
 * inside the unit square, no more than MAX_PATH_VERTICES, and at least three
 * for a "path" shape (one with fewer would load as a rectangle).
 */
export function assertDurableShape(element, message = element.id) {
  if (element.type !== 'shape' || element.vertices === undefined) return;
  const { vertices } = element;
  assert.ok(Array.isArray(vertices), `${message}: vertices is not an array`);
  atMost(vertices.length, MAX_PATH_VERTICES, `${message}: too many vertices`);
  if (element.shape === 'path') atLeast(vertices.length, 3, `${message}: under three vertices`);
  for (const { x, y } of vertices) {
    assert.ok(Number.isFinite(x) && Number.isFinite(y), `${message}: vertex is not finite`);
    assert.ok(
      x >= 0 && x <= 1 && y >= 0 && y <= 1,
      `${message}: vertex ${x},${y} is off the unit square`,
    );
  }
}

export function byId(elements, id) {
  const element = elements.find((candidate) => candidate.id === id);
  if (!element) throw new Error(`missing ${id}`);
  return element;
}

export function textById(elements, id) {
  const element = byId(elements, id);
  if (element.type !== 'text') throw new Error(`${id} is not text`);
  return element;
}

/** Width and height of a catalog stock by size id. */
export function sizeOf(id) {
  const size = STOCK_SIZES[id];
  if (!size) throw new Error(`Unknown size ${id}`);
  return { widthMm: size.widthMm, heightMm: size.heightMm };
}

export const centreX = (element) => element.frame.xMm + element.frame.wMm / 2;
export const centreY = (element) => element.frame.yMm + element.frame.hMm / 2;

export function segmentsCross(a, b, c, d) {
  const orient = (p, q, r) => (q.x - p.x) * (r.y - p.y) - (q.y - p.y) * (r.x - p.x);
  const o1 = orient(a, b, c);
  const o2 = orient(a, b, d);
  const o3 = orient(c, d, a);
  const o4 = orient(c, d, b);
  return o1 * o2 < 0 && o3 * o4 < 0;
}

export function isSimplePolygon(points) {
  const n = points.length;
  for (let i = 0; i < n; i += 1) {
    for (let j = i + 1; j < n; j += 1) {
      if (Math.abs(i - j) <= 1 || (i === 0 && j === n - 1)) continue;
      if (segmentsCross(points[i], points[(i + 1) % n], points[j], points[(j + 1) % n])) {
        return false;
      }
    }
  }
  return true;
}

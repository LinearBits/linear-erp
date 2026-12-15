import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { MAX_PATH_VERTICES } from '../dist/index.js';
import {
  arText,
  artboard,
  backdrop,
  brush,
  clampFrame,
  crack,
  dash,
  gradient,
  isArabicCopy,
  latinText,
  mirrorRays,
  palette,
  path,
  photo,
  placePolygon,
  polygon,
  rays,
  rng,
  roundCorners,
  shape,
  sticker3d,
  taperedStroke,
  theme,
  wedge,
} from '../dist/promo/kit.js';
import {
  above,
  assertDurableShape,
  atLeast,
  atMost,
  below,
  closeTo,
  isSimplePolygon,
  itEach,
} from './helpers.mjs';

const ARTBOARDS = [
  { widthMm: 210, heightMm: 210 },
  { widthMm: 90, heightMm: 160 },
  { widthMm: 320, heightMm: 90 },
  { widthMm: 80, heightMm: 400 },
];

function expectInside(frame, size) {
  atLeast(frame.xMm, 0);
  atLeast(frame.yMm, 0);
  atMost(frame.xMm + frame.wMm, size.widthMm);
  atMost(frame.yMm + frame.hMm, size.heightMm);
}

function expectUnit(vertices) {
  atLeast(vertices.length, 3);
  for (const vertex of vertices) {
    assert.equal(Number.isFinite(vertex.x) && Number.isFinite(vertex.y), true);
    atLeast(vertex.x, 0);
    atMost(vertex.x, 1);
    atLeast(vertex.y, 0);
    atMost(vertex.y, 1);
  }
}

function bounds(points) {
  const xs = points.map((point) => point.x);
  const ys = points.map((point) => point.y);
  return {
    minX: Math.min(...xs),
    maxX: Math.max(...xs),
    minY: Math.min(...ys),
    maxY: Math.max(...ys),
  };
}

function sortedKey(points) {
  return points.map((point) => `${point.x.toFixed(6)},${point.y.toFixed(6)}`).sort();
}

function distanceToSegment(point, a, b) {
  const dx = b.x - a.x;
  const dy = b.y - a.y;
  const lengthSq = dx * dx + dy * dy;
  const t =
    lengthSq === 0
      ? 0
      : Math.max(0, Math.min(1, ((point.x - a.x) * dx + (point.y - a.y) * dy) / lengthSq));
  return Math.hypot(point.x - (a.x + t * dx), point.y - (a.y + t * dy));
}

function distanceToPolyline(point, line) {
  let best = Number.POSITIVE_INFINITY;
  for (let i = 1; i < line.length; i += 1) {
    best = Math.min(best, distanceToSegment(point, line[i - 1], line[i]));
  }
  return best;
}

/** Distance between the nearest outline edges on either side of `at`. */
function widthAcross(outline, at, normal) {
  let ahead = Number.POSITIVE_INFINITY;
  let behind = Number.POSITIVE_INFINITY;
  for (let i = 0; i < outline.length; i += 1) {
    const a = outline[i];
    const b = outline[(i + 1) % outline.length];
    const edge = { x: b.x - a.x, y: b.y - a.y };
    const denom = normal.x * edge.y - normal.y * edge.x;
    if (Math.abs(denom) < 1e-12) continue;
    const w = { x: a.x - at.x, y: a.y - at.y };
    const along = (w.x * normal.y - w.y * normal.x) / denom;
    if (along < -1e-9 || along > 1 + 1e-9) continue;
    const s = (w.x * edge.y - w.y * edge.x) / denom;
    if (s >= 0) ahead = Math.min(ahead, s);
    else behind = Math.min(behind, -s);
  }
  return ahead + behind;
}

/** Outline width through centreline point i over the width asked for there. */
function widthRatio(line, widthAt, outline, i) {
  const lengths = line
    .slice(1)
    .map((point, k) => Math.hypot(point.x - line[k].x, point.y - line[k].y));
  const sum = (values) => values.reduce((a, b) => a + b, 0);
  const unit = (k) => ({
    x: (line[k + 1].x - line[k].x) / lengths[k],
    y: (line[k + 1].y - line[k].y) / lengths[k],
  });
  const [d1, d2] = [unit(i - 1), unit(i)];
  const bisector = { x: -(d1.y + d2.y), y: d1.x + d2.x };
  const length = Math.hypot(bisector.x, bisector.y);
  const across = widthAcross(outline, line[i], {
    x: bisector.x / length,
    y: bisector.y / length,
  });
  // A mitred join sits half the width / cos(turn / 2) out along the bisector.
  return (across * (length / 2)) / widthAt(sum(lengths.slice(0, i)) / sum(lengths));
}

describe('artboard', () => {
  it('scales x and y independently and type by the smaller ratio', () => {
    const ab = artboard({ widthMm: 300, heightMm: 100 }, 1600, 533.33);
    closeTo(ab.sx, 300 / 1600, 12);
    closeTo(ab.sy, 100 / 533.33, 12);
    assert.equal(ab.px, Math.min(ab.sx, ab.sy));
    closeTo(ab.mm(100), 100 * ab.px, 12);
    closeTo(ab.fontPt(165), 165 * ab.px * 2.835, 12);

    const frame = ab.frame(30, 55, 1540, 250, -1.5);
    closeTo(frame.xMm, 30 * ab.sx, 12);
    closeTo(frame.yMm, 55 * ab.sy, 12);
    closeTo(frame.wMm, 1540 * ab.sx, 12);
    closeTo(frame.hMm, 250 * ab.sy, 12);
    assert.equal(frame.rotationDeg, -1.5);
    assert.equal(ab.frame(0, 0, 10, 10).rotationDeg, undefined);
  });

  itEach(ARTBOARDS)('keeps edge-to-edge boxes inside a $widthMm x $heightMm label', (size) => {
    const ab = artboard(size, 1160, 1450);
    for (const box of [
      [578, 0, 582, 1450],
      [0, 1315, 395, 110],
      [110, 330, 1030, 620],
      [1159.999, 1449.999, 0.001, 0.001],
    ]) {
      expectInside(ab.frame(box[0], box[1], box[2], box[3]), size);
    }
  });

  it('clips boxes that stick out of the artboard instead of moving them', () => {
    const size = { widthMm: 100, heightMm: 50 };
    const ab = artboard(size, 1000, 500);
    const frame = ab.frame(-100, 450, 300, 200);
    assert.deepEqual(frame, { xMm: 0, yMm: 45, wMm: 20, hMm: 5 });
    assert.deepEqual(ab.place({ xMm: 90, yMm: -5, wMm: 20, hMm: 20 }), {
      xMm: 90,
      yMm: 0,
      wMm: 10,
      hMm: 15,
    });
    assert.equal(clampFrame({ xMm: Number.NaN, yMm: 0, wMm: 10, hMm: 10 }, size).xMm, 0);
  });
});

describe('element factories', () => {
  const ab = artboard({ widthMm: 216, heightMm: 270 }, 1160, 1450);

  it('sets Arabic copy in Cairo, right to left', () => {
    const element = arText(ab, 'copy', [190, 408, 780, 118], 'أقل من سعر', {
      fontPx: 110,
      color: '#8e0d12',
      fauxBlack: true,
    });
    assert.equal(element.name, 'copy');
    assert.partialDeepStrictEqual(element.style, {
      fontToken: 'cairo',
      rtl: true,
      align: 'right',
      valign: 'middle',
      weight: 700,
      lineHeight: 1,
      autoFit: true,
      color: '#8e0d12',
    });
    closeTo(element.style.sizePt, ab.fontPt(110), 12);
    assert.equal(element.style.stroke?.color, '#8e0d12');
    closeTo(element.style.stroke?.widthMm, ab.mm(110 * 0.025), 12);
  });

  it('sets Latin copy left to right, centred, in the named face', () => {
    const element = latinText(ab, 'pct', [150, 1040, 420, 190], '{pctOff}%', {
      font: 'archivo',
      fontPx: 180,
      color: '#111111',
      fauxBlack: 0.04,
      shadow: { dy: 4, color: '#d9a800' },
    });
    assert.partialDeepStrictEqual(element.style, {
      fontToken: 'archivo',
      rtl: false,
      align: 'center',
    });
    closeTo(element.style.stroke?.widthMm, ab.mm(7.2), 12);
    assert.deepEqual(element.style.shadow, {
      dxMm: 0,
      dyMm: ab.mm(4),
      blurMm: 0,
      color: '#d9a800',
    });
  });

  it('builds 3D sticker lettering with an edge and a hard shadow', () => {
    const arabic = sticker3d(ab, 'store', [120, 35, 920, 210], 'عطارة النور', {
      fontPx: 200,
      color: '#ffe38a',
      edge: '#c8921a',
      depth: '#7a4300',
    });
    assert.partialDeepStrictEqual(arabic.style, {
      fontToken: 'cairo',
      rtl: true,
      align: 'center',
    });
    assert.deepEqual(arabic.style.stroke, {
      color: '#c8921a',
      widthMm: ab.mm(14),
    });
    assert.deepEqual(arabic.style.shadow, {
      dxMm: 0,
      dyMm: ab.mm(14),
      blurMm: 0,
      color: '#7a4300',
    });

    const latin = sticker3d(ab, 'num', [0, 0, 400, 200], '25', {
      fontPx: 300,
      color: '#ffffff',
      edge: '#ff3131',
      depth: '#990000',
      edgePx: 16,
      depthPx: 0,
      font: 'oswald',
    });
    assert.partialDeepStrictEqual(latin.style, { fontToken: 'oswald', rtl: false });
    closeTo(latin.style.stroke?.widthMm, ab.mm(16), 12);
  });

  it('paints shapes and paths in reference px', () => {
    const plaque = shape(ab, 'plaque', 'rect', [80, 1185, 1000, 150], {
      gradient: gradient('#f7d774', '#c8921a'),
      radiusPx: 26,
      stroke: { color: '#f2c14e', px: 2 },
      shadow: { dy: 6, color: '#00000055' },
      opacity: 0.8,
    });
    assert.partialDeepStrictEqual(plaque, {
      shape: 'rect',
      fill: '#f7d774',
      gradient: { from: '#f7d774', to: '#c8921a', angleDeg: 90 },
      stroke: { color: '#f2c14e', dash: 'solid' },
      opacity: 0.8,
    });
    closeTo(plaque.radiusMm, ab.mm(26), 12);
    assert.equal(shape(ab, 'ring', 'ellipse', [0, 0, 10, 10], {}).fill, 'transparent');

    const custom = path(
      ab,
      'wedge',
      [0, 0, 790, 456],
      [
        { x: 0, y: 0 },
        { x: 1.4, y: -0.2 },
        { x: Number.NaN, y: 1 },
      ],
      { fill: '#ff3131' },
    );
    assert.equal(custom.shape, 'path');
    assert.deepEqual(custom.vertices, [
      { x: 0, y: 0 },
      { x: 1, y: 0 },
      { x: 0, y: 1 },
    ]);
  });

  it('leaves an empty, named photo slot', () => {
    assert.partialDeepStrictEqual(photo(ab, 'product-photo', [50, 540, 1060, 620]), {
      type: 'image',
      name: 'صورة المنتج',
      src: '',
      fit: 'contain',
      radiusMm: 0,
    });
  });

  itEach(ARTBOARDS)('keeps every factory inside a $widthMm x $heightMm label', (size) => {
    const board = artboard(size, 810, 1440);
    const outside = [-60, 1300, 1000, 400, 12];
    const elements = [
      arText(board, 'a', outside, 'خصم', { fontPx: 300, color: '#fff' }),
      latinText(board, 'b', outside, '40%', {
        font: 'cairo',
        fontPx: 300,
        color: '#fff',
      }),
      sticker3d(board, 'c', outside, 'خصم', {
        fontPx: 300,
        color: '#fff',
        edge: '#000',
        depth: '#000',
      }),
      shape(board, 'd', 'ellipse', outside, { fill: '#fff' }),
      path(board, 'e', outside, dash({ w: 300, h: 90 }), { fill: '#fff' }),
      photo(board, 'f', outside),
      polygon(
        board,
        'g',
        [
          { x: -20, y: 10 },
          { x: 900, y: 50 },
          { x: 400, y: 1500 },
        ],
        { fill: '#fff' },
      ),
      path(
        board,
        'h',
        crack(
          board,
          [
            { x: -50, y: 700 },
            { x: 400, y: 720 },
            { x: 900, y: 1500 },
          ],
          5,
          1,
        ).frame,
        crack(
          board,
          [
            { x: -50, y: 700 },
            { x: 400, y: 720 },
            { x: 900, y: 1500 },
          ],
          5,
          1,
        ).vertices,
        { fill: '#000' },
      ),
      ...rays(
        board,
        'ray',
        [
          { cx: 20, cy: 20, w: 100, h: 20, angle: 35 },
          ...mirrorRays([{ cx: 20, cy: 20, w: 100, h: 20, angle: 35 }], 405),
        ],
        { fill: '#ffd36b' },
      ),
    ];
    for (const element of elements) {
      expectInside(element.frame, size);
      assertDurableShape(element);
    }
  });

  it('recognises Arabic copy and tokens', () => {
    assert.equal(isArabicCopy('على {nameAr}'), true);
    assert.equal(isArabicCopy('{nameAr}'), true);
    assert.equal(isArabicCopy('{pctOff}%'), false);
    assert.equal(isArabicCopy('SALE 50%'), false);
  });
});

describe('themes and palettes', () => {
  it('builds a theme and falls back to the first palette entry', () => {
    const red = theme('red', 'أحمر', {
      accent: '#ffd36b',
      accentInk: '#d40500',
      ink: '#ffffff',
      muted: '#ffd36b',
      paper: '#ec1b0f',
    });
    assert.deepEqual(red, {
      id: 'red',
      name: 'أحمر',
      accent: '#ffd36b',
      accentInk: '#d40500',
      ink: '#ffffff',
      muted: '#ffd36b',
      paper: '#ec1b0f',
    });
    const colours = palette({
      red: { text: '#fff' },
      white: { text: '#d80000' },
    });
    assert.equal(colours(red).text, '#fff');
    assert.equal(colours({ ...red, id: 'white' }).text, '#d80000');
    assert.equal(colours({ ...red, id: 'unknown' }).text, '#fff');
  });

  it('paints a flat or gradient backdrop', () => {
    assert.deepEqual(backdrop('#7ed957'), { fill: '#7ed957' });
    assert.deepEqual(backdrop(gradient('#e3170f', '#bd0909')), {
      fill: '#e3170f',
      gradient: { from: '#e3170f', to: '#bd0909', angleDeg: 90 },
    });
  });
});

describe('geometry', () => {
  it('draws a deterministic random stream', () => {
    const a = rng(42);
    const b = rng(42);
    const values = Array.from({ length: 5 }, () => a());
    assert.deepEqual(
      Array.from({ length: 5 }, () => b()),
      values,
    );
    assert.equal(
      values.every((value) => value >= 0 && value < 1),
      true,
    );
    assert.notEqual(rng(43)(), values[0]);
  });

  it('makes a right-angle wedge and rounds only its acute corners', () => {
    assert.deepEqual(wedge({ w: 790, h: 456 }), [
      { x: 0, y: 0 },
      { x: 1, y: 0 },
      { x: 0, y: 1 },
    ]);
    const rounded = wedge({ w: 790, h: 456, radius: 22 });
    expectUnit(rounded);
    assert.deepEqual(rounded[0], { x: 0, y: 0 });
    assert.equal(rounded.length, 1 + 9 * 2);
    const box = bounds(rounded);
    below(box.maxX, 1);
    // A 22 px arc on the 30 degree corner sets the tip back about 8%.
    above(box.maxX, 0.9);
    below(box.maxY, 1);
    above(box.maxY, 0.9);
  });

  it('rounds a square corner onto a quarter circle', () => {
    const square = roundCorners(
      [
        { x: 0, y: 0 },
        { x: 100, y: 0 },
        { x: 100, y: 100 },
        { x: 0, y: 100 },
      ],
      [0, 20, 0, 0],
      4,
    );
    const arc = square.slice(1, 6);
    for (const point of arc) {
      closeTo(Math.hypot(point.x - 80, point.y - 20), 20, 9);
    }
    assert.deepEqual(arc[0], { x: 80, y: 0 });
    closeTo(arc[4].x, 100, 9);
    closeTo(arc[4].y, 20, 9);
  });

  it('tapers a stroke from its root width to its tip width', () => {
    const outline = taperedStroke(
      [
        { x: 0, y: 0 },
        { x: 50, y: 0 },
        { x: 100, y: 0 },
      ],
      (t) => 10 + (2 - 10) * t,
    );
    assert.deepEqual(outline, [
      { x: 0, y: 5 },
      { x: 50, y: 3 },
      { x: 100, y: 1 },
      { x: 100, y: -1 },
      { x: 50, y: -3 },
      { x: 0, y: -5 },
    ]);
  });

  it('keeps sharp turns free of miter spikes', () => {
    const line = [
      { x: 0, y: 0 },
      { x: 100, y: 0 },
      { x: 10, y: 24 },
      { x: 110, y: 40 },
    ];
    const outline = taperedStroke(line, () => 12);
    for (const point of outline) {
      atMost(distanceToPolyline(point, line), 12 + 1e-9);
    }
  });

  it('outlines a zigzag crack as a simple polygon', () => {
    const zigzag = [
      { x: 0, y: 0 },
      { x: 40, y: 30 },
      { x: 80, y: 0 },
      { x: 120, y: 30 },
      { x: 160, y: 0 },
    ];
    assert.equal(isSimplePolygon(taperedStroke(zigzag, (t) => 6 - 5 * t)), true);
  });

  it('keeps densely sampled straight and curving strokes at full width', () => {
    const sweep = Array.from({ length: 33 }, (_, s) => {
      const theta = ((150 - (60 * s) / 32) * Math.PI) / 180;
      return {
        x: ((Math.cos(theta) - Math.cos((5 * Math.PI) / 6)) / 0.866) * 287,
        y: ((Math.sin(theta) - 0.5) / 0.5) * 77,
      };
    });
    const cases = [
      {
        name: 'leaf, 2 px steps up to 40 px wide',
        line: Array.from({ length: 101 }, (_, i) => ({ x: i * 2, y: 0 })),
        widthAt: (t) => 40 * Math.sin(Math.PI * t),
      },
      {
        name: 'arc of radius 100, 30 px wide',
        line: Array.from({ length: 61 }, (_, i) => ({
          x: 100 * Math.cos((i / 60) * Math.PI * 0.9),
          y: 100 * Math.sin((i / 60) * Math.PI * 0.9),
        })),
        widthAt: () => 30,
      },
      {
        name: 'sweep with a round start',
        line: sweep,
        widthAt: (t) => 27 * Math.pow(1 - t, 0.9),
        opts: { roundStart: true },
      },
    ];
    for (const { name, line, widthAt, opts } of cases) {
      const outline = taperedStroke(line, widthAt, opts);
      assert.equal(isSimplePolygon(outline), true, name);
      for (let i = 1; i < line.length - 1; i += 1) {
        closeTo(widthRatio(line, widthAt, outline, i), 1, 6, `${name} @${i}`);
      }
    }
  });

  it('draws every dash as a full teardrop with no notch in its head', () => {
    for (const [w, h] of [
      [80, 20],
      [60, 30],
      [24, 24],
      [56, 14],
      [200, 24],
    ]) {
      const outline = dash({ w: w, h: h }).map((v) => ({ x: v.x * w, y: v.y * h }));
      assert.equal(isSimplePolygon(outline), true);
      const radius = Math.min(w, h) / 2;
      for (let s = 1; s < 12; s += 1) {
        const across = widthAcross(
          outline,
          { x: ((w - radius) * s) / 12, y: h / 2 },
          { x: 0, y: 1 },
        );
        closeTo(across, 2 * radius * Math.pow(s / 12, 0.9), 6, `${w}x${h} @${s}`);
      }
    }
  });

  it('keeps crack hairpins simple, spike-free and full width along runs', () => {
    const ab = artboard({ widthMm: 210, heightMm: 210 }, 1000, 1000);
    const corners = [
      { x: 620, y: 640 },
      { x: 960, y: 660 },
      { x: 640, y: 720 },
      { x: 960, y: 800 },
      { x: 700, y: 820 },
      { x: 720, y: 980 },
    ];
    const steps = 8;
    const dense = corners.flatMap((corner, i) =>
      i === 0
        ? [corner]
        : Array.from({ length: steps }, (_, k) => ({
            x: corners[i - 1].x + ((corner.x - corners[i - 1].x) * (k + 1)) / steps,
            y: corners[i - 1].y + ((corner.y - corners[i - 1].y) * (k + 1)) / steps,
          })),
    );
    const outlineOf = (placed) => {
      const [x, y, w, h] = placed.box;
      return placed.vertices.map((v) => ({ x: x + v.x * w, y: y + v.y * h }));
    };
    for (const line of [corners, dense]) {
      const outline = outlineOf(crack(ab, line, 24, 2));
      assert.equal(isSimplePolygon(outline), true);
      for (const point of outline) {
        atMost(distanceToPolyline(point, line), 24 + 1e-9);
      }
    }
    const outline = outlineOf(crack(ab, dense, 24, 2));
    for (let run = 0; run < corners.length - 1; run += 1) {
      const middle = run * steps + steps / 2;
      closeTo(
        widthRatio(dense, (t) => 24 - 22 * t, outline, middle),
        1,
        6,
        `run ${run}`,
      );
    }
    for (let seed = 1; seed <= 6; seed += 1) {
      const jittered = crack(ab, dense, 24, 2, { jitter: 6, seed });
      assert.equal(isSimplePolygon(outlineOf(jittered)), true, `seed ${seed}`);
    }
  });

  it('cuts the fold out of a densely sampled hairpin', () => {
    const hairpin = [];
    for (let i = 0; i <= 20; i += 1) hairpin.push({ x: i * 5, y: 0 });
    for (let i = 1; i <= 20; i += 1) {
      hairpin.push({ x: 100 - i * 4.9, y: i * 0.98 });
    }
    for (const widthAt of [() => 16, (t) => 20 - 18 * t]) {
      const outline = taperedStroke(hairpin, widthAt);
      assert.equal(isSimplePolygon(outline), true);
      for (const point of outline) {
        atMost(distanceToPolyline(point, hairpin), widthAt(0) + 1e-9);
      }
      // Clear of the turn, both runs keep their width.
      for (const i of [1, 2, 3, 38, 39]) {
        closeTo(widthRatio(hairpin, widthAt, outline, i), 1, 6, `@${i}`);
      }
    }
  });

  it('places a tapered crack deterministically inside the artboard', () => {
    const size = { widthMm: 90, heightMm: 160 };
    const ab = artboard(size, 1440, 1440);
    const points = [
      { x: 690, y: 835 },
      { x: 640, y: 760 },
      { x: 600, y: 700 },
      { x: 20, y: 220 },
      { x: -40, y: 200 },
    ];
    const first = crack(ab, points, 5, 1, { jitter: 6, seed: 3 });
    assert.deepEqual(crack(ab, points, 5, 1, { jitter: 6, seed: 3 }), first);
    assert.notDeepEqual(crack(ab, points, 5, 1, { jitter: 6, seed: 4 }), first);
    expectUnit(first.vertices);
    expectInside(first.frame, size);
    assert.equal(first.box[0], 0);
    const [x, y, w, h] = first.box;
    atMost(x + w, 1440);
    atMost(y + h, 1440);
    above(w, 600);
  });

  it('describes an absolute polygon as a box and vertices', () => {
    const ab = artboard({ widthMm: 100, heightMm: 100 }, 280, 1400);
    const placed = placePolygon(ab, [
      { x: 130, y: 890 },
      { x: 150, y: 900 },
      { x: 130, y: 910 },
      { x: 110, y: 900 },
    ]);
    assert.deepEqual(placed.box, [110, 890, 40, 20]);
    assert.deepEqual(placed.vertices, [
      { x: 0.5, y: 0 },
      { x: 1, y: 0.5 },
      { x: 0.5, y: 1 },
      { x: 0, y: 0.5 },
    ]);
  });

  it('tears a brush banner with ragged ends and wavy edges', () => {
    const vertices = brush({ w: 900, h: 140, seed: 11 });
    expectUnit(vertices);
    assert.deepEqual(bounds(vertices), { minX: 0, maxX: 1, minY: 0, maxY: 1 });
    assert.deepEqual(brush({ w: 900, h: 140, seed: 11 }), vertices);
    assert.notDeepEqual(brush({ w: 900, h: 140, seed: 12 }), vertices);
    const ragged = (side) =>
      vertices.filter((vertex) => side(vertex) && vertex.y > 0.15 && vertex.y < 0.85);
    const leftEnd = ragged((vertex) => vertex.x < 0.1);
    const rightEnd = ragged((vertex) => vertex.x > 0.9);
    atLeast(leftEnd.length, 6);
    atLeast(rightEnd.length, 6);
    const spread = (points) =>
      Math.max(...points.map((p) => p.x)) - Math.min(...points.map((p) => p.x));
    above(spread(leftEnd), 0.03);
    above(spread(rightEnd), 0.03);
    const topEdge = vertices.filter((vertex) => vertex.y < 0.2 && vertex.x > 0.1 && vertex.x < 0.9);
    const ys = topEdge.map((vertex) => vertex.y);
    above(Math.max(...ys) - Math.min(...ys), 0.005);
  });

  it('shapes a dash as a teardrop with a round head', () => {
    const vertices = dash({ w: 80, h: 20 });
    expectUnit(vertices);
    const tip = vertices.reduce((best, v) => (v.x < best.x ? v : best));
    assert.equal(tip.x, 0);
    closeTo(tip.y, 0.5, 9);
    const nearTip = vertices.filter((v) => v.x > 0 && v.x < 0.3);
    const nearHead = vertices.filter((v) => v.x > 0.7);
    const span = (points) =>
      Math.max(...points.map((p) => p.y)) - Math.min(...points.map((p) => p.y));
    above(span(nearHead), span(nearTip) * 2);
    assert.deepEqual(
      sortedKey(dash({ w: 80, h: 20, head: 'left' })),
      sortedKey(vertices.map((v) => ({ x: 1 - v.x, y: v.y }))),
    );
  });

  it('fans rays and mirrors them across an axis', () => {
    const ab = artboard({ widthMm: 180, heightMm: 320 }, 810, 1440);
    const left = [
      { cx: 60, cy: 262, w: 80, h: 20, angle: 35 },
      { cx: 55, cy: 318, w: 80, h: 20 },
    ];
    const right = mirrorRays(left, 405);
    assert.deepEqual(right, [
      { cx: 750, cy: 262, w: 80, h: 20, angle: -35, head: 'left' },
      { cx: 755, cy: 318, w: 80, h: 20, angle: 0, head: 'left' },
    ]);
    const elements = rays(ab, 'splash', [...left, ...right], {
      fill: '#ffd36b',
    });
    assert.deepEqual(
      elements.map((element) => element.id),
      ['splash-1', 'splash-2', 'splash-3', 'splash-4'],
    );
    assert.equal(elements[0].frame.rotationDeg, 35);
    assert.equal(elements[1].frame.rotationDeg, undefined);
    closeTo(elements[0].frame.xMm, 20 * ab.sx, 12);
    assert.deepEqual(
      sortedKey(elements[3].vertices ?? []),
      sortedKey(dash({ w: 80, h: 20, head: 'left' })),
    );
  });
});

describe('edges, pins and limits', () => {
  const ab = artboard({ widthMm: 100, heightMm: 100 }, 1000, 1000);
  const triangle = [
    { x: 0, y: 0 },
    { x: 1, y: 0 },
    { x: 0, y: 1 },
  ];

  it('cuts a path at the label edge instead of squashing its outline', () => {
    const element = path(ab, 'tri', [900, 0, 200, 100], triangle, {
      fill: '#000',
    });
    assert.deepEqual(element.frame, { xMm: 90, yMm: 0, wMm: 10, hMm: 10 });
    const expected = [
      [0, 0],
      [1, 0],
      [1, 0.5],
      [0, 1],
    ];
    assert.equal(element.vertices.length, expected.length);
    expected.forEach(([x, y], i) => {
      closeTo(element.vertices?.[i].x, x, 9);
      closeTo(element.vertices?.[i].y, y, 9);
    });
  });

  it('draws nothing, not a rectangle, for a path pushed off the label', () => {
    const element = path(ab, 'gone', [1200, 0, 100, 100], triangle, {
      fill: '#000',
    });
    assert.equal(element.frame.wMm, 0);
    assertDurableShape(element);
    assert.deepEqual(element.vertices, [
      { x: 0, y: 0 },
      { x: 0, y: 0 },
      { x: 0, y: 0 },
    ]);
  });

  it('cuts an absolute polygon at the artboard edge', () => {
    const placed = placePolygon(ab, [
      { x: 800, y: 0 },
      { x: 1200, y: 0 },
      { x: 800, y: 400 },
    ]);
    assert.deepEqual(placed.box, [800, 0, 200, 400]);
    assert.deepEqual(placed.vertices, [
      { x: 0, y: 0 },
      { x: 1, y: 0 },
      { x: 1, y: 0.5 },
      { x: 0, y: 1 },
    ]);
  });

  it('pins ornaments so they keep their proportions on a stretched label', () => {
    const wide = artboard({ widthMm: 320, heightMm: 90 }, 1000, 1000);
    const frame = wide.place({
      cx: 500,
      cy: 500,
      w: 130,
      h: 30,
      rotationDeg: 30,
    });
    closeTo(frame.wMm / frame.hMm, 130 / 30, 9);
    closeTo(frame.xMm + frame.wMm / 2, 160, 9);
    closeTo(frame.yMm + frame.hMm / 2, 45, 9);
    assert.equal(frame.rotationDeg, 30);

    const [ray] = rays(wide, 'ray', [{ cx: 90, cy: 500, w: 130, h: 30, angle: 30 }], {
      fill: '#000',
    });
    closeTo(ray.frame.wMm, 130 * wide.px, 9);
    closeTo(ray.frame.hMm, 30 * wide.px, 9);
    closeTo(ray.frame.xMm + ray.frame.wMm / 2, 90 * wide.sx, 9);
  });

  it('thins outlines to the vertex limit a saved project keeps', () => {
    const dense = Array.from({ length: 2000 }, (_, i) => {
      const angle = (i / 2000) * Math.PI * 2;
      return { x: 0.5 + 0.5 * Math.cos(angle), y: 0.5 + 0.5 * Math.sin(angle) };
    });
    const element = path(ab, 'dense', [100, 100, 200, 200], dense, {
      fill: '#000',
    });
    assert.equal(element.vertices.length, MAX_PATH_VERTICES);
    assert.deepEqual(element.vertices?.[0], dense[0]);
    assertDurableShape(element);
  });

  it('sets Archivo Black at its only weight unless told otherwise', () => {
    const type = { fontPx: 50, color: '#fff' };
    const box = [0, 0, 400, 100];
    assert.equal(latinText(ab, 'a', box, 'SALE', { ...type, font: 'archivo' }).style.weight, 400);
    assert.equal(latinText(ab, 'b', box, 'SALE', { ...type, font: 'oswald' }).style.weight, 700);
    assert.equal(
      latinText(ab, 'c', box, 'SALE', { ...type, font: 'archivo', weight: 700 }).style.weight,
      700,
    );
  });
});

import { describe, expect, it } from 'vitest';
import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { jsPDF } from 'jspdf';
import type { ResolvedLabel, ResolvedPrimitive, ResolvedRectPrimitive } from '../types';
import { LabelCanvas } from '../components/label/LabelCanvas';
import { drawLabel } from './pdfExport';
import { labelToSvg } from './svgExport';

const TINY_PNG =
  'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=';

const hard = { dxMm: 2, dyMm: 1.5, blurMm: 0, color: '#000000' };
const frame = { xMm: 10, yMm: 8, wMm: 20, hMm: 12 };

const rect = (patch: Partial<ResolvedRectPrimitive> = {}) =>
  ({
    kind: 'rect',
    elementId: 'box',
    frame,
    fill: '#e11d48',
    radiusMm: 0,
    opacity: 0.5,
    shadow: hard,
    ...patch,
  }) as ResolvedRectPrimitive;

const square = (patch: Partial<ResolvedPrimitive> = {}) =>
  ({
    kind: 'polygon',
    elementId: 'box',
    frame,
    points: [
      { xMm: 10, yMm: 8 },
      { xMm: 30, yMm: 8 },
      { xMm: 30, yMm: 20 },
      { xMm: 10, yMm: 20 },
    ],
    fill: '#e11d48',
    opacity: 0.5,
    shadow: hard,
    ...patch,
  }) as ResolvedPrimitive;

const ellipse = (patch: Partial<ResolvedPrimitive> = {}) =>
  ({
    kind: 'ellipse',
    elementId: 'box',
    frame,
    fill: '#e11d48',
    opacity: 0.5,
    shadow: hard,
    ...patch,
  }) as ResolvedPrimitive;

function label(primitive: ResolvedPrimitive): ResolvedLabel {
  return {
    widthMm: 60,
    heightMm: 40,
    background: { fill: '#ffffff' },
    primitives: [primitive],
    warnings: [],
  };
}

describe('faded shapes on the canvas', () => {
  const svgTag = (primitive: ResolvedPrimitive) => {
    const markup = renderToStaticMarkup(createElement(LabelCanvas, { resolved: label(primitive) }));
    return {
      wrapper: markup.match(/<svg style="([^"]*)"/)?.[1] ?? '',
      shape: markup.match(/<(rect|ellipse|path) [^>]*>/)?.[0] ?? '',
    };
  };

  it.each([
    ['rect', rect()],
    ['ellipse', ellipse()],
    ['path', square()],
  ])('fades a shadowed %s as one group', (_, primitive) => {
    const { wrapper, shape } = svgTag(primitive);
    expect(wrapper).toContain('filter:drop-shadow(');
    expect(wrapper).toContain('opacity:0.5');
    expect(shape).not.toContain('opacity');
  });
});

describe('faded shapes in SVG', () => {
  it.each([
    ['rect', rect()],
    ['ellipse', ellipse()],
    ['polygon', square()],
  ])('wraps a shadowed %s in its group opacity', (tag, primitive) => {
    const svg = labelToSvg(label(primitive));
    expect(svg).toMatch(
      new RegExp(
        `<g opacity="0.5"><defs>.*</defs><${tag} [^>]*filter="url\\(#shape-shadow-box\\)"/></g>`,
      ),
    );
    expect(svg).not.toMatch(new RegExp(`<${tag} [^>]*opacity`));
  });
});

function pdfOps(primitive: ResolvedPrimitive): string[] {
  const doc = new jsPDF({
    unit: 'mm',
    format: [60, 40],
    orientation: 'landscape',
  });
  drawLabel(doc, label(primitive), 0, 0);
  return (doc.internal as unknown as { pages: string[][] }).pages[1]!;
}

/** The ops of the even-odd clipped shadow pass, from its q to its Q. */
function shadowPass(ops: string[]): string[] {
  const clip = ops.indexOf('W*');
  if (clip < 0) return [];
  const start = ops.lastIndexOf('q', clip);
  return ops.slice(start, ops.indexOf('Q', clip) + 1);
}

const k = 72 / 25.4;

function rectOps(ops: string[]): number[][] {
  return ops
    .filter((op) => op.endsWith(' re'))
    .map((op) =>
      op
        .split(' ')
        .slice(0, 4)
        .map((n) => Number(n) / k),
    );
}

describe('faded shapes in PDF', () => {
  it("hides a faded rect's hard shadow behind its fill", () => {
    const ops = pdfOps(rect());
    const pass = shadowPass(ops);
    expect(pass.at(-3)).toMatch(/ re$/);
    expect(pass.slice(-2)).toEqual(['f', 'Q']);
    const [box, outline, shadow] = rectOps(pass);
    // A box round the shape, then the shape itself, clipped even-odd…
    expect(box![0]).toBeLessThan(frame.xMm - 2);
    expect(box![0]! + box![2]!).toBeGreaterThan(frame.xMm + frame.wMm + 2);
    expect(outline).toEqual([
      expect.closeTo(10, 6),
      expect.closeTo(40 - 8, 6),
      expect.closeTo(20, 6),
      expect.closeTo(-12, 6),
    ]);
    expect(pass.indexOf('W*')).toBe(3);
    expect(pass[4]).toBe('n');
    // …so the offset copy only lands where the shape is not.
    expect(shadow).toEqual([
      expect.closeTo(12, 6),
      expect.closeTo(40 - 9.5, 6),
      expect.closeTo(20, 6),
      expect.closeTo(-12, 6),
    ]);
    // The faded shape is painted after the clip is lifted.
    const after = ops.slice(ops.indexOf('Q', ops.indexOf('W*')) + 1);
    expect(rectOps(after)).toHaveLength(1);
    expect(after).toContain('f');
  });

  it('clips the shadow to the path of a faded ellipse or custom path', () => {
    for (const [primitive, segment] of [
      [ellipse(), / c$/],
      [square(), / l$/],
    ] as const) {
      const pass = shadowPass(pdfOps(primitive));
      const clip = pass.indexOf('W*');
      expect(clip).toBeGreaterThan(0);
      expect(pass.slice(0, clip).some((op) => segment.test(op))).toBe(true);
      expect(pass.slice(clip).some((op) => segment.test(op))).toBe(true);
    }
  });

  it("clips a faded gradient shape's shadow and a rounded rect's too", () => {
    const gradient = { from: '#ff0000', to: '#0000ff', angleDeg: 0 };
    expect(shadowPass(pdfOps(rect({ gradient })))).not.toEqual([]);
    const rounded = shadowPass(pdfOps(rect({ radiusMm: 3 })));
    expect(rounded.slice(0, rounded.indexOf('W*')).some((op) => / c$/.test(op))).toBe(true);
  });

  it('puts a baked blurred shadow under the same clip', () => {
    const pass = shadowPass(
      pdfOps({
        ...rect({ shadow: { ...hard, blurMm: 2 } }),
        shadowImage: {
          src: TINY_PNG,
          frame: { xMm: 5, yMm: 3, wMm: 30, hMm: 22 },
        },
      } as ResolvedPrimitive),
    );
    expect(pass.some((op) => /^\/I\d+ Do$/.test(op))).toBe(true);
    expect(pass.filter((op) => op === 'f')).toEqual([]);
  });

  it("leaves an opaque shape's shadow unclipped, as its fill covers it", () => {
    expect(pdfOps(rect({ opacity: 1 }))).not.toContain('W*');
  });

  it("leaves an outline-only shape's shadow unclipped", () => {
    const ops = pdfOps(
      rect({
        fill: undefined,
        stroke: { color: '#111418', widthMm: 1, dash: 'solid' },
      }),
    );
    expect(ops).not.toContain('W*');
    expect(ops.filter((op) => op === 'S')).toHaveLength(2);
  });

  it('adds nothing for a faded shape without a shadow', () => {
    expect(pdfOps(rect({ shadow: undefined }))).not.toContain('W*');
  });
});

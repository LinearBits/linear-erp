import { describe, expect, it } from 'vitest';
import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { jsPDF } from 'jspdf';
import type {
  BarcodeElement,
  LabelData,
  LabelElement,
  QrElement,
  ResolvedLabel,
  ResolvedModulesPrimitive,
} from '../types';
import { LabelCanvas } from '../components/label/LabelCanvas';
import { DEFAULT_SETTINGS } from '../store/defaults';
import { resolveLabel } from './labelRender';
import { drawLabel } from './pdfExport';
import { labelToSvg } from './svgExport';
import { MM_TO_PX } from './units';

type Box = { x0: number; y0: number; x1: number; y1: number };

const qr: QrElement = {
  id: 'qr',
  type: 'qrcode',
  name: 'QR code',
  frame: { xMm: 4.3, yMm: 3.7, wMm: 30, hMm: 30 },
  source: 'literal',
  literal: 'https://pricetag.linearbits.com/p/1042',
  ecLevel: 'M',
  color: '#111418',
  background: '#ffffff',
  margin: 4,
};

const itf: BarcodeElement = {
  id: 'itf',
  type: 'barcode',
  name: 'Case code',
  frame: { xMm: 2, yMm: 40, wMm: 70, hMm: 18 },
  symbology: 'ITF14',
  source: 'literal',
  literal: '10614141543219',
  showText: false,
  color: '#000000',
  background: '#ffffff',
  quietZone: true,
};

function modules(element: LabelElement): ResolvedModulesPrimitive {
  const data: LabelData = {
    name: 'Codes',
    templateId: null,
    size: { widthMm: 80, heightMm: 60, sizeId: null },
    productId: null,
    background: { fill: '#ffffff' },
    elements: [element],
  };
  const [primitive] = resolveLabel(data, null, {
    settings: DEFAULT_SETTINGS,
  }).primitives;
  if (primitive?.kind !== 'modules' || primitive.error) {
    throw new Error('The fixture did not encode');
  }
  return primitive;
}

function labelOf(primitive: ResolvedModulesPrimitive): ResolvedLabel {
  return {
    widthMm: 80,
    heightMm: 60,
    background: { fill: 'none' },
    primitives: [primitive],
    warnings: [],
  };
}

/** Each closed M…H…V…H…Z box of a path, in its own units. */
function pathBoxes(d: string): Box[] {
  return [...d.matchAll(/M(\S+) (\S+)H(\S+)V(\S+)H(\S+)Z/g)].map((m) => {
    expect(m[5]).toBe(m[1]);
    return { x0: +m[1]!, y0: +m[2]!, x1: +m[3]!, y1: +m[4]! };
  });
}

function expectBoxesMatch(
  boxes: Box[],
  primitive: ResolvedModulesPrimitive,
  map: (x: number, y: number) => [number, number],
  digits: number,
) {
  expect(boxes).toHaveLength(primitive.rects.length);
  primitive.rects.forEach((rect, index) => {
    const [x0, y0] = map(rect.xMm, rect.yMm);
    const [x1, y1] = map(rect.xMm + rect.wMm, rect.yMm + rect.hMm);
    expect(boxes[index]!.x0).toBeCloseTo(x0, digits);
    expect(boxes[index]!.y0).toBeCloseTo(y0, digits);
    expect(boxes[index]!.x1).toBeCloseTo(x1, digits);
    expect(boxes[index]!.y1).toBeCloseTo(y1, digits);
  });
}

/** Rows of modules that share an edge, which separate fills would seam. */
function sharedEdges(primitive: ResolvedModulesPrimitive): number {
  const tops = new Set(primitive.rects.map((r) => r.yMm.toFixed(6)));
  return primitive.rects.filter((r) => tops.has((r.yMm + r.hMm).toFixed(6))).length;
}

describe('QR modules and barcode bars as one path', () => {
  it('covers QR rows and ITF-14 bearers that meet other ink', () => {
    expect(sharedEdges(modules(qr))).toBeGreaterThan(20);
    expect(sharedEdges(modules(itf))).toBeGreaterThan(10);
  });

  it('draws every module of a QR code as one SVG path', () => {
    const primitive = modules(qr);
    const svg = labelToSvg(labelOf(primitive));
    const paths = [...svg.matchAll(/<path d="([^"]*)" fill="([^"]*)"\/>/g)];
    expect(paths).toHaveLength(1);
    expect(paths[0]![2]).toBe('#111418');
    // Only the label's and the code's backgrounds are rects.
    expect(svg.match(/<rect [^>]*>/g)).toEqual([
      '<rect x="0" y="0" width="80" height="60" fill="none"/>',
      '<rect x="4.3" y="3.7" width="30" height="30" fill="#ffffff"/>',
    ]);
    expectBoxesMatch(pathBoxes(paths[0]![1]!), primitive, (x, y) => [x, y], 3);
  });

  it('keeps the quiet zone and bearers of an ITF-14 in the SVG path', () => {
    const primitive = modules(itf);
    const svg = labelToSvg(labelOf(primitive));
    const [, d] = svg.match(/<path d="([^"]*)"/) ?? [];
    const boxes = pathBoxes(d!);
    expectBoxesMatch(boxes, primitive, (x, y) => [x, y], 3);
    const bars = boxes.filter((box) => box.x1 - box.x0 < 10);
    expect(Math.min(...bars.map((box) => box.x0))).toBeGreaterThan(itf.frame.xMm + 1);
    const bearers = boxes.filter((box) => box.x1 - box.x0 > 60);
    expect(bearers).toHaveLength(2);
    // The bars start where the top bearer ends.
    expect(bars[0]!.y0).toBeCloseTo(bearers[0]!.y1, 3);
  });

  it("keeps the export's minimum bar width in the SVG path", () => {
    const primitive: ResolvedModulesPrimitive = {
      ...modules(itf),
      rects: [{ xMm: 10, yMm: 41, wMm: 0.01, hMm: 12 }],
    };
    const [, d] = labelToSvg(labelOf(primitive)).match(/<path d="([^"]*)"/)!;
    expect(d).toBe('M10 41H10.05V53H10Z');
  });

  it('draws the canvas modules as one path in px from the frame corner', () => {
    const primitive = modules(qr);
    const scale = 2;
    const markup = renderToStaticMarkup(
      createElement(LabelCanvas, { resolved: labelOf(primitive), scale }),
    );
    const paths = [...markup.matchAll(/<path d="([^"]*)" fill="([^"]*)"/g)];
    expect(paths).toHaveLength(1);
    expect(paths[0]![2]).toBe('#111418');
    const k = MM_TO_PX * scale;
    expectBoxesMatch(
      pathBoxes(paths[0]![1]!),
      primitive,
      (x, y) => [(x - qr.frame.xMm) * k, (y - qr.frame.yMm) * k],
      2,
    );
    // No box per module any more.
    expect(markup.match(/<div/g)?.length).toBeLessThan(5);
  });

  it("keeps the canvas's half-pixel minimum bar width", () => {
    const primitive: ResolvedModulesPrimitive = {
      ...modules(itf),
      rects: [{ xMm: 10, yMm: 41, wMm: 0.01, hMm: 12 }],
    };
    const markup = renderToStaticMarkup(
      createElement(LabelCanvas, { resolved: labelOf(primitive) }),
    );
    const [box] = pathBoxes(markup.match(/<path d="([^"]*)"/)![1]!);
    expect(box!.x1 - box!.x0).toBeCloseTo(0.5, 3);
  });

  it('fills every module of a QR code with one PDF fill', () => {
    const primitive = modules(qr);
    const doc = new jsPDF({ unit: 'mm', format: [80, 60] });
    drawLabel(doc, labelOf(primitive), 0, 0);
    const pages = (doc.internal as unknown as { pages: string[][] }).pages;
    const ops = pages[1];
    const count = primitive.rects.length;
    const fill = ops!.indexOf('0.07 0.08 0.09 rg') + count + 1;
    expect(ops![fill]).toBe('f');
    const run = ops!.slice(fill - count, fill);
    expect(run.every((op) => op.endsWith(' re'))).toBe(true);
    expect(ops!.slice(fill + 1).some((op) => op.endsWith(' re'))).toBe(false);

    const k = doc.internal.scaleFactor;
    const height = doc.internal.pageSize.getHeight();
    const boxes = run.map((op) => {
      const [x, y, w, h] = op.split(' ').map(Number);
      return {
        x0: x! / k,
        y0: height - y! / k,
        x1: (x! + w!) / k,
        y1: height - (y! + h!) / k,
      };
    });
    expectBoxesMatch(boxes, primitive, (x, y) => [x, y], 6);
  });
});

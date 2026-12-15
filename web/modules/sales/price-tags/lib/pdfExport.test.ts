import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { jsPDF } from 'jspdf';
import type {
  FontToken,
  Frame,
  ImageAdjust,
  LabelData,
  Product,
  ResolvedImagePrimitive,
  ResolvedLabel,
  ResolvedRectPrimitive,
  ResolvedTextPrimitive,
  ShapeElement,
  SheetConfig,
} from '../types';
import { DEFAULT_SETTINGS, DEFAULT_SHEET } from '../store/defaults';
import { DEFAULT_TEXT_STYLE } from './elementFactory';
import { pdfFontStyle } from './fontLoader';
import { resolveLabel } from './labelRender';
import { FONT_OPTIONS, getFont, pdfFontFileFor } from './fonts';
import { MM_TO_PX, ptToMm } from './units';
import { getSheetPreset } from '../catalog/sheetPresets';
import { computeGrid } from './sheetMath';
import { findLabelStock } from '../catalog/labelPrinters';
import { applyAffine, isIdentityAffine, placeLabel } from './labelPrinterLayout';
import { previewDesignTransform } from '../components/export/labelPrinterModel';
import {
  bakeLabelImages,
  bakeLabelShadows,
  bindPdfBidiEngine,
  drawAlignmentPage,
  drawImagePrimitive,
  drawLabel,
  drawLabelPage,
  exportAlignmentPdf,
  exportLabelPrinterPdf,
  exportSheetPdf,
  exportSingleLabelsPdf,
  resolveLabelsForExport,
  withRotation,
} from './pdfExport';
import type { SheetItem } from './sheetItems';

function makeDoc(): jsPDF {
  return new jsPDF({ unit: 'mm', format: [100, 100], orientation: 'portrait' });
}

function pageContent(doc: jsPDF): string {
  const pages = (doc.internal as unknown as { pages: string[][] }).pages;
  return pages[1]!.join('\n');
}

const frame: Frame = { xMm: 10, yMm: 10, wMm: 20, hMm: 10 };

describe('withRotation', () => {
  it('draws without any transform when rotation is absent or zero', () => {
    for (const f of [frame, { ...frame, rotationDeg: 0 }, null]) {
      const doc = makeDoc();
      let called = 0;
      withRotation(doc, f, 0, 0, () => {
        called += 1;
      });
      expect(called).toBe(1);
      const content = pageContent(doc);
      expect(content).not.toContain(' cm');
      expect(content).not.toMatch(/^q$/m);
    }
  });

  it('wraps the draw in a balanced graphics state with a cm operator', () => {
    const doc = makeDoc();
    let called = 0;
    withRotation(doc, { ...frame, rotationDeg: 15 }, 0, 0, () => {
      called += 1;
    });
    expect(called).toBe(1);
    const content = pageContent(doc);
    expect(content).toMatch(/^q$/m);
    expect(content).toMatch(/ cm$/m);
    expect(content).toMatch(/^Q$/m);
  });

  it('rotates 90 degrees clockwise around the frame centre in page space', () => {
    const doc = makeDoc();
    withRotation(doc, { ...frame, rotationDeg: 90 }, 0, 0, () => undefined);
    const match = pageContent(doc).match(/^(\S+) (\S+) (\S+) (\S+) (\S+) (\S+) cm$/m);
    expect(match).not.toBeNull();
    const [a, b, c, d, e, f] = match!.slice(1).map(Number);

    const k = doc.internal.scaleFactor;
    // Frame centre (20, 15)mm from the top-left of a 100mm-tall page.
    const cx = 20 * k;
    const cy = (100 - 15) * k;
    // Map the frame's top-left corner (10, 10)mm -> PDF pt space, transform,
    // and convert back to top-left mm space.
    const px = 10 * k;
    const py = (100 - 10) * k;
    const xMm = (a! * px + c! * py + e!) / k;
    const yMm = 100 - (b! * px + d! * py + f!) / k;
    expect(xMm).toBeCloseTo(25, 6);
    expect(yMm).toBeCloseTo(5, 6);
    // The centre itself is a fixed point.
    expect((a! * cx + c! * cy + e!) / k).toBeCloseTo(20, 6);
    expect(100 - (b! * cx + d! * cy + f!) / k).toBeCloseTo(15, 6);
  });

  it('offsets the rotation centre by the label origin', () => {
    const doc = makeDoc();
    withRotation(doc, { ...frame, rotationDeg: 180 }, 30, 40, () => undefined);
    const match = pageContent(doc).match(/^(\S+) (\S+) (\S+) (\S+) (\S+) (\S+) cm$/m);
    expect(match).not.toBeNull();
    const [a, b, c, d, e, f] = match!.slice(1).map(Number);
    const k = doc.internal.scaleFactor;
    const cx = (30 + 20) * k;
    const cy = (100 - (40 + 15)) * k;
    expect((a! * cx + c! * cy + e!) / k).toBeCloseTo(50, 6);
    expect(100 - (b! * cx + d! * cy + f!) / k).toBeCloseTo(55, 6);
  });
});

type PdfCall = { method: string; args: unknown[] };

function imageDoc(
  sourceWidth: number,
  sourceHeight: number,
): {
  doc: jsPDF;
  calls: PdfCall[];
} {
  const calls: PdfCall[] = [];
  const record =
    (method: string) =>
    (...args: unknown[]) => {
      calls.push({ method, args });
      return doc;
    };
  const doc = {
    getImageProperties: () => ({ width: sourceWidth, height: sourceHeight }),
    saveGraphicsState: record('save'),
    restoreGraphicsState: record('restore'),
    roundedRect: record('roundedRect'),
    rect: record('rect'),
    clip: record('clip'),
    discardPath: record('discardPath'),
    addImage: record('addImage'),
  } as unknown as jsPDF;
  return { doc, calls };
}

function imagePrimitive(fit: ResolvedImagePrimitive['fit'], radiusMm = 0): ResolvedImagePrimitive {
  return {
    kind: 'image',
    elementId: 'photo',
    frame: { xMm: 10, yMm: 20, wMm: 40, hMm: 40 },
    src: 'data:image/png;base64,AA==',
    fit,
    radiusMm,
    opacity: 1,
  };
}

function addImageArgs(calls: PdfCall[]): unknown[] {
  const call = calls.find((entry) => entry.method === 'addImage');
  expect(call).toBeDefined();
  return call!.args;
}

describe('drawImagePrimitive', () => {
  it('emits a usable rounded clipping path with real jsPDF', () => {
    const doc = makeDoc();
    const primitive = imagePrimitive('cover', 4);
    primitive.src =
      'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=';

    drawImagePrimitive(doc, primitive, 0, 0);

    const content = pageContent(doc);
    expect(content).toMatch(/^W$/m);
    expect(content).toMatch(/^n$/m);
    expect(content).toMatch(/^\/I\d+ Do$/m);
    expect(content.match(/^q$/gm)).toHaveLength(2);
    expect(content.match(/^Q$/gm)).toHaveLength(2);
  });

  it('contains a wide image inside the frame without distortion', () => {
    const { doc, calls } = imageDoc(400, 200);
    drawImagePrimitive(doc, imagePrimitive('contain'), 5, 7);

    expect(addImageArgs(calls).slice(2, 6)).toEqual([15, 37, 40, 20]);
  });

  it('contains a tall image inside the frame without distortion', () => {
    const { doc, calls } = imageDoc(200, 400);
    drawImagePrimitive(doc, imagePrimitive('contain'), 5, 7);

    expect(addImageArgs(calls).slice(2, 6)).toEqual([25, 27, 20, 40]);
  });

  it('covers the frame and clips the overflowing image', () => {
    const { doc, calls } = imageDoc(400, 200);
    drawImagePrimitive(doc, imagePrimitive('cover'), 5, 7);

    expect(addImageArgs(calls).slice(2, 6)).toEqual([-5, 27, 80, 40]);
    expect(calls.map((call) => call.method)).toEqual([
      'save',
      'rect',
      'clip',
      'discardPath',
      'addImage',
      'restore',
    ]);
    expect(calls.find((call) => call.method === 'rect')?.args).toEqual([15, 27, 40, 40, null]);
  });

  it('covers the frame with a tall image without distortion', () => {
    const { doc, calls } = imageDoc(200, 400);
    drawImagePrimitive(doc, imagePrimitive('cover'), 5, 7);

    expect(addImageArgs(calls).slice(2, 6)).toEqual([15, 7, 40, 80]);
  });

  it('fills the frame and clamps rounded clipping to half its edge', () => {
    const { doc, calls } = imageDoc(400, 200);
    drawImagePrimitive(doc, imagePrimitive('fill', 30), 5, 7);

    expect(addImageArgs(calls).slice(2, 6)).toEqual([15, 27, 40, 40]);
    expect(calls.find((call) => call.method === 'roundedRect')?.args).toEqual([
      15,
      27,
      40,
      40,
      20,
      20,
      null,
    ]);
  });

  it('restores the graphics state when jsPDF rejects an image', () => {
    const { doc, calls } = imageDoc(400, 200);
    doc.addImage = (() => {
      calls.push({ method: 'addImage', args: [] });
      throw new Error('bad image');
    }) as jsPDF['addImage'];

    expect(() => drawImagePrimitive(doc, imagePrimitive('cover', 4), 0, 0)).not.toThrow();
    expect(calls.at(-1)?.method).toBe('restore');
  });
});

describe('drawLabel', () => {
  it('clips all artwork to the label trim rectangle', () => {
    const doc = makeDoc();
    const label: ResolvedLabel = {
      widthMm: 20,
      heightMm: 10,
      background: { fill: '#ffffff' },
      primitives: [
        {
          kind: 'rect',
          elementId: 'overflowing-shape',
          frame: { xMm: -5, yMm: -5, wMm: 30, hMm: 20 },
          fill: '#123456',
          radiusMm: 0,
          opacity: 1,
        },
      ],
      warnings: [],
    };

    drawLabel(doc, label, 12, 18);

    const content = pageContent(doc);
    expect(content).toMatch(/^W$/m);
    expect(content).toMatch(/^n$/m);
    expect(content.match(/^q$/gm)).toHaveLength(1);
    expect(content.match(/^Q$/gm)).toHaveLength(1);
  });
});

describe('drawLabel rounded corners', () => {
  const cornerLabel = (radiusMm: number): ResolvedLabel => ({
    widthMm: 20,
    heightMm: 10,
    background: {
      fill: '#ffffff',
      radiusMm,
      borderColor: '#ff0000',
      borderWidthMm: 1,
    },
    primitives: [
      {
        kind: 'rect',
        elementId: 'full-bleed',
        frame: { xMm: 0, yMm: 0, wMm: 20, hMm: 10 },
        fill: '#0000ff',
        radiusMm: 0,
        opacity: 1,
      },
    ],
    warnings: [],
  });
  const clipPath = (doc: jsPDF) => {
    const content = pageContent(doc);
    return content.slice(0, content.search(/^W$/m));
  };

  it('clips the artwork and border to the rounded outline, as the canvas does', () => {
    const doc = makeDoc();
    drawLabel(doc, cornerLabel(4), 12, 18);
    const clip = clipPath(doc);
    expect(clip).not.toMatch(/ re$/m);
    expect(clip.match(/ c$/gm)).toHaveLength(4);
  });

  it('keeps the plain trim rectangle for a square label', () => {
    const doc = makeDoc();
    drawLabel(doc, cornerLabel(0), 12, 18);
    const clip = clipPath(doc);
    expect(clip.match(/ re$/gm)).toHaveLength(1);
    expect(clip).not.toMatch(/ c$/m);
  });
});

function shapeOnlyItem(widthMm: number, heightMm: number): SheetItem {
  const data: LabelData = {
    name: 'Shape-only export fixture',
    templateId: null,
    size: { widthMm, heightMm, sizeId: null },
    productId: null,
    background: { fill: '#ffffff' },
    elements: [
      {
        id: 'fixture-shape',
        type: 'shape',
        shape: 'rect',
        fill: '#123456',
        frame: { xMm: 5, yMm: 5, wMm: 10, hMm: 10 },
      },
    ],
  };
  return { data, product: null };
}

async function pdfPageSizesMm(blob: Blob): Promise<Array<[number, number]>> {
  const source = new TextDecoder().decode(await blob.arrayBuffer());
  return [...source.matchAll(/\/Type \/Page\b[\s\S]*?\/MediaBox \[0 0 ([\d.]+) ([\d.]+)\]/g)].map(
    ([, widthPt, heightPt]) => [(Number(widthPt) * 25.4) / 72, (Number(heightPt) * 25.4) / 72],
  );
}

describe('PDF export smoke tests', () => {
  it('exports a single label at its exact physical page size', async () => {
    const blob = await exportSingleLabelsPdf([shapeOnlyItem(80, 50)], {
      settings: DEFAULT_SETTINGS,
    });

    expect(blob.type).toBe('application/pdf');
    const pages = await pdfPageSizesMm(blob);
    expect(pages).toHaveLength(1);
    expect(pages[0]![0]).toBeCloseTo(80, 4);
    expect(pages[0]![1]).toBeCloseTo(50, 4);
  });

  it('exports every planned sheet page at the configured page size', async () => {
    const sheet: SheetConfig = {
      pageSizeId: 'A4',
      orientation: 'portrait',
      presetId: null,
      marginMm: { top: 10, right: 10, bottom: 10, left: 10 },
      gutterMm: { x: 0, y: 0 },
      cropMarks: false,
      cutLines: false,
      bleedMm: 0,
      centerOnPage: true,
      copiesPerProduct: 1,
    };
    const item = shapeOnlyItem(100, 100);
    const blob = await exportSheetPdf(
      Array.from({ length: 5 }, () => item),
      sheet,
      {
        settings: DEFAULT_SETTINGS,
      },
    );

    const pages = await pdfPageSizesMm(blob);
    expect(pages).toHaveLength(3);
    for (const [widthMm, heightMm] of pages) {
      expect(widthMm).toBeCloseTo(210, 4);
      expect(heightMm).toBeCloseTo(297, 4);
    }

    const skipping = await exportSheetPdf(
      Array.from({ length: 6 }, () => item),
      { ...sheet, startSlot: 1, printOffsetMm: { x: 2, y: -1 } },
      { settings: DEFAULT_SETTINGS },
    );
    expect(await pdfPageSizesMm(skipping)).toHaveLength(4);
  });

  it("exports a one-page alignment test at the label sheet's paper size", async () => {
    const preset = getSheetPreset('a4-3x7-63x38');
    const sheet: SheetConfig = {
      ...DEFAULT_SHEET,
      presetId: 'a4-3x7-63x38',
      startSlot: 9,
      printOffsetMm: { x: 1.5, y: -0.5 },
    };
    const blob = await exportAlignmentPdf(sheet, 60, 30, preset);
    expect(blob.type).toBe('application/pdf');
    const pages = await pdfPageSizesMm(blob);
    expect(pages).toHaveLength(1);
    expect(pages[0]![0]).toBeCloseTo(210, 4);
    expect(pages[0]![1]).toBeCloseTo(297, 4);

    const auto = await exportAlignmentPdf({ ...DEFAULT_SHEET, orientation: 'landscape' }, 50, 25);
    const [widthMm, heightMm] = (await pdfPageSizesMm(auto))[0]!;
    expect(widthMm).toBeCloseTo(297, 4);
    expect(heightMm).toBeCloseTo(210, 4);
  });
});

describe('alignment test page', () => {
  const preset = getSheetPreset('a4-3x7-63x38');
  const draw = (offset: { x: number; y: number }) => {
    const grid = computeGrid(
      {
        ...DEFAULT_SHEET,
        presetId: 'a4-3x7-63x38',
        printOffsetMm: offset,
      },
      63.5,
      38.1,
      preset,
    );
    const doc = new jsPDF({ unit: 'mm', format: [210, 297] });
    drawAlignmentPage(doc, grid, offset);
    return { doc, grid, content: pageContent(doc) };
  };

  it('outlines and numbers every cell of the sheet', () => {
    const { content } = draw({ x: 0, y: 0 });
    const outlines = content.split('\n').filter((line) => / re$/.test(line));
    expect(outlines).toHaveLength(21);
    for (let slot = 1; slot <= 21; slot += 1) {
      expect(content).toContain(`(${slot}) Tj`);
    }
    expect(content).toContain('nudge none');
  });

  it('draws the outlines and the centre crosshair at the calibrated nudge', () => {
    const { doc, content } = draw({ x: 2, y: -1 });
    const k = doc.internal.scaleFactor;
    const [first] = content.split('\n').filter((line) => / re$/.test(line));
    const [x, y, w, h] = first!.split(' ').slice(0, 4).map(Number);
    expect(x! / k).toBeCloseTo(7.2 + 2, 3);
    expect(297 - y! / k).toBeCloseTo(15.1 - 1, 3);
    expect(w! / k).toBeCloseTo(63.5, 3);
    expect(Math.abs(h! / k)).toBeCloseTo(38.1, 3);

    const moves = [...content.matchAll(/^(\S+) (\S+) m$/gm)].map((match) => [
      Number(match[1]) / k,
      297 - Number(match[2]) / k,
    ]);
    expect(
      moves.some(
        ([mx, my]) => Math.abs(mx! - (105 + 2 - 10)) < 1e-3 && Math.abs(my! - (148.5 - 1)) < 1e-3,
      ),
    ).toBe(true);
    expect(
      moves.some(
        ([mx, my]) => Math.abs(mx! - (105 + 2)) < 1e-3 && Math.abs(my! - (148.5 - 1 - 10)) < 1e-3,
      ),
    ).toBe(true);
    expect(content).toContain('nudge 2 mm right, 1 mm up');
  });
});

function effectsDoc(): jsPDF {
  return new jsPDF({ unit: 'mm', format: [60, 40], orientation: 'landscape' });
}

function gradientLabel(): ResolvedLabel {
  return {
    widthMm: 60,
    heightMm: 40,
    background: { fill: '#ffffff' },
    primitives: [
      {
        kind: 'rect',
        elementId: 'panel',
        frame: { xMm: 5, yMm: 5, wMm: 20, hMm: 10 },
        fill: '#00ff00',
        gradient: { from: '#ff0000', to: '#0000ff', angleDeg: 0 },
        shadow: { dxMm: 1, dyMm: 1, blurMm: 0, color: '#00000055' },
        radiusMm: 0,
        opacity: 1,
      },
    ],
    warnings: [],
  };
}

function textEffectsLabel(
  effects: Pick<ResolvedTextPrimitive, 'stroke' | 'shadow'>,
): ResolvedLabel {
  return {
    widthMm: 60,
    heightMm: 40,
    background: { fill: '#ffffff' },
    primitives: [
      {
        kind: 'text',
        elementId: 'headline',
        frame: { xMm: 5, yMm: 5, wMm: 50, hMm: 20 },
        lines: [{ runs: [{ text: 'SALE', scale: 1, riseP: 0 }], widthMm: 20 }],
        fontToken: 'inter',
        weight: 700,
        italic: false,
        sizePt: 20,
        lineHeight: 1.1,
        color: '#111418',
        align: 'center',
        valign: 'middle',
        letterSpacing: 0,
        rtl: false,
        underline: false,
        opacity: 1,
        ...effects,
      },
    ],
    warnings: [],
  };
}

describe('gradient fills', () => {
  it('paints a shape gradient as a PDF axial shading', () => {
    const doc = effectsDoc();
    drawLabel(doc, gradientLabel(), 0, 0);

    expect(pageContent(doc)).toMatch(/\/Sh\d+ sh/);
    expect(doc.output()).toContain('/ShadingType 2');
  });

  it('paints a shape shadow as an offset copy under the shape', () => {
    const doc = effectsDoc();
    drawLabel(doc, gradientLabel(), 0, 0);

    const rects = pageContent(doc)
      .split('\n')
      .filter((line) => line.endsWith(' re'))
      .map((line) => Number(line.split(' ')[0]));
    // The label clip and background, then the offset shadow, then the shape.
    expect(rects).toHaveLength(4);
    expect(rects[2]).toBeGreaterThan(rects[3]!);
  });

  it('leaves an ungradiented shape on the plain fill path', () => {
    const doc = effectsDoc();
    const label = gradientLabel();
    const rect = label.primitives[0] as ResolvedRectPrimitive;
    delete rect.gradient;
    delete rect.shadow;
    drawLabel(doc, label, 0, 0);

    expect(pageContent(doc)).not.toContain(' sh');
  });
});

const TINY_PNG =
  'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=';

function boxLabel(rect: Partial<ResolvedRectPrimitive>): ResolvedLabel {
  return {
    widthMm: 60,
    heightMm: 40,
    background: { fill: '#ffffff' },
    primitives: [
      {
        kind: 'rect',
        elementId: 'box',
        frame: { xMm: 5, yMm: 5, wMm: 20, hMm: 10 },
        radiusMm: 0,
        opacity: 1,
        ...rect,
      },
    ],
    warnings: [],
  };
}

const paints = (doc: jsPDF) =>
  pageContent(doc)
    .split('\n')
    .filter((line) => /^(f|S|B|n)$/.test(line));

describe('PDF shape shadows', () => {
  const stroke = { color: '#ff0000', widthMm: 1, dash: 'dashed' as const };
  const hard = { dxMm: 1, dyMm: 1, blurMm: 0, color: '#000000' };

  it('shadows an outline-only shape with its outline, not a filled block', () => {
    const doc = effectsDoc();
    drawLabel(doc, boxLabel({ fill: 'transparent', stroke, shadow: hard }), 0, 0);
    // Clip, background, then the shadow and the shape each stroked only.
    expect(paints(doc)).toEqual(['n', 'f', 'S', 'S']);
    const content = pageContent(doc);
    const shadowPass = content.slice(content.indexOf('\nf\n'), content.indexOf('\nS\n'));
    expect(shadowPass).toMatch(/^0\.? G$/m);
    expect(shadowPass).toMatch(/^2\.83\d* w$/m);
    expect(shadowPass).toMatch(/^\[4\.25\d* 2\.83\d*\] 0\.? d$/m);
  });

  it('shadows a filled, outlined shape with both its fill and its outline', () => {
    const doc = effectsDoc();
    drawLabel(doc, boxLabel({ fill: '#00aa00', stroke, shadow: hard }), 0, 0);
    expect(paints(doc)).toEqual(['n', 'f', 'B', 'B']);
  });
});

describe('PDF blurred shadows', () => {
  const glow = { dxMm: 0, dyMm: 0, blurMm: 2, color: '#ffcf6b' };
  const imageCm = (doc: jsPDF) =>
    [
      ...pageContent(doc).matchAll(
        /^([\d.-]+) 0\.? 0\.? ([\d.-]+) ([\d.-]+) ([\d.-]+) cm\n\/I\d+ Do$/gm,
      ),
    ].map((match) => match.slice(1).map(Number));

  it('rasterises a blurred shape shadow and draws it under the shape', async () => {
    const calls: Array<[number, number]> = [];
    const [label] = await bakeLabelShadows(
      [boxLabel({ fill: '#00aa00', shadow: glow })],
      async (svg, widthPx, heightPx) => {
        expect(svg).toContain('stdDeviation="1"');
        calls.push([widthPx, heightPx]);
        return TINY_PNG;
      },
    );
    expect(calls).toEqual([[104, 64]]);

    const doc = effectsDoc();
    drawLabel(doc, label!, 0, 0);
    // Background and shape fills only: no hard copy under the image.
    expect(paints(doc)).toEqual(['n', 'f', 'f']);
    const content = pageContent(doc);
    expect(content.search(/^\/I\d+ Do$/m)).toBeLessThan(content.lastIndexOf('\nf'));
    const k = doc.internal.scaleFactor;
    const [w, h, x, y] = imageCm(doc)[0]!;
    // The 20x10 mm box at (5, 5) grown by 3 sigma: no half-frame margin.
    expect(w! / k).toBeCloseTo(26, 2);
    expect(h! / k).toBeCloseTo(16, 2);
    expect(x! / k).toBeCloseTo(2, 2);
    expect(y! / k).toBeCloseTo(40 - 18, 2);
  });

  it('rasterises a shape shared by many labels once', async () => {
    let calls = 0;
    const labels = await bakeLabelShadows(
      [boxLabel({ fill: '#00aa00', shadow: glow }), boxLabel({ fill: '#00aa00', shadow: glow })],
      async () => {
        calls += 1;
        return TINY_PNG;
      },
    );
    expect(calls).toBe(1);
    expect(labels).toHaveLength(2);
  });

  it('keeps an unblurred or barely blurred shadow as a vector copy', async () => {
    for (const blurMm of [0, 0.1]) {
      const source = boxLabel({
        fill: '#00aa00',
        shadow: { ...glow, blurMm, dxMm: 1 },
      });
      const [label] = await bakeLabelShadows(
        [source],
        () => {
          throw new Error('no raster expected');
        },
        () => {
          throw new Error('no fonts expected');
        },
      );
      expect(label).toBe(source);
    }
  });

  it('falls back to the offset copy when the shadow cannot be rasterised', async () => {
    const [label] = await bakeLabelShadows(
      [boxLabel({ fill: '#00aa00', shadow: { ...glow, dxMm: 1 } })],
      async () => {
        throw new Error('no canvas');
      },
    );
    const doc = effectsDoc();
    drawLabel(doc, label!, 0, 0);
    expect(paints(doc)).toEqual(['n', 'f', 'f', 'f']);
    expect(pageContent(doc)).not.toMatch(/ Do$/m);
  });

  it('draws a baked text glow over its background and under its glyphs', async () => {
    const source = textEffectsLabel({ shadow: glow });
    const text = source.primitives[0] as ResolvedTextPrimitive;
    text.background = { fill: '#111111', radiusMm: 0, paddingMm: 1 };
    let fontLabels: ResolvedLabel[] = [];
    const [label] = await bakeLabelShadows(
      [source],
      async (svg) => {
        expect(svg).toContain('<style>@font-face{}</style>');
        return TINY_PNG;
      },
      async (labels) => {
        fontLabels = [...labels];
        return '@font-face{}';
      },
    );
    expect(fontLabels[0]?.primitives).toEqual([text]);

    const doc = effectsDoc();
    drawLabel(doc, label!, 0, 0);
    const content = pageContent(doc);
    expect(content.match(/^ET$/gm)).toHaveLength(1);
    const image = content.search(/^\/I\d+ Do$/m);
    expect(image).toBeGreaterThan(content.lastIndexOf('\nf\n'));
    expect(image).toBeLessThan(content.indexOf('\nBT\n'));
  });
});

describe('text outline and shadow', () => {
  it('strokes an outlined run under the fill, matching paint-order on screen', () => {
    const doc = effectsDoc();
    drawLabel(doc, textEffectsLabel({ stroke: { color: '#ffffff', widthMm: 0.4 } }), 0, 0);

    const content = pageContent(doc);
    expect(content).toContain('1 Tr');
    expect(content).not.toContain('2 Tr');
    expect(content).toContain('1. G');
    // Stroke pass first, then the fill pass covers the stroke's inner half.
    expect(content.indexOf('1 Tr')).toBeLessThan(content.lastIndexOf('ET'));
    expect(content.match(/^ET$/gm)).toHaveLength(2);
  });

  it('keeps plain text on the default rendering mode', () => {
    const doc = effectsDoc();
    drawLabel(doc, textEffectsLabel({}), 0, 0);
    const content = pageContent(doc);
    expect(content).not.toContain('2 Tr');
    expect(content).not.toContain('1 Tr');
    expect(content.match(/^ET$/gm)).toHaveLength(1);
  });

  it('draws an offset copy of the runs for the shadow', () => {
    const doc = effectsDoc();
    drawLabel(
      doc,
      textEffectsLabel({
        shadow: { dxMm: 0.5, dyMm: 0.5, blurMm: 1, color: '#00000080' },
      }),
      0,
      0,
    );

    const content = pageContent(doc);
    expect(content.match(/^ET$/gm)).toHaveLength(2);
    const offsets = [...content.matchAll(/^([\d.]+) ([\d.]+) Td$/gm)].map(([, x, y]) => [
      Number(x),
      Number(y),
    ]);
    expect(offsets).toHaveLength(2);
    expect(offsets[0]![0]).toBeGreaterThan(offsets[1]![0]!);
    expect(offsets[0]![1]).toBeLessThan(offsets[1]![1]!);
  });
});

describe('bakeLabelImages', () => {
  const imageLabel = (adjust?: ImageAdjust): ResolvedLabel => ({
    widthMm: 60,
    heightMm: 40,
    background: { fill: '#ffffff' },
    primitives: [
      {
        kind: 'image',
        elementId: 'photo',
        frame: { xMm: 0, yMm: 0, wMm: 60, hMm: 40 },
        src: 'data:image/png;base64,AAAA',
        fit: 'cover',
        radiusMm: 0,
        opacity: 1,
        adjust,
      },
    ],
    warnings: [],
  });

  it('leaves an unadjusted image untouched', async () => {
    const [label] = await bakeLabelImages([imageLabel()]);
    const image = label!.primitives[0] as ResolvedImagePrimitive;
    expect(image.src).toBe('data:image/png;base64,AAAA');
    expect(image.adjust).toBeUndefined();
  });

  it('clears the adjust once it has been baked into the source', async () => {
    const [label] = await bakeLabelImages([
      imageLabel({
        brightness: 1.4,
        contrast: 1,
        saturation: 1,
        grayscale: 0,
      }),
    ]);
    const image = label!.primitives[0] as ResolvedImagePrimitive;
    expect(image.adjust).toBeUndefined();
    expect(typeof image.src).toBe('string');
  });
});

function lineLabel(rotationDeg?: number): ResolvedLabel {
  return {
    widthMm: 80,
    heightMm: 50,
    background: { fill: '#ffffff' },
    primitives: [
      {
        kind: 'line',
        elementId: 'rule',
        frame: { xMm: 10, yMm: 20, wMm: 40, hMm: 2, rotationDeg },
        x1Mm: 10,
        y1Mm: 21,
        x2Mm: 50,
        y2Mm: 21,
        stroke: { color: '#111418', widthMm: 0.4, dash: 'solid' },
        opacity: 1,
      },
    ],
    warnings: [],
  };
}

function cmMatrix(doc: jsPDF): number[] | null {
  const match = pageContent(doc).match(/^(\S+) (\S+) (\S+) (\S+) (\S+) (\S+) cm$/m);
  return match ? match.slice(1).map(Number) : null;
}

describe('PDF line rotation', () => {
  it('rotates a rule about its frame centre', () => {
    const doc = makeDoc();
    drawLabel(doc, lineLabel(90), 0, 0);
    const m = cmMatrix(doc);
    expect(m).not.toBeNull();
    const [a, b, c, d, e, f] = m!;
    const k = doc.internal.scaleFactor;
    const map = (xMm: number, yMm: number): [number, number] => {
      const x = xMm * k;
      const y = (100 - yMm) * k;
      return [(a! * x + c! * y + e!) / k, 100 - (b! * x + d! * y + f!) / k];
    };
    // Frame centre (30, 21) is the pivot; the right end swings to the bottom.
    expect(map(30, 21)[0]).toBeCloseTo(30, 6);
    expect(map(30, 21)[1]).toBeCloseTo(21, 6);
    expect(map(50, 21)[0]).toBeCloseTo(30, 6);
    expect(map(50, 21)[1]).toBeCloseTo(41, 6);
  });

  it('leaves an unrotated rule untransformed', () => {
    expect(
      cmMatrix(
        (() => {
          const doc = makeDoc();
          drawLabel(doc, lineLabel(), 0, 0);
          return doc;
        })(),
      ),
    ).toBeNull();
  });
});

function registerFacesFromDisk(doc: jsPDF, token: FontToken): void {
  const family = getFont(token).pdfFamily;
  for (const weight of [400, 700] as const) {
    for (const italic of [false, true]) {
      const file = pdfFontFileFor(token, weight, italic);
      if (!file) continue;
      doc.addFileToVFS(
        file.vfsName,
        readFileSync(`public/erp-apps/price-tags/fonts/${file.vfsName}`).toString('base64'),
      );
      doc.addFont(file.vfsName, family, pdfFontStyle(weight, italic));
    }
  }
}

function italicLabel(fontToken: FontToken, italic: boolean): ResolvedLabel {
  return {
    widthMm: 80,
    heightMm: 20,
    background: { fill: '#ffffff' },
    primitives: [
      {
        kind: 'text',
        elementId: 'headline',
        frame: { xMm: 0, yMm: 0, wMm: 80, hMm: 20 },
        lines: [
          {
            runs: [{ text: 'Limited offer', scale: 1, riseP: 0 }],
            widthMm: 40,
          },
        ],
        fontToken,
        weight: 400,
        italic,
        sizePt: 24,
        lineHeight: 1.2,
        color: '#111418',
        align: 'center',
        valign: 'middle',
        letterSpacing: 0,
        rtl: false,
        underline: false,
        opacity: 1,
      },
    ],
    warnings: [],
  };
}

/**
 * jsPDF resolves a font at setFont time and silently swaps in Times for a style
 * slot nobody registered, so the resolved face is recorded there and not after.
 */
function traceFont(doc: jsPDF): string[] {
  const trace: string[] = [];
  const setFont = doc.setFont.bind(doc);
  doc.setFont = ((family: string, style: string) => {
    const result = setFont(family, style);
    const face = doc.getFont() as unknown as Record<string, unknown>;
    trace.push(`${family}/${style} -> ${String(face.postScriptName)}`);
    return result;
  }) as jsPDF['setFont'];
  const getTextWidth = doc.getTextWidth.bind(doc);
  doc.getTextWidth = ((text: string) => {
    trace.push('measure');
    return getTextWidth(text);
  }) as jsPDF['getTextWidth'];
  return trace;
}

function drawTraced(token: FontToken, italic: boolean): { doc: jsPDF; trace: string[] } {
  const doc = makeDoc();
  registerFacesFromDisk(doc, token);
  const trace = traceFont(doc);
  drawLabel(doc, italicLabel(token, italic), 0, 0);
  return { doc, trace };
}

describe('PDF italic text', () => {
  it('selects the real italic face of a family that ships one', () => {
    const { doc, trace } = drawTraced('inter', true);

    expect(trace.filter((entry) => entry !== 'measure')).toEqual([
      'Inter/italic -> Inter-Italic.ttf',
    ]);
    // A real italic face carries the slant, so no shear is emitted.
    expect(cmMatrix(doc)).toBeNull();
  });

  it('measures the same italic face it draws', () => {
    const ruler = makeDoc();
    registerFacesFromDisk(ruler, 'inter');
    ruler.setFontSize(24);
    ruler.setFont('Inter', 'normal');
    const uprightMm = ruler.getTextWidth('Limited offer');
    ruler.setFont('Inter', 'italic');
    const italicMm = ruler.getTextWidth('Limited offer');
    expect(italicMm).not.toBe(uprightMm);

    const { doc, trace } = drawTraced('inter', true);
    expect(trace).toContain('measure');

    const td = pageContent(doc).match(/^(\S+) (\S+) Td$/m);
    expect(td).not.toBeNull();
    const xMm = Number(td![1]) / doc.internal.scaleFactor;
    expect(xMm).toBeCloseTo((80 - italicMm) / 2, 4);
    expect(xMm).not.toBeCloseTo((80 - uprightMm) / 2, 4);
  });

  it('keeps upright text on the upright slot', () => {
    const { doc, trace } = drawTraced('inter', false);

    expect(trace.filter((entry) => entry !== 'measure')).toEqual([
      'Inter/normal -> Inter-Regular.ttf',
    ]);
    expect(cmMatrix(doc)).toBeNull();
  });

  it('shears the upright face for a family that ships no italic', () => {
    const { doc, trace } = drawTraced('oswald', true);

    expect(trace.filter((entry) => entry !== 'measure')).toEqual([
      'Oswald/normal -> Oswald-Regular.ttf',
    ]);

    const m = cmMatrix(doc);
    expect(m).not.toBeNull();
    const [a, b, c, d, e, f] = m!;
    expect([a, b, d, f]).toEqual([1, 0, 1, 0]);
    expect(c).toBe(0.25);

    // The shear pivots on the run's own baseline, so that line is a fixed point.
    // Oswald's ascent and descent sit centred in the 1.2em line box.
    const emMm = ptToMm(24);
    const baselineMm = (20 - emMm * 1.2) / 2 + (emMm * (1.2 + 1.193 - 0.289)) / 2;
    expect(-e! / c! / doc.internal.scaleFactor).toBeCloseTo(100 - baselineMm, 6);
  });

  it('shears rather than substituting Times for every italic-less family', () => {
    for (const token of FONT_OPTIONS) {
      const { doc, trace } = drawTraced(token, true);
      const requested = trace.filter((entry) => entry !== 'measure');
      expect(requested).toHaveLength(1);
      expect(requested[0]).not.toMatch(/-> Times/);
      const real = requested[0]!.includes('/italic');
      expect(cmMatrix(doc) === null).toBe(real);
    }
  });
});

function textItem(italic: boolean): SheetItem {
  const data: LabelData = {
    name: 'Italic export fixture',
    templateId: null,
    size: { widthMm: 60, heightMm: 30, sizeId: null },
    productId: null,
    background: { fill: '#ffffff' },
    elements: [
      {
        id: 'headline',
        type: 'text',
        content: 'Limited offer',
        frame: { xMm: 5, yMm: 5, wMm: 50, hMm: 20 },
        style: { ...DEFAULT_TEXT_STYLE, italic },
      },
    ],
  };
  return { data, product: null };
}

describe('PDF font embedding', () => {
  it('pulls an italic face only for artwork that uses one', async () => {
    const requested: string[] = [];
    const realFetch = globalThis.fetch;
    globalThis.fetch = (async (input: RequestInfo | URL) => {
      const path = String(input);
      requested.push(path);
      return new Response(readFileSync(`public${path}`));
    }) as typeof fetch;
    try {
      await exportSingleLabelsPdf([textItem(false)], {
        settings: DEFAULT_SETTINGS,
      });
      expect(requested).toContain('/erp-apps/price-tags/fonts/Inter-Regular.ttf');
      expect(requested.some((path) => path.includes('Italic'))).toBe(false);

      await exportSingleLabelsPdf([textItem(true)], {
        settings: DEFAULT_SETTINGS,
      });
      expect(requested).toContain('/erp-apps/price-tags/fonts/Inter-Italic.ttf');
    } finally {
      globalThis.fetch = realFetch;
    }
  });
});

describe('PDF custom path shapes', () => {
  it('rotates, gradient-fills, outlines and fades a path polygon', () => {
    const resolved = resolveLabel(
      {
        name: 'Path',
        templateId: null,
        size: { widthMm: 60, heightMm: 40, sizeId: null },
        productId: null,
        background: { fill: '#ffffff' },
        elements: [
          {
            id: 'wedge',
            type: 'shape',
            shape: 'path',
            fill: '#ff3131',
            gradient: { from: '#ff3131', to: '#990000', angleDeg: 90 },
            stroke: { color: '#111418', widthMm: 0.5, dash: 'solid' },
            opacity: 0.6,
            frame: { xMm: 10, yMm: 10, wMm: 30, hMm: 20, rotationDeg: 30 },
            vertices: [
              { x: 0, y: 0 },
              { x: 1, y: 0 },
              { x: 1, y: 1 },
              { x: 0, y: 1 },
            ],
          },
        ],
      },
      null,
      { settings: DEFAULT_SETTINGS },
    );
    const doc = effectsDoc();
    drawLabel(doc, resolved, 0, 0);
    const content = pageContent(doc);

    expect(cmMatrix(doc)).not.toBeNull();
    expect(content).toMatch(/\/Sh\d+ sh/);
    expect(content).toMatch(/\/GS\d+ gs/);
    expect(content).toMatch(/^S$/m);
    expect(content.split('\n').filter((line) => line.endsWith(' l')).length).toBeGreaterThanOrEqual(
      3,
    );
  });
});

function arabicLabel(text: string): ResolvedLabel {
  const label = italicLabel('cairo', false);
  const primitive = label.primitives[0] as ResolvedTextPrimitive;
  return {
    ...label,
    primitives: [
      {
        ...primitive,
        lines: [{ runs: [{ text, scale: 1, riseP: 0 }], widthMm: 20 }],
        rtl: true,
        align: 'right',
      },
    ],
  };
}

/** Origin of each text object in mm from the top-left, with its glyph hex. */
function textObjects(doc: jsPDF): Array<{ x: number; y: number; hex: string }> {
  const k = doc.internal.scaleFactor;
  const height = doc.internal.pageSize.getHeight();
  return [...pageContent(doc).matchAll(/^(\S+) (\S+) Td\n<([0-9a-f]*)> Tj$/gm)].map((match) => ({
    x: Number(match[1]) / k,
    y: height - Number(match[2]) / k,
    hex: match[3]!,
  }));
}

describe('PDF Arabic in Cairo', () => {
  it('embeds the Cairo PDF faces for Arabic, never Amiri', async () => {
    const requested: string[] = [];
    const realFetch = globalThis.fetch;
    globalThis.fetch = (async (input: RequestInfo | URL) => {
      const path = String(input);
      requested.push(path);
      return new Response(readFileSync(`public${path}`));
    }) as typeof fetch;
    try {
      const item = textItem(false);
      const element = item.data.elements[0];
      if (element!.type !== 'text') throw new Error('fixture is not text');
      element!.content = 'جرّب اللذّة ٥٠٪';
      await exportSingleLabelsPdf([item], { settings: DEFAULT_SETTINGS });
      expect(requested.some((path) => /\/fonts\/Cairo-(Regular|Bold)-PDF\.ttf$/.test(path))).toBe(
        true,
      );
      expect(requested.some((path) => path.includes('Amiri'))).toBe(false);
    } finally {
      globalThis.fetch = realFetch;
    }
  });

  it('shears the upright Cairo face for italic text', () => {
    expect(pdfFontFileFor('cairo', 400, true)).toBeNull();
    expect(pdfFontFileFor('cairo', 700, true)).toBeNull();
    const { doc, trace } = drawTraced('cairo', true);
    expect(trace.filter((entry) => entry !== 'measure')).toEqual([
      'Cairo/normal -> Cairo-Regular-PDF.ttf',
    ]);
    const m = cmMatrix(doc);
    expect(m).not.toBeNull();
    expect(m![2]).toBe(0.25);
  });

  it('draws a mark at its anchor over the glyph jsPDF placed', () => {
    bindPdfBidiEngine(jsPDF);
    const doc = makeDoc();
    registerFacesFromDisk(doc, 'cairo');
    drawLabel(doc, arabicLabel('جرّب'), 0, 0);

    const [word, mark, ...rest] = textObjects(doc);
    expect(rest).toEqual([]);
    expect(word!.hex).toHaveLength(12);
    expect(mark!.hex).toHaveLength(4);

    // Drawn left to right the word is beh, reh, jeem; the shadda sits on reh.
    doc.setFont('Cairo', 'normal');
    doc.setFontSize(24);
    const em = ptToMm(24);
    expect(mark!.x).toBeCloseTo(word!.x + doc.getTextWidth('\ufe8f') + 0.036 * em, 3);
    expect(mark!.y).toBeCloseTo(word!.y - 0.161 * em, 3);
  });

  it('maps shaped glyphs back to their letters in the ToUnicode CMap', () => {
    bindPdfBidiEngine(jsPDF);
    const doc = makeDoc();
    registerFacesFromDisk(doc, 'cairo');
    drawLabel(doc, arabicLabel('إلى كسرنا'), 0, 0);

    const toUnicode = new Map(
      [...doc.output().matchAll(/^<([0-9a-f]{4})><((?:[0-9a-f]{4})+)>$/gm)].map(
        ([, glyph, hex]) => [
          glyph,
          String.fromCharCode(...hex!.match(/.{4}/g)!.map((unit) => parseInt(unit, 16))),
        ],
      ),
    );
    doc.setFont('Cairo', 'normal');
    const glyphOf = (code: number): string =>
      doc.getFont().metadata.characterToGlyph(code).toString(16).padStart(4, '0');
    // Cairo draws lam + alef maksura and seen + reh as one ligature glyph each.
    expect(toUnicode.get(glyphOf(0xfc43))).toBe('لى');
    expect(toUnicode.get(glyphOf(0xfd2a))).toBe('سر');

    // A reader keeps each glyph's letters together and reverses RTL glyph order.
    const [line, ...rest] = textObjects(doc);
    expect(rest).toEqual([]);
    const glyphs = line!.hex.match(/.{4}/g)!;
    expect(
      glyphs
        .map((glyph) => toUnicode.get(glyph))
        .reverse()
        .join(''),
    ).toBe('إلى كسرنا');
  });
});

describe('PDF text placement', () => {
  it("draws each face's baseline where its CSS line box does", () => {
    for (const token of ['oswald', 'cairo', 'archivo'] as const) {
      const doc = makeDoc();
      registerFacesFromDisk(doc, token);
      drawLabel(doc, italicLabel(token, false), 0, 0);
      const td = pageContent(doc).match(/^(\S+) (\S+) Td$/m);
      expect(td).not.toBeNull();
      const baselineMm = 100 - Number(td![2]) / doc.internal.scaleFactor;
      const emMm = ptToMm(24);
      const { ascent, descent } = getFont(token);
      expect(baselineMm).toBeCloseTo(
        (20 - emMm * 1.2) / 2 + (emMm * (1.2 + ascent - descent)) / 2,
        3,
      );
    }
  });

  it('draws rotated text inside its rotation, as SVG and the canvas do', () => {
    const doc = makeDoc();
    registerFacesFromDisk(doc, 'cairo');
    const label = italicLabel('cairo', false);
    const text = label.primitives[0] as ResolvedTextPrimitive;
    label.primitives[0] = {
      ...text,
      frame: { ...text.frame, rotationDeg: -2 },
    };
    drawLabel(doc, label, 0, 0);

    const m = cmMatrix(doc);
    expect(m).not.toBeNull();
    const rad = (2 * Math.PI) / 180;
    expect(m![0]).toBeCloseTo(Math.cos(rad), 9);
    expect(m![1]).toBeCloseTo(Math.sin(rad), 9);
    const content = pageContent(doc);
    const cm = content.search(/ cm$/m);
    const bt = content.indexOf('BT', cm);
    expect(bt).toBeGreaterThan(cm);
    expect(bt).toBeLessThan(content.indexOf('\nQ', cm));
  });

  it("cuts mitred joins off at the canvas's limit for the whole label", () => {
    const doc = makeDoc();
    registerFacesFromDisk(doc, 'cairo');
    const label = italicLabel('cairo', false);
    label.primitives[0] = {
      ...(label.primitives[0] as ResolvedTextPrimitive),
      stroke: { color: '#ffffff', widthMm: 0.8 },
    };
    drawLabel(doc, label, 0, 0);
    const content = pageContent(doc);
    const limit = content.search(/^4(\.0*)? M$/m);
    expect(limit).toBeGreaterThan(content.indexOf('q'));
    expect(limit).toBeLessThan(content.search(/^1 Tr$/m));
  });
});

function styledText(overrides: Partial<ResolvedTextPrimitive>): ResolvedLabel {
  const label = italicLabel('inter', false);
  label.primitives[0] = {
    ...(label.primitives[0] as ResolvedTextPrimitive),
    ...overrides,
  };
  return label;
}

/** Operands of every `op` in the page, in stream order. */
function operands(doc: jsPDF, op: string): number[][] {
  return [...pageContent(doc).matchAll(new RegExp(`^(.+) ${op}$`, 'gm'))].map(([, args]) =>
    args!.split(' ').map(Number),
  );
}

/** Each stroked rule in mm from the top-left, with the line width it drew at. */
function rules(doc: jsPDF): Array<{ widthMm: number; yMm: number }> {
  const k = doc.internal.scaleFactor;
  const height = doc.internal.pageSize.getHeight();
  let widthMm = 0;
  const out: Array<{ widthMm: number; yMm: number }> = [];
  for (const line of pageContent(doc).split('\n')) {
    const w = line.match(/^(\S+) w$/);
    if (w) widthMm = Number(w[1]) / k;
    const m = line.match(/^\S+ (\S+) m$/);
    if (m) out.push({ widthMm, yMm: height - Number(m[1]) / k });
  }
  return out;
}

function baselinesMm(doc: jsPDF): number[] {
  const k = doc.internal.scaleFactor;
  const height = doc.internal.pageSize.getHeight();
  return operands(doc, 'Td').map(([, y]) => height - y! / k);
}

describe('PDF text tracking and decorations', () => {
  const { ascent } = getFont('inter');

  it("tracks a scaled run by the element's em, as CSS and SVG inherit it", () => {
    const doc = makeDoc();
    registerFacesFromDisk(doc, 'inter');
    drawLabel(
      doc,
      styledText({
        letterSpacing: 100,
        lines: [
          {
            runs: [
              { text: '72', scale: 1, riseP: 0 },
              { text: '50', scale: 0.55, riseP: 6 },
            ],
            widthMm: 20,
          },
        ],
      }),
      0,
      0,
    );
    const k = doc.internal.scaleFactor;
    const tracking = operands(doc, 'Tc').map(([tc]) => tc! / k);
    expect(tracking).toHaveLength(2);
    for (const value of tracking) expect(value).toBeCloseTo(ptToMm(24) * 0.1, 6);

    const [first, second] = operands(doc, 'Td').map(([x]) => x! / k);
    doc.setFont('Inter', 'normal');
    doc.setFontSize(24);
    const advance = doc.getTextWidth('72') + ptToMm(24) * 0.1 * 2;
    expect(second! - first!).toBeCloseTo(advance, 4);
  });

  it('strikes each run a tenth of its em thick, a third of its ascent up', () => {
    const doc = makeDoc();
    registerFacesFromDisk(doc, 'inter');
    drawLabel(
      doc,
      styledText({
        lines: [
          {
            runs: [
              { text: '69', scale: 1, riseP: 0, strikethrough: true },
              { text: '99', scale: 0.5, riseP: 6, strikethrough: true },
            ],
            widthMm: 20,
          },
        ],
      }),
      0,
      0,
    );
    const baselines = baselinesMm(doc);
    const strikes = rules(doc);
    expect(strikes).toHaveLength(2);
    [1, 0.5].forEach((scale, index) => {
      const emMm = ptToMm(24 * scale);
      expect(strikes[index]!.widthMm).toBeCloseTo(emMm * 0.1, 6);
      expect(baselines[index]! - strikes[index]!.yMm).toBeCloseTo((emMm * ascent) / 3, 6);
    });
  });

  it('underlines a line a tenth of an em thick, a tenth of an em down', () => {
    const doc = makeDoc();
    registerFacesFromDisk(doc, 'inter');
    drawLabel(doc, styledText({ underline: true }), 0, 0);
    const [baseline] = baselinesMm(doc);
    const [underline] = rules(doc);
    const emMm = ptToMm(24);
    expect(underline!.widthMm).toBeCloseTo(emMm * 0.1, 6);
    expect(underline!.yMm - baseline!).toBeCloseTo(emMm * 0.1, 6);
  });
});

describe('PDF barcode caption', () => {
  it('tracks the digits by 0.12em and centres the tracked row, as the canvas and SVG do', () => {
    const doc = makeDoc();
    registerFacesFromDisk(doc, 'inter');
    drawLabel(
      doc,
      {
        widthMm: 60,
        heightMm: 40,
        background: { fill: '#ffffff' },
        primitives: [
          {
            kind: 'modules',
            elementId: 'code',
            frame: { xMm: 5, yMm: 5, wMm: 50, hMm: 30 },
            rects: [{ xMm: 10, yMm: 5, wMm: 0.5, hMm: 20 }],
            color: '#000000',
            opacity: 1,
            caption: {
              text: '6221031492105',
              yMm: 26,
              sizePt: 9.6,
              fontToken: 'inter',
            },
          },
        ],
        warnings: [],
      },
      0,
      0,
    );
    const k = doc.internal.scaleFactor;
    const trackingMm = ptToMm(9.6) * 0.12;
    const tracking = operands(doc, 'Tc').map(([tc]) => tc! / k);
    expect(tracking).toHaveLength(1);
    expect(tracking[0]).toBeCloseTo(trackingMm, 6);

    doc.setFont('Inter', 'normal');
    doc.setFontSize(9.6);
    const rowMm = doc.getTextWidth('6221031492105') + trackingMm * 13;
    const [x] = operands(doc, 'Td')[0]!;
    expect(x! / k).toBeCloseTo(30 - rowMm / 2, 4);
  });
});

describe('PDF punch hole guide', () => {
  it('knocks the artwork back under a translucent white disc in a dark dashed ring', () => {
    const doc = makeDoc();
    const trace: string[] = [];
    const host = doc as unknown as {
      setGState: (state: { opacity?: number | undefined }) => jsPDF;
    };
    const setGState = host.setGState.bind(doc);
    host.setGState = (state) => {
      trace.push(`opacity ${state.opacity}`);
      return setGState(state);
    };
    for (const method of ['setFillColor', 'setDrawColor', 'circle'] as const) {
      const original = (doc[method] as (...args: unknown[]) => jsPDF).bind(doc);
      (doc as unknown as Record<string, unknown>)[method] = (...args: unknown[]) => {
        trace.push(`${method} ${args.join(',')}`);
        return original(...args);
      };
    }
    drawLabel(
      doc,
      {
        ...boxLabel({
          fill: '#0055ff',
          frame: { xMm: 0, yMm: 0, wMm: 60, hMm: 40 },
        }),
        punchHole: { diameterMm: 5, offsetMm: 6, align: 'center' },
      },
      0,
      0,
    );

    const hole = trace.slice(trace.indexOf('setFillColor 0,85,255') + 1);
    expect(hole).toEqual([
      'setFillColor 255,255,255',
      'opacity 0.7',
      'circle 30,6,2.5,F',
      'setDrawColor 17,20,24',
      'opacity 0.45',
      'circle 30,6,2.5,S',
      'opacity 1',
    ]);
  });
});

describe('PDF fold line guide', () => {
  it('draws the fold as a translucent near-black dashed line like the canvas', () => {
    const doc = makeDoc();
    const trace: string[] = [];
    const host = doc as unknown as {
      setGState: (state: { opacity?: number | undefined }) => jsPDF;
    };
    const setGState = host.setGState.bind(doc);
    host.setGState = (state) => {
      trace.push(`opacity ${state.opacity}`);
      return setGState(state);
    };
    for (const method of ['setDrawColor', 'line'] as const) {
      const original = (doc[method] as (...args: unknown[]) => jsPDF).bind(doc);
      (doc as unknown as Record<string, unknown>)[method] = (...args: unknown[]) => {
        trace.push(`${method} ${args.join(',')}`);
        return original(...args);
      };
    }
    drawLabel(
      doc,
      {
        ...boxLabel({
          fill: '#0055ff',
          frame: { xMm: 0, yMm: 0, wMm: 60, hMm: 40 },
        }),
        foldLine: true,
      },
      0,
      0,
    );

    expect(trace).toEqual([
      'setDrawColor 17,20,24',
      'opacity 0.35',
      'line 30,0,30,40',
      'opacity 1',
    ]);
    expect(pageContent(doc)).toMatch(/^\[4\.25\d* 2\.83\d*\] 0\.? d$/m);
  });
});

describe('PDF showWhen rules', () => {
  const data: LabelData = {
    name: 'Promo tag',
    templateId: null,
    size: { widthMm: 60, heightMm: 40, sizeId: null },
    productId: 'p1',
    background: { fill: '#ffffff' },
    elements: [
      {
        id: 'burst',
        type: 'shape',
        shape: 'starburst',
        fill: '#e11d48',
        frame: { xMm: 5, yMm: 5, wMm: 20, hMm: 20 },
        showWhen: { when: 'onSale' },
      },
      {
        id: 'offer',
        type: 'text',
        content: 'OFFER',
        frame: { xMm: 30, yMm: 5, wMm: 25, hMm: 10 },
        style: { ...DEFAULT_TEXT_STYLE },
        showWhen: { when: 'has', field: 'oldPrice' },
      },
    ],
  };
  const regular: Product = { id: 'p1', name: 'Tea', price: 500 };
  const sale: Product = { ...regular, oldPrice: 900 };

  async function drawnFor(product: Product) {
    const [resolved] = await resolveLabelsForExport([{ data, product }], DEFAULT_SETTINGS);
    const doc = makeDoc();
    drawLabel(doc, resolved!, 0, 0);
    return { resolved, content: pageContent(doc) };
  }

  it('draws no starburst fill or text for a product the rules exclude', async () => {
    const { resolved, content } = await drawnFor(regular);
    expect(resolved!.primitives).toEqual([]);
    expect(content).not.toMatch(/^0\.88 0\.11 0\.28 rg$/m);
    expect(content).not.toContain('(OFFER) Tj');
  });

  it('draws both for a product on sale', async () => {
    const { resolved, content } = await drawnFor(sale);
    expect(resolved!.primitives.map((primitive) => primitive.elementId)).toEqual([
      'burst',
      'offer',
    ]);
    expect(content).toMatch(/^0\.88 0\.11 0\.28 rg$/m);
    expect(content).toContain('(OFFER) Tj');
  });
});

describe('label printer PDF', () => {
  const actual = { rotation: 'auto', scaling: 'actual' } as const;

  it('gives each label a page the size of the roll, turned to its feed', async () => {
    const blob = await exportLabelPrinterPdf(
      [shapeOnlyItem(90, 29), shapeOnlyItem(90, 29)],
      findLabelStock('dk-11201')!,
      actual,
      { settings: DEFAULT_SETTINGS },
    );
    const pages = await pdfPageSizesMm(blob);
    expect(pages).toHaveLength(2);
    for (const [width, height] of pages) {
      expect(width).toBeCloseTo(29, 3);
      expect(height).toBeCloseTo(90, 3);
    }
  });

  it("cuts continuous tape to each design's own length", async () => {
    const blob = await exportLabelPrinterPdf(
      [shapeOnlyItem(60, 30), shapeOnlyItem(60, 45)],
      findLabelStock('dk-22205')!,
      actual,
      { settings: DEFAULT_SETTINGS },
    );
    const pages = await pdfPageSizesMm(blob);
    expect(pages.map(([, height]) => Number(height.toFixed(3)))).toEqual([36, 51]);
    expect(pages.every(([width]) => Math.abs(width - 62) < 1e-3)).toBe(true);
  });

  it('draws the design through the same transform the preview uses', () => {
    const stock = findLabelStock('dk-11201')!;
    const label = resolveLabel(shapeOnlyItem(90, 29).data, null, {
      settings: DEFAULT_SETTINGS,
    });
    const placement = placeLabel(stock, label, actual);
    const doc = new jsPDF({
      unit: 'mm',
      format: [placement.pageWidthMm, placement.pageHeightMm],
      orientation: 'portrait',
    });
    drawLabelPage(doc, label, placement);

    const m = cmMatrix(doc);
    expect(m).not.toBeNull();
    const [a, b, c, d, e, f] = m!;
    const k = doc.internal.scaleFactor;
    const height = placement.pageHeightMm;
    for (const [x, y] of [
      [0, 0],
      [90, 0],
      [0, 29],
      [45, 14.5],
    ]) {
      const px = x! * k;
      const py = (height - y!) * k;
      const onPage = {
        xMm: (a! * px + c! * py + e!) / k,
        yMm: height - (b! * px + d! * py + f!) / k,
      };
      const expected = applyAffine(placement.transform, x!, y!);
      expect(onPage.xMm).toBeCloseTo(expected.xMm, 3);
      expect(onPage.yMm).toBeCloseTo(expected.yMm, 3);
    }
  });

  it('puts the preview and the PDF on the same placement maths', () => {
    // The stage builds a CSS matrix and the PDF builds its own cm matrix. Map
    // the design's corners through both and they must land on the same spot of
    // the same label, or what someone approves is not what prints.
    const zoom = 0.6;
    for (const [id, design] of [
      ['dk-11201', { widthMm: 90, heightMm: 29 }],
      ['dk-11218', { widthMm: 30, heightMm: 18 }],
      ['dk-11209', { widthMm: 40, heightMm: 20 }],
    ] as const) {
      for (const scaling of ['actual', 'label', 'printable'] as const) {
        const where = `${id} ${scaling}`;
        const placement = placeLabel(findLabelStock(id)!, design, {
          rotation: 'auto',
          scaling,
        });

        const css = previewDesignTransform(placement, zoom);
        const matrix = css.match(/^matrix\((.+)\)$/);
        expect(matrix, where).not.toBeNull();
        const [ca, cb, cc, cd, ce, cf] = matrix![1]!.split(', ').map(Number);

        const doc = new jsPDF({
          unit: 'mm',
          format: [placement.pageWidthMm, placement.pageHeightMm],
          orientation: placement.pageWidthMm > placement.pageHeightMm ? 'landscape' : 'portrait',
        });
        const label = resolveLabel(shapeOnlyItem(design.widthMm, design.heightMm).data, null, {
          settings: DEFAULT_SETTINGS,
        });
        drawLabelPage(doc, label, placement);
        const k = doc.internal.scaleFactor;
        const pdf = cmMatrix(doc) ?? [1, 0, 0, 1, 0, 0];

        for (const [x, y] of [
          [0, 0],
          [design.widthMm, 0],
          [0, design.heightMm],
          [design.widthMm, design.heightMm],
        ]) {
          // The preview canvas is already drawn at `zoom`, so the design's own
          // pixels go through the CSS matrix; divide back out to page mm.
          const scaled = MM_TO_PX * zoom;
          const preview = {
            xMm: (ca! * x! * scaled + cc! * y! * scaled + ce!) / scaled,
            yMm: (cb! * x! * scaled + cd! * y! * scaled + cf!) / scaled,
          };
          const px = x! * k;
          const py = (placement.pageHeightMm - y!) * k;
          const printed = {
            xMm: (pdf[0]! * px + pdf[2]! * py + pdf[4]!) / k,
            yMm: placement.pageHeightMm - (pdf[1]! * px + pdf[3]! * py + pdf[5]!) / k,
          };
          expect(preview.xMm, where).toBeCloseTo(printed.xMm, 6);
          expect(preview.yMm, where).toBeCloseTo(printed.yMm, 6);
        }
      }
    }
  });

  it('adds a transform only when the design moves on its page', () => {
    const doc = makeDoc();
    const label = resolveLabel(shapeOnlyItem(100, 100).data, null, {
      settings: DEFAULT_SETTINGS,
    });
    drawLabelPage(
      doc,
      label,
      placeLabel(findLabelStock('thermal-4x6in')!, label, {
        rotation: 0,
        scaling: 'actual',
      }),
    );
    expect(cmMatrix(doc)).not.toBeNull();
    const plain = makeDoc();
    drawLabelPage(plain, label, {
      pageWidthMm: 100,
      pageHeightMm: 100,
      transform: { a: 1, b: 0, c: 0, d: 1, e: 0, f: 0 },
    });
    expect(cmMatrix(plain)).toBeNull();
  });

  it('keeps the roll page when a design carries a blur-only shadow', async () => {
    const item = shapeOnlyItem(62, 29);
    const shape = item.data.elements[0] as ShapeElement;
    shape.shadow = { dxMm: 0, dyMm: 0, blurMm: 2, color: '#00000066' };
    const blob = await exportLabelPrinterPdf([item], findLabelStock('dk-11209')!, actual, {
      settings: DEFAULT_SETTINGS,
    });
    const [width, height] = (await pdfPageSizesMm(blob))[0]!;
    expect(width).toBeCloseTo(62, 3);
    expect(height).toBeCloseTo(29, 3);
  });

  it('places a rasterised shadow with the page transform, not the design origin', async () => {
    let rastered = 0;
    const [baked] = await bakeLabelShadows(
      [
        boxLabel({
          fill: '#00aa00',
          shadow: { dxMm: 0, dyMm: 0, blurMm: 2, color: '#ffcf6b' },
        }),
      ],
      async () => {
        rastered += 1;
        return TINY_PNG;
      },
    );
    expect(rastered).toBe(1);

    const placement = placeLabel(findLabelStock('dk-11209')!, baked!, actual);
    expect(isIdentityAffine(placement.transform)).toBe(false);
    const doc = new jsPDF({
      unit: 'mm',
      format: [placement.pageWidthMm, placement.pageHeightMm],
      orientation: 'landscape',
    });
    drawLabelPage(doc, baked!, placement);

    const content = pageContent(doc);
    // The baked glow is an image, and it is drawn inside the page transform,
    // so it lands on the label with the artwork rather than at the design's
    // own origin.
    const image = content.search(/^\/I\d+ Do$/m);
    expect(image).toBeGreaterThan(0);
    expect(content.indexOf(' cm')).toBeLessThan(image);
    expect(content.lastIndexOf('\nQ')).toBeGreaterThan(image);
    expect(cmMatrix(doc)).not.toBeNull();
  });

  it('shares the empty-input guard with the sheet and design exports', async () => {
    const ctx = { settings: DEFAULT_SETTINGS };
    await expect(
      exportLabelPrinterPdf([], findLabelStock('dk-11209')!, actual, ctx),
    ).rejects.toThrow('There are no labels to export');
    await expect(exportSingleLabelsPdf([], ctx)).rejects.toThrow('There are no labels to export');
    await expect(exportSheetPdf([], DEFAULT_SHEET, ctx)).rejects.toThrow(
      'There are no labels to export',
    );
  });

  it('gives every print copy its own label page', async () => {
    const item = shapeOnlyItem(62, 29);
    const blob = await exportLabelPrinterPdf(
      [item, item, item],
      findLabelStock('dk-11209')!,
      actual,
      { settings: DEFAULT_SETTINGS },
    );
    expect(await pdfPageSizesMm(blob)).toHaveLength(3);
  });
});

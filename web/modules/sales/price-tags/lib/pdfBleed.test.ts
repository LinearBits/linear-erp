import { describe, expect, it } from 'vitest';
import { inflateSync } from 'node:zlib';
import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { jsPDF } from 'jspdf';
import type {
  LabelBackground,
  LabelData,
  ResolvedLabel,
  ResolvedPrimitive,
  ResolvedRectPrimitive,
  SheetConfig,
} from '../types';
import { getSheetPreset } from '../catalog/sheetPresets';
import { LabelCanvas } from '../components/label/LabelCanvas';
import { SheetPage } from '../components/sheet/SheetPreview';
import { DEFAULT_SETTINGS, DEFAULT_SHEET } from '../store/defaults';
import { cssGradient, cssGradientOver } from './gradient';
import { resolveLabel } from './labelRender';
import { drawLabel, exportSheetPdf } from './pdfExport';
import {
  bleedArtworkFrame,
  cellOrigin,
  computeGrid,
  labelBleed,
  NO_BLEED,
  planSheet,
  sheetBleedMm,
  slotRect,
  type LabelBleed,
  type SheetGrid,
} from './sheetMath';
import { MM_TO_PX } from './units';

const PAPER: SheetConfig = {
  ...DEFAULT_SHEET,
  marginMm: { top: 10, right: 10, bottom: 10, left: 10 },
  gutterMm: { x: 0, y: 0 },
  cropMarks: true,
  cutLines: false,
  bleedMm: 3,
  centerOnPage: false,
};

const square = (widthMm = 50, heightMm = 30, radiusMm?: number) => ({
  widthMm,
  heightMm,
  background: { fill: '#e11d48', radiusMm },
});

const uniform = (mm: number): LabelBleed => ({
  left: mm,
  top: mm,
  right: mm,
  bottom: mm,
});

function bleedsOf(
  sheet: SheetConfig,
  label = square(),
  count = 12,
): { grid: SheetGrid; bleeds: LabelBleed[] } {
  const preset = getSheetPreset(sheet.presetId);
  const plan = planSheet(sheet, label.widthMm, label.heightMm, count, preset);
  return {
    grid: plan.grid,
    bleeds: plan.cells.map((cell) => labelBleed(plan.grid, cell, label, sheetBleedMm(sheet))),
  };
}

describe('labelBleed', () => {
  it('gives every edge the full bleed where the grid spaces for it', () => {
    const { grid, bleeds } = bleedsOf(PAPER);
    expect(grid.gutterXMm).toBe(6);
    expect(bleeds.every((bleed) => bleed.left === 3)).toBe(true);
    expect(bleeds).toEqual(bleeds.map(() => uniform(3)));
  });

  it('gives none without crop marks, a bleed or square corners', () => {
    expect(bleedsOf({ ...PAPER, cropMarks: false }).bleeds[0]).toBe(NO_BLEED);
    expect(bleedsOf({ ...PAPER, bleedMm: 0 }).bleeds[0]).toBe(NO_BLEED);
    expect(bleedsOf({ ...PAPER, bleedMm: -2 }).bleeds[0]).toBe(NO_BLEED);
    expect(bleedsOf({ ...PAPER, bleedMm: Number.NaN }).bleeds[0]).toBe(NO_BLEED);
    expect(bleedsOf(PAPER, square(50, 30, 2)).bleeds[0]).toBe(NO_BLEED);
    // A radius too small to draw keeps the label square.
    expect(bleedsOf(PAPER, square(50, 30, 0.005)).bleeds[0]).toEqual(uniform(3));
  });

  it('stops at the page edge', () => {
    const edge = {
      ...PAPER,
      marginMm: { top: 0, right: 0, bottom: 0, left: 0 },
    };
    const { grid, bleeds } = bleedsOf(edge);
    expect(bleeds[0]).toEqual(uniform(3));

    // A nudge up and left leaves 1 mm to the paper's edge.
    const nudged = bleedsOf({ ...edge, printOffsetMm: { x: -2, y: -2.5 } });
    expect(nudged.bleeds[0]).toEqual({
      left: 1,
      top: 0.5,
      right: 3,
      bottom: 3,
    });

    // One column on a page 1 mm wider than its bleed box, nudged 2 mm right.
    const tight = bleedsOf(
      {
        ...edge,
        pageSizeId: 'CUSTOM',
        customPageWidthMm: 57,
        customPageHeightMm: 297,
        printOffsetMm: { x: 2, y: 0 },
      },
      square(),
      2,
    );
    expect(tight.grid.columns).toBe(1);
    expect(tight.bleeds[0]).toEqual({ left: 3, top: 3, right: 2, bottom: 3 });
    expect(grid.columns).toBe(3);
  });

  it('stops halfway to a neighbouring label on a label sheet', () => {
    const sheet: SheetConfig = {
      ...PAPER,
      presetId: 'a4-3x7-63x38',
    };
    const label = square(63.5, 38.1);
    const { grid, bleeds } = bleedsOf(sheet, label, 21);
    expect(grid.columns).toBe(3);
    // 2.5 mm between columns, none between rows.
    const middle = bleeds[4];
    expect(middle).toEqual({ left: 1.25, right: 1.25, top: 0, bottom: 0 });
    // Outer edges run into the sheet margin up to the full bleed.
    expect(bleeds[0]).toEqual({ left: 3, right: 1.25, top: 3, bottom: 0 });
    expect(bleeds[20]).toEqual({ left: 1.25, right: 3, top: 0, bottom: 3 });
  });

  it("counts a smaller design's room inside its cell and gives a bigger one none", () => {
    const sheet: SheetConfig = { ...PAPER, presetId: 'a4-3x7-63x38' };
    const small = bleedsOf(sheet, square(60, 36), 21).bleeds[4];
    expect(small!.left).toBeCloseTo(3, 9);
    expect(small!.top).toBeCloseTo(Math.min(3, (38.1 - 36) / 2), 9);
    const big = bleedsOf(sheet, square(66, 40), 21).bleeds[4];
    expect(big).toEqual({ left: 0, right: 0, top: 0, bottom: 0 });
  });

  it('only stops for neighbours that exist', () => {
    // One column of butted labels: no gap between rows, none needed beside.
    const grid: SheetGrid = {
      pageWidthMm: 70,
      pageHeightMm: 100,
      columns: 1,
      rows: 3,
      perPage: 3,
      cellWidthMm: 50,
      cellHeightMm: 30,
      originXMm: 10,
      originYMm: 5,
      gutterXMm: 0,
      gutterYMm: 0,
      fits: true,
    };
    const bleeds = [0, 1, 2].map((slot) => labelBleed(grid, slotRect(grid, slot), square(), 3));
    expect(bleeds).toEqual([
      { left: 3, right: 3, top: 3, bottom: 0 },
      { left: 3, right: 3, top: 0, bottom: 0 },
      { left: 3, right: 3, top: 0, bottom: 3 },
    ]);
  });
});

function ops(doc: jsPDF): string[] {
  return (doc.internal as unknown as { pages: string[][] }).pages[1]!;
}

const k = 72 / 25.4;

/** A `re` operand list back in top-down mm on a page `height` tall. */
function rectMm(op: string, height: number): number[] {
  const [x, y, w, h] = op.split(' ').map(Number);
  return [x! / k, height - y! / k, w! / k, -h! / k];
}

function bledLabel(background: LabelBackground): ResolvedLabel {
  return {
    widthMm: 50,
    heightMm: 30,
    background,
    primitives: [
      {
        kind: 'rect',
        elementId: 'overhang',
        frame: { xMm: -4, yMm: 10, wMm: 20, hMm: 5 },
        fill: '#111418',
        radiusMm: 0,
        opacity: 1,
      },
    ],
    warnings: [],
  };
}

describe('drawLabel with a sheet bleed', () => {
  const bleed = { left: 3, top: 2, right: 1.5, bottom: 0 };
  const doc = () => new jsPDF({ unit: 'mm', format: [100, 100], orientation: 'portrait' });

  it('grows the clip and the fill past the trim', () => {
    const pdf = doc();
    drawLabel(pdf, bledLabel({ fill: '#e11d48' }), 20, 30, bleed);
    const content = ops(pdf);
    const clip = content.indexOf('W');
    expect(content[clip + 1]).toBe('n');
    const grown = [17, 28, 54.5, 32];
    expect(rectMm(content[clip - 1]!, 100)).toEqual(grown.map((value) => expect.closeTo(value, 6)));
    const fill = content.indexOf('f');
    expect(rectMm(content[fill - 1]!, 100)).toEqual(grown.map((value) => expect.closeTo(value, 6)));
    // The overhanging element is drawn as before, inside the grown clip.
    expect(rectMm(content[content.lastIndexOf('f') - 1]!, 100)).toEqual(
      [16, 40, 20, 5].map((value) => expect.closeTo(value, 6)),
    );
  });

  it('keeps the border on the trim under its own clip', () => {
    const pdf = doc();
    drawLabel(
      pdf,
      bledLabel({ fill: '#ffffff', borderColor: '#111418', borderWidthMm: 1 }),
      20,
      30,
      bleed,
    );
    const content = ops(pdf);
    const stroke = content.indexOf('S');
    const q = content.lastIndexOf('q', stroke);
    expect(q).toBeGreaterThan(content.indexOf('W'));
    expect(content[q + 2]).toBe('W');
    expect(content[q + 3]).toBe('n');
    const trim = [20, 30, 50, 30].map((value) => expect.closeTo(value, 6));
    expect(rectMm(content[q + 1]!, 100)).toEqual(trim);
    expect(rectMm(content[stroke - 1]!, 100)).toEqual(trim);
    expect(content[stroke + 1]).toBe('Q');
  });

  it("carries a gradient into the bleed on the trim's axis", () => {
    const gradient = { from: '#ff0000', to: '#0000ff', angleDeg: 0 };
    const pdf = doc();
    drawLabel(pdf, bledLabel({ fill: '#ffffff', gradient }), 20, 30, bleed);
    const content = ops(pdf);
    const shading = content.findIndex((op) => / sh$/.test(op));
    expect(shading).toBeGreaterThan(0);
    // The shading fills the grown outline…
    const path = content
      .slice(0, shading)
      .filter((op) => op.endsWith(' re'))
      .at(-1);
    expect(rectMm(path ?? '', 100)).toEqual(
      [17, 28, 54.5, 32].map((value) => expect.closeTo(value, 6)),
    );
    // …with its axis still across the 50 mm trim, extended at both ends.
    const output = pdf.output();
    const [, x1, , x2] = output.match(/\/Coords \[(\S+) (\S+) (\S+) (\S+)\]/)?.map(Number) ?? [];
    expect(x1! / k).toBeCloseTo(20, 4);
    expect(x2! / k).toBeCloseTo(70, 4);
    expect(output).toContain('/Extend [true true]');
  });

  it('keeps a rounded label on its trim clip, as it takes no bleed', () => {
    const pdf = doc();
    const rounded: ResolvedLabel = {
      ...bledLabel({ fill: '#e11d48', radiusMm: 4 }),
    };
    drawLabel(
      pdf,
      rounded,
      20,
      30,
      labelBleed(computeGrid(PAPER, 50, 30), planSheet(PAPER, 50, 30, 1).cells[0]!, rounded, 3),
    );
    const content = ops(pdf);
    const clip = content.indexOf('W');
    expect(content.slice(0, clip).some((op) => / c$/.test(op))).toBe(true);
    expect(content.slice(0, clip).some((op) => / re$/.test(op))).toBe(false);
  });
});

/** Every content stream of a compressed PDF, inflated. */
async function pdfStreams(blob: Blob): Promise<string[]> {
  const bytes = Buffer.from(await blob.arrayBuffer());
  const streams: string[] = [];
  let at = bytes.indexOf('>>\nstream\n');
  while (at >= 0) {
    const start = at + '>>\nstream\n'.length;
    const end = bytes.indexOf('\nendstream', start);
    if (end < 0) break;
    try {
      streams.push(inflateSync(bytes.subarray(start, end)).toString('latin1'));
    } catch {
      // Not a Flate stream.
    }
    at = bytes.indexOf('>>\nstream\n', end);
  }
  return streams;
}

describe('sheet PDF bleed', () => {
  const data: LabelData = {
    name: 'Bleed',
    templateId: null,
    size: { widthMm: 50, heightMm: 30, sizeId: null },
    productId: null,
    background: { fill: '#e11d48' },
    elements: [
      {
        id: 'band',
        type: 'shape',
        shape: 'rect',
        fill: '#111418',
        frame: { xMm: 0, yMm: 0, wMm: 50, hMm: 8 },
      },
    ],
  };
  const items = [
    { data, product: null },
    { data, product: null },
  ];

  /** The first clip rectangle of each label drawn on page one, in mm. */
  async function labelClips(sheet: SheetConfig): Promise<number[][]> {
    const [page] = (
      await pdfStreams(await exportSheetPdf(items, sheet, { settings: DEFAULT_SETTINGS }))
    ).filter((stream) => stream.includes(' re'));
    const lines = page!.split('\n');
    return lines
      .filter((line, index) => lines[index + 1] === 'W' && line.endsWith(' re'))
      .map((line) => rectMm(line, 297));
  }

  it("prints each label's background into its clamped bleed", async () => {
    const clips = await labelClips({ ...PAPER, printOffsetMm: { x: 0, y: 0 } });
    const plan = planSheet(PAPER, 50, 30, 2);
    expect(clips).toHaveLength(2);
    clips.forEach((clip, index) => {
      const origin = cellOrigin(plan.cells[index]!, 50, 30);
      expect(clip).toEqual(
        [origin.xMm - 3, origin.yMm - 3, 56, 36].map((value) => expect.closeTo(value, 4)),
      );
    });
  });

  it('keeps the trim when the sheet has no crop marks', async () => {
    const plain = { ...PAPER, cropMarks: false };
    const clips = await labelClips(plain);
    const plan = planSheet(plain, 50, 30, 2);
    clips.forEach((clip, index) => {
      const origin = cellOrigin(plan.cells[index]!, 50, 30);
      expect(clip).toEqual(
        [origin.xMm, origin.yMm, 50, 30].map((value) => expect.closeTo(value, 4)),
      );
    });
  });
});

describe('sheet preview bleed', () => {
  const scale = 2;
  const px = (mm: number) => mm * MM_TO_PX * scale;
  const resolved = bledLabel({ fill: '#e11d48' });
  const render = (bleed?: LabelBleed, background = resolved.background) =>
    renderToStaticMarkup(
      createElement(LabelCanvas, {
        resolved: { ...resolved, background },
        scale,
        bleed,
      }),
    );

  it('paints the background over the bleed box and clips the artwork there', () => {
    const html = render({ left: 3, top: 2, right: 1.5, bottom: 0 });
    const root = html.match(/^<div class="label-canvas" style="([^"]*)"/)?.[1];
    expect(root).not.toContain('background');
    expect(root).toContain('overflow:visible');
    expect(root).toContain(`clip-path:inset(${-px(2)}px ${-px(1.5)}px 0px ${-px(3)}px)`);
    const layer = html.match(
      /<div aria-hidden="true" class="label-canvas__bleed" style="([^"]*)"/,
    )?.[1];
    expect(layer).toContain(`left:${-px(3)}px`);
    expect(layer).toContain(`top:${-px(2)}px`);
    expect(layer).toContain(`width:${px(54.5)}px`);
    expect(layer).toContain(`height:${px(32)}px`);
    expect(layer).toContain('background-color:#e11d48');
    // The bleed layer lies under every primitive.
    expect(html.indexOf('label-canvas__bleed')).toBeLessThan(html.indexOf('<svg'));
  });

  it('stays clipped to the trim without a bleed', () => {
    for (const html of [render(), render(NO_BLEED)]) {
      expect(html).not.toContain('label-canvas__bleed');
      expect(html).not.toContain('clip-path');
      expect(html).toMatch(
        /^<div class="label-canvas" style="[^"]*background-color:#e11d48;[^"]*overflow:hidden/,
      );
    }
  });

  it("extends a gradient past the trim on the trim's axis", () => {
    const gradient = { from: '#ff0000', to: '#0000ff', angleDeg: 0 };
    const html = render(uniform(2), { fill: '#ffffff', gradient });
    expect(html).toContain(
      `background-image:${cssGradientOver(
        gradient,
        { xMm: 0, yMm: 0, wMm: 50, hMm: 30 },
        { xMm: -2, yMm: -2, wMm: 54, hMm: 34 },
      )}`,
    );
  });

  it("marks the cell's bleed on the sheet preview", () => {
    const sheet: SheetConfig = { ...PAPER, printOffsetMm: { x: 0, y: 0 } };
    const labelData: LabelData = {
      name: 'Bleed',
      templateId: null,
      size: { widthMm: 50, heightMm: 30, sizeId: null },
      productId: null,
      background: { fill: '#e11d48' },
      elements: [],
    };
    const items = [{ data: labelData, product: null }];
    const page = (config: SheetConfig) =>
      renderToStaticMarkup(
        createElement(SheetPage, {
          plan: planSheet(config, 50, 30, 1),
          sheet: config,
          items,
          page: 0,
          zoom: 1,
          resolveItem: (entry) =>
            resolveLabel(entry.data, entry.product, {
              settings: DEFAULT_SETTINGS,
            }),
        }),
      );
    const bled = page(sheet);
    expect(bled.match(/label-canvas__bleed/g)).toHaveLength(1);
    expect(bled).toContain(`width:${56 * MM_TO_PX}px`);
    expect(page({ ...sheet, cropMarks: false })).not.toContain('label-canvas__bleed');
  });
});

describe('cssGradientOver', () => {
  const frame = { xMm: 0, yMm: 0, wMm: 40, hMm: 20 };

  it('is the plain gradient over the frame itself', () => {
    const gradient = { from: '#fff', to: '#000', angleDeg: 30 };
    expect(cssGradientOver(gradient, frame, frame)).toBe(
      'linear-gradient(120deg, #fff 0%, #000 100%)',
    );
    expect(cssGradient(gradient)).toBe('linear-gradient(120deg, #fff, #000)');
  });

  it("places the stops where the frame's gradient starts and ends", () => {
    const box = { xMm: -2, yMm: -2, wMm: 44, hMm: 24 };
    expect(cssGradientOver({ from: '#fff', to: '#000', angleDeg: 0 }, frame, box)).toBe(
      `linear-gradient(90deg, #fff ${Math.round((2 / 44) * 100000) / 1000}%, #000 ${Math.round((42 / 44) * 100000) / 1000}%)`,
    );
    // Down the page, a box grown only at the top moves only the first stop.
    expect(
      cssGradientOver({ from: '#fff', to: '#000', angleDeg: 90 }, frame, {
        xMm: 0,
        yMm: -4,
        wMm: 40,
        hMm: 24,
      }),
    ).toBe(`linear-gradient(180deg, #fff ${Math.round((4 / 24) * 100000) / 1000}%, #000 100%)`);
  });
});

describe('full-bleed artwork under a sheet bleed', () => {
  const label = { widthMm: 50, heightMm: 30 };
  const bleed: LabelBleed = { left: 3, top: 2, right: 1.5, bottom: 0 };
  const gradient = { from: '#ff0000', to: '#0000ff', angleDeg: 0 };
  const topBand = { xMm: 0, yMm: 0, wMm: 50, hMm: 8 };
  const rect = (
    frame: ResolvedRectPrimitive['frame'],
    extra: Partial<ResolvedRectPrimitive> = {},
  ): ResolvedRectPrimitive => ({
    kind: 'rect',
    elementId: 'band',
    frame,
    fill: '#1b2a4a',
    radiusMm: 0,
    opacity: 1,
    ...extra,
  });

  it('grows a filled rectangle on each trim edge it touches', () => {
    expect(bleedArtworkFrame(rect(topBand), label, bleed)).toEqual({
      xMm: -3,
      yMm: -2,
      wMm: 54.5,
      hMm: 10,
    });
    // The bottom edge has no room to bleed into here.
    expect(bleedArtworkFrame(rect({ xMm: 0, yMm: 22, wMm: 50, hMm: 8 }), label, bleed)).toEqual({
      xMm: -3,
      yMm: 22,
      wMm: 54.5,
      hMm: 8,
    });
    // A tab on the top edge grows up only.
    expect(bleedArtworkFrame(rect({ xMm: 10, yMm: 0.004, wMm: 5, hMm: 4 }), label, bleed)).toEqual({
      xMm: 10,
      yMm: -2,
      wMm: 5,
      hMm: 6.004,
    });
    // Gradients, faded and whole-label boxes grow too.
    for (const extra of [{ fill: undefined, gradient }, { opacity: 0.5 }, { radiusMm: 0.005 }])
      expect(bleedArtworkFrame(rect(topBand, extra), label, bleed)).toEqual({
        xMm: -3,
        yMm: -2,
        wMm: 54.5,
        hMm: 10,
      });
  });

  it('leaves artwork that already reaches the bleed as it is', () => {
    const past = { xMm: -4, yMm: -3, wMm: 20, hMm: 5 };
    expect(bleedArtworkFrame(rect(past), label, bleed)).toBeNull();
    expect(bleedArtworkFrame(rect(topBand), label, NO_BLEED)).toBeNull();
  });

  it('leaves everything else as designed', () => {
    const inner = rect({ xMm: 5, yMm: 5, wMm: 20, hMm: 10 });
    const shadow = { dxMm: 0, dyMm: 1, blurMm: 0, color: '#000000' };
    const stroke = { color: '#000000', widthMm: 0.5 };
    const others: ResolvedPrimitive[] = [
      inner,
      rect({ ...topBand, rotationDeg: 90 }),
      rect(topBand, { radiusMm: 2 }),
      rect(topBand, { stroke }),
      rect(topBand, { shadow }),
      rect(topBand, { fill: undefined }),
      rect({ xMm: 50, yMm: 0, wMm: 5, hMm: 5 }),
      { ...rect(topBand), kind: 'ellipse' } as ResolvedPrimitive,
      {
        kind: 'image',
        elementId: 'photo',
        frame: topBand,
        src: 'data:image/png;base64,',
        fit: 'cover',
        radiusMm: 0,
        opacity: 1,
      },
      {
        kind: 'modules',
        elementId: 'code',
        frame: topBand,
        rects: [],
        color: '#000000',
        opacity: 1,
      },
    ];
    for (const primitive of others) expect(bleedArtworkFrame(primitive, label, bleed)).toBeNull();
  });

  it("prints a band into the bleed with its gradient on the band's axis", () => {
    const pdf = new jsPDF({
      unit: 'mm',
      format: [100, 100],
      orientation: 'portrait',
    });
    const resolved: ResolvedLabel = {
      widthMm: 50,
      heightMm: 30,
      background: { fill: '#ffffff' },
      primitives: [
        rect(topBand, { fill: undefined, gradient }),
        rect({ xMm: 0, yMm: 22, wMm: 50, hMm: 8 }, { elementId: 'foot' }),
        rect({ xMm: 0, yMm: 10, wMm: 10, hMm: 10 }, { elementId: 'chip', radiusMm: 2 }),
      ],
      warnings: [],
    };
    drawLabel(pdf, resolved, 20, 30, bleed);
    const rects = ops(pdf)
      .filter((op) => op.endsWith(' re'))
      .map((op) => rectMm(op, 100).map((value) => +value.toFixed(3)));
    // Clip, background, the gradient band and the footer band, in that order.
    expect(rects).toEqual([
      [17, 28, 54.5, 32],
      [17, 28, 54.5, 32],
      [17, 28, 54.5, 10],
      [17, 52, 54.5, 8],
    ]);
    // The rounded chip keeps its curves on the trim.
    expect(ops(pdf).some((op) => / c$/.test(op))).toBe(true);
    const [, x1, , x2] =
      pdf
        .output()
        .match(/\/Coords \[(\S+) (\S+) (\S+) (\S+)\]/)
        ?.map(Number) ?? [];
    expect(x1! / k).toBeCloseTo(20, 4);
    expect(x2! / k).toBeCloseTo(70, 4);
  });

  it('draws the band into the bleed on the sheet preview too', () => {
    const scale = 2;
    const px = (mm: number) => mm * MM_TO_PX * scale;
    const html = renderToStaticMarkup(
      createElement(LabelCanvas, {
        resolved: {
          widthMm: 50,
          heightMm: 30,
          background: { fill: '#ffffff' },
          primitives: [rect(topBand, { fill: undefined, gradient })],
          warnings: [],
        },
        scale,
        bleed,
      }),
    );
    const svg =
      /<svg style="([^"]*)"[^>]*><defs><linearGradient[^>]*x1="([^"]+)"[^>]*x2="([^"]+)"/.exec(
        html,
      );
    expect(svg).not.toBeNull();
    const [, style, x1, x2] = svg!;
    expect(style).toContain(`left:${px(-3)}px`);
    expect(style).toContain(`top:${px(-2)}px`);
    expect(style).toContain(`width:${px(54.5)}px`);
    expect(style).toContain(`height:${px(10)}px`);
    // The axis still spans the band's own 50 mm, measured from the grown edge.
    expect(Number(x1)).toBeCloseTo(px(3), 6);
    expect(Number(x2)).toBeCloseTo(px(53), 6);
    // Without a bleed the band keeps its frame.
    const plain = renderToStaticMarkup(
      createElement(LabelCanvas, {
        resolved: {
          widthMm: 50,
          heightMm: 30,
          background: { fill: '#ffffff' },
          primitives: [rect(topBand)],
          warnings: [],
        },
        scale,
      }),
    );
    expect(plain).toContain(`width:${px(50)}px;height:${px(8)}px`);
  });
});

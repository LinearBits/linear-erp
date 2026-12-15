import { describe, expect, it } from 'vitest';
import { findLabelStock, type LabelStock } from '../catalog/labelPrinters';
import type { ResolvedLabel, ResolvedModulesPrimitive, ResolvedTextPrimitive } from '../types';
import {
  applyAffine,
  contentBoundsMm,
  contentOutsidePrintable,
  isIdentityAffine,
  placeLabel,
  type LabelPlacementOptions,
} from './labelPrinterLayout';

const ACTUAL: LabelPlacementOptions = { rotation: 'auto', scaling: 'actual' };

function stock(id: string): LabelStock {
  const found = findLabelStock(id);
  expect(found, `missing stock ${id}`).not.toBeNull();
  return found!;
}

function point(
  placement: ReturnType<typeof placeLabel>,
  xMm: number,
  yMm: number,
): [number, number] {
  const mapped = applyAffine(placement.transform, xMm, yMm);
  return [mapped.xMm, mapped.yMm];
}

function expectPoint(actual: [number, number], expected: [number, number]) {
  expect(actual[0]).toBeCloseTo(expected[0], 6);
  expect(actual[1]).toBeCloseTo(expected[1], 6);
}

describe('placeLabel on cut labels', () => {
  it('prints a design made for the roll exactly as drawn', () => {
    const placement = placeLabel(stock('dk-11209'), { widthMm: 62, heightMm: 29 }, ACTUAL);
    expect(placement.pageWidthMm).toBe(62);
    expect(placement.pageHeightMm).toBe(29);
    expect(placement.rotationDeg).toBe(0);
    expect(isIdentityAffine(placement.transform)).toBe(true);
    expect(placement.printableRect).toEqual({
      xMm: 1.5,
      yMm: 3,
      wMm: 59,
      hMm: 23,
    });
  });

  it('turns a landscape design onto a roll that feeds it lengthwise', () => {
    const placement = placeLabel(stock('dk-11201'), { widthMm: 90, heightMm: 29 }, ACTUAL);
    expect(placement.rotationDeg).toBe(90);
    expect([placement.pageWidthMm, placement.pageHeightMm]).toEqual([29, 90]);
    expectPoint(point(placement, 0, 0), [29, 0]);
    expectPoint(point(placement, 0, 29), [0, 0]);
    expectPoint(point(placement, 90, 29), [0, 90]);
    expect(Object.is(placement.transform.a, -0)).toBe(false);
  });

  it('follows an explicit rotation', () => {
    const upsideDown = placeLabel(
      stock('dk-11209'),
      { widthMm: 62, heightMm: 29 },
      {
        rotation: 180,
        scaling: 'actual',
      },
    );
    expectPoint(point(upsideDown, 0, 0), [62, 29]);
    const anticlockwise = placeLabel(
      stock('dk-11201'),
      { widthMm: 90, heightMm: 29 },
      {
        rotation: 270,
        scaling: 'actual',
      },
    );
    expectPoint(point(anticlockwise, 0, 0), [0, 90]);
    expectPoint(point(anticlockwise, 90, 0), [0, 0]);
  });

  it('keeps a design upright when it already fits', () => {
    expect(placeLabel(stock('dk-11209'), { widthMm: 20, heightMm: 20 }, ACTUAL).rotationDeg).toBe(
      0,
    );
  });

  it('centres an actual-size design on the label', () => {
    const placement = placeLabel(stock('dk-11209'), { widthMm: 40, heightMm: 20 }, ACTUAL);
    expect(placement.designRect).toEqual({
      xMm: 11,
      yMm: 4.5,
      wMm: 40,
      hMm: 20,
    });
    expectPoint(point(placement, 0, 0), [11, 4.5]);
  });

  it('fits to the label edges or inside the printable area', () => {
    const toLabel = placeLabel(
      stock('dk-11209'),
      { widthMm: 60, heightMm: 30 },
      {
        rotation: 'auto',
        scaling: 'label',
      },
    );
    expect(toLabel.scale).toBeCloseTo(29 / 30, 6);
    expect(toLabel.designRect.hMm).toBeCloseTo(29, 6);

    const toPrintable = placeLabel(
      stock('dk-11209'),
      { widthMm: 62, heightMm: 29 },
      {
        rotation: 'auto',
        scaling: 'printable',
      },
    );
    expect(toPrintable.scale).toBeCloseTo(23 / 29, 6);
    const { designRect, printableRect } = toPrintable;
    expect(designRect.xMm).toBeGreaterThanOrEqual(printableRect.xMm - 1e-9);
    expect(designRect.yMm).toBeCloseTo(printableRect.yMm, 6);
    expect(designRect.hMm).toBeCloseTo(printableRect.hMm, 6);
  });

  it('turns a design when that lets a fit print it larger', () => {
    const placement = placeLabel(
      stock('dk-11209'),
      { widthMm: 10, heightMm: 20 },
      {
        rotation: 'auto',
        scaling: 'label',
      },
    );
    expect(placement.rotationDeg).toBe(90);
    expect(placement.scale).toBeCloseTo(2.9, 6);
  });
});

describe('placeLabel on round labels', () => {
  // DK-11218 is Ø 24 mm with a 2 mm rim the print head cannot reach.
  const round = () => stock('dk-11218');

  it('fits a design inside the circle, not its bounding square', () => {
    const placement = placeLabel(
      round(),
      { widthMm: 20, heightMm: 20 },
      { rotation: 'auto', scaling: 'label' },
    );
    expect(placement.round).toBe(true);
    // The largest square inside a Ø 24 mm circle has a 24 mm diagonal.
    expect(placement.designRect.wMm).toBeCloseTo(24 / Math.SQRT2, 6);
    expect(Math.hypot(placement.designRect.wMm, placement.designRect.hMm)).toBeCloseTo(24, 6);
    expect(placement.designRect.xMm + placement.designRect.wMm / 2).toBeCloseTo(12, 6);
    expect(placement.designRect.yMm + placement.designRect.hMm / 2).toBeCloseTo(12, 6);
  });

  it('keeps a print-area fit inside the printable circle', () => {
    const placement = placeLabel(
      round(),
      { widthMm: 30, heightMm: 20 },
      { rotation: 'auto', scaling: 'printable' },
    );
    const { designRect } = placement;
    expect(Math.hypot(designRect.wMm, designRect.hMm)).toBeCloseTo(20, 6);
    for (const corner of [
      [designRect.xMm, designRect.yMm],
      [designRect.xMm + designRect.wMm, designRect.yMm],
      [designRect.xMm, designRect.yMm + designRect.hMm],
      [designRect.xMm + designRect.wMm, designRect.yMm + designRect.hMm],
    ]) {
      expect(Math.hypot(corner[0]! - 12, corner[1]! - 12)).toBeLessThanOrEqual(10 + 1e-9);
    }
  });

  it('flags content that leaves the printable circle, not its square', () => {
    const placement = placeLabel(round(), { widthMm: 24, heightMm: 24 }, ACTUAL);
    const onRoundLabel = (primitives: ResolvedLabel['primitives']) => ({
      ...label(primitives),
      widthMm: 24,
      heightMm: 24,
    });
    // Inside the printable square's top-left corner, but outside its circle.
    expect(
      contentOutsidePrintable(
        onRoundLabel([barcode({ xMm: 2.5, yMm: 2.5, wMm: 4, hMm: 4 })]),
        placement,
      ),
    ).toBe(true);
    expect(
      contentOutsidePrintable(
        onRoundLabel([barcode({ xMm: 8, yMm: 8, wMm: 8, hMm: 8 })]),
        placement,
      ),
    ).toBe(false);
  });
});

describe('placeLabel on continuous tape', () => {
  it('cuts the tape to the design plus the unprinted strip at each end', () => {
    const placement = placeLabel(stock('dk-22205'), { widthMm: 60, heightMm: 30 }, ACTUAL);
    expect([placement.pageWidthMm, placement.pageHeightMm]).toEqual([62, 36]);
    expect(placement.designRect).toEqual({ xMm: 1, yMm: 3, wMm: 60, hMm: 30 });
  });

  it('turns a design that is wider than the tape but not longer', () => {
    const placement = placeLabel(stock('dk-22210'), { widthMm: 90, heightMm: 29 }, ACTUAL);
    expect(placement.rotationDeg).toBe(90);
    expect([placement.pageWidthMm, placement.pageHeightMm]).toEqual([29, 96]);
  });

  it('never turns a design just to make the tape longer', () => {
    const placement = placeLabel(
      stock('dk-22205'),
      { widthMm: 40, heightMm: 20 },
      {
        rotation: 'auto',
        scaling: 'label',
      },
    );
    expect(placement.rotationDeg).toBe(0);
    expect(placement.scale).toBeCloseTo(62 / 40, 6);
    expect(placement.pageHeightMm).toBeCloseTo(31 + 6, 6);
  });
});

function textPrimitive(patch: Partial<ResolvedTextPrimitive>): ResolvedTextPrimitive {
  return {
    kind: 'text',
    elementId: 'name',
    frame: { xMm: 0, yMm: 0, wMm: 62, hMm: 29 },
    lines: [{ runs: [{ text: 'Milk', scale: 1, riseP: 0 }], widthMm: 20 }],
    fontToken: 'inter',
    weight: 400,
    italic: false,
    sizePt: 10,
    lineHeight: 1.2,
    color: '#000000',
    align: 'center',
    valign: 'middle',
    letterSpacing: 0,
    rtl: false,
    underline: false,
    opacity: 1,
    ...patch,
  };
}

function barcode(frame: ResolvedModulesPrimitive['frame']): ResolvedModulesPrimitive {
  return {
    kind: 'modules',
    elementId: 'code',
    frame,
    rects: [],
    color: '#000',
    opacity: 1,
  };
}

function label(primitives: ResolvedLabel['primitives']): ResolvedLabel {
  return {
    widthMm: 62,
    heightMm: 29,
    background: { fill: '#fff' },
    primitives,
    warnings: [],
  };
}

describe('content bounds', () => {
  it('measures text by its aligned lines, not its frame', () => {
    const box = contentBoundsMm(label([textPrimitive({})]));
    expect(box?.xMm).toBeCloseTo(21, 6);
    expect(box?.wMm).toBeCloseTo(20, 6);
    expect(box!.yMm).toBeGreaterThan(10);
    expect(box!.yMm + box!.hMm).toBeLessThan(19);
  });

  it('ignores shapes and returns null without content', () => {
    expect(
      contentBoundsMm(
        label([
          {
            kind: 'rect',
            elementId: 'band',
            frame: { xMm: 0, yMm: 0, wMm: 62, hMm: 29 },
            fill: '#f00',
            radiusMm: 0,
            opacity: 1,
          },
        ]),
      ),
    ).toBeNull();
  });

  it('follows a rotated frame', () => {
    const box = contentBoundsMm(
      label([barcode({ xMm: 21, yMm: 4.5, wMm: 20, hMm: 20, rotationDeg: 45 })]),
    );
    expect(box!.wMm).toBeCloseTo(20 * Math.SQRT2, 6);
  });

  it("flags codes that reach the strip the printer can't reach", () => {
    const roll = stock('dk-11209');
    const design = { widthMm: 62, heightMm: 29 };
    const placement = placeLabel(roll, design, ACTUAL);
    expect(
      contentOutsidePrintable(label([barcode({ xMm: 10, yMm: 1, wMm: 30, hMm: 10 })]), placement),
    ).toBe(true);
    expect(
      contentOutsidePrintable(label([barcode({ xMm: 10, yMm: 5, wMm: 30, hMm: 10 })]), placement),
    ).toBe(false);
  });
});

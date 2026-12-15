import { describe, expect, it } from 'vitest';
import { findLabelStock, getLabelPrinter, type LabelStock } from '../../catalog/labelPrinters';
import type { LabelPlacementOptions } from '../../lib/labelPrinterLayout';
import { customLabelStock } from '../../lib/labelPrinterSetup';
import type { SheetItem } from '../../lib/sheetItems';
import {
  describePlacement,
  labelPrinterNotices,
  labelPrinterSpec,
  placeDesignSizes,
  printDialogHint,
  unprintedEdgeText,
} from './labelPrinterModel';

const ACTUAL: LabelPlacementOptions = { rotation: 'auto', scaling: 'actual' };
const QL = getLabelPrinter('brother-ql')!;
const OTHER = getLabelPrinter('other')!;

function stock(id: string): LabelStock {
  return findLabelStock(id)!;
}

function item(widthMm: number, heightMm: number): SheetItem {
  return {
    data: {
      name: 'Tag',
      templateId: null,
      size: { widthMm, heightMm, sizeId: null },
      productId: null,
      background: { fill: '#fff' },
      elements: [],
    },
    product: null,
  };
}

function notices(
  roll: LabelStock,
  items: SheetItem[],
  patch: Partial<Parameters<typeof labelPrinterNotices>[0]> = {},
) {
  const scaling = patch.scaling ?? 'actual';
  return labelPrinterNotices({
    printer: QL,
    stock: roll,
    scaling,
    sizes: placeDesignSizes(items, roll, { rotation: 'auto', scaling }),
    itemCount: items.length,
    edgeDesignCount: 0,
    unboundCount: 0,
    ...patch,
  });
}

describe('placeDesignSizes', () => {
  it('places each distinct size once and counts its copies', () => {
    const sizes = placeDesignSizes(
      [item(62, 29), item(90, 29), item(62, 29)],
      stock('dk-11209'),
      ACTUAL,
    );
    expect(sizes.map((size) => [size.widthMm, size.heightMm, size.count])).toEqual([
      [62, 29, 2],
      [90, 29, 1],
    ]);
  });
});

describe('labelPrinterSpec', () => {
  it('describes a cut roll', () => {
    const roll = stock('dk-11201');
    expect(labelPrinterSpec(QL, roll, placeDesignSizes([item(90, 29)], roll, ACTUAL))).toEqual({
      printer: 'Brother QL',
      roll: 'DK-11201 · Standard address labels · 29 × 90 mm',
      page: '29 × 90 mm',
      placement: 'Actual size · turned 90°',
    });
  });

  it('gives the length range cut from continuous tape', () => {
    const roll = stock('dk-22205');
    const spec = labelPrinterSpec(
      QL,
      roll,
      placeDesignSizes([item(60, 30), item(60, 45)], roll, ACTUAL),
    );
    expect(spec.page).toBe('62 mm wide · 36–51 mm long');
    expect(spec.placement).toBe('Actual size');
  });

  it('names a scaled placement by its percentage', () => {
    const [size] = placeDesignSizes([item(60, 30)], stock('dk-11209'), {
      rotation: 'auto',
      scaling: 'label',
    });
    expect(describePlacement(size!.placement)).toBe('97%');
  });
});

describe('labelPrinterNotices', () => {
  it('stays quiet when designs match the roll', () => {
    expect(notices(stock('dk-11209'), [item(62, 29)])).toEqual([]);
  });

  it('offers a fit when designs are bigger than the label', () => {
    const [first] = notices(stock('dk-11209'), [item(100, 50)]);
    expect(first!.id).toBe('roll-overflow');
    expect(first!.tone).toBe('warning');
    expect(first!.detail).toBe(
      'A 100 × 50 mm design doesn’t fit on the 62 × 29 mm label, so its edges are cut off.',
    );
    expect(first!.actions).toEqual([{ label: 'Fit to label', patch: { scaling: 'label' } }]);
    expect(notices(stock('dk-22210'), [item(40, 35)])[0]!.detail).toContain(
      'doesn’t fit across the 29 mm tape',
    );
  });

  it('notes a blank border around smaller designs', () => {
    const [first] = notices(stock('dk-11209'), [item(40, 20)]);
    expect(first).toMatchObject({ id: 'roll-underfill', tone: 'info' });
    expect(notices(stock('dk-11209'), [item(40, 20)], { scaling: 'label' })).toEqual([]);
  });

  it('warns about content in the unprinted edge until it fits the print area', () => {
    const [edge] = notices(stock('dk-11209'), [item(62, 29)], {
      edgeDesignCount: 2,
    });
    expect(edge!.title).toBe('2 designs run into the unprinted edge');
    expect(edge!.detail).toContain('1.5 mm at the sides and 3 mm at each end');
    expect(edge!.actions[0]!.patch).toEqual({ scaling: 'printable' });
    const [fitted] = notices(stock('dk-11209'), [item(62, 29)], {
      edgeDesignCount: 1,
      scaling: 'printable',
    });
    expect(fitted!.actions).toEqual([]);
  });

  it('measures a round label by the circle, not its bounding square', () => {
    // A 20 × 20 mm design has a 28.3 mm diagonal, so it hangs off a Ø 24 mm
    // label even though it sits inside the square the page describes.
    const [tooBig] = notices(stock('dk-11218'), [item(20, 20)]);
    expect(tooBig).toMatchObject({ id: 'roll-overflow', tone: 'warning' });
    expect(tooBig!.detail).toBe(
      'A 20 × 20 mm design doesn’t fit on the Ø 24 mm label, so its corners land on the backing paper.',
    );

    // Fitting it to the label inscribes it, which is neither big nor small.
    expect(notices(stock('dk-11218'), [item(20, 20)], { scaling: 'label' })).toEqual([]);

    const [small] = notices(stock('dk-11218'), [item(10, 10)]);
    expect(small).toMatchObject({ id: 'roll-underfill', tone: 'info' });

    // A design already on the circle raises nothing at actual size.
    const side = 24 / Math.SQRT2;
    expect(notices(stock('dk-11218'), [item(side, side)])).toEqual([]);
  });

  it('passes on roll notes and mixed sizes', () => {
    const ids = notices(stock('dk-11247'), [item(103, 164), item(62, 100)]).map(
      (notice) => notice.id,
    );
    expect(ids).toEqual(expect.arrayContaining(['roll-mixed', 'roll-note']));
    expect(notices(stock('dk-22251'), [item(60, 30)]).map((notice) => notice.id)).toEqual([
      'roll-note',
    ]);
  });
});

describe('print dialog wording', () => {
  it('names the paper to pick', () => {
    expect(printDialogHint(QL, stock('dk-11209'))).toBe(
      'In the print dialog, choose your Brother QL, set Paper size to the 62 × 29 mm label (DK-11209) and Scale to 100% (Actual size). Each page prints one label.',
    );
    expect(printDialogHint(QL, stock('dk-22205'))).toContain(
      'the 62 mm continuous tape (DK-22205)',
    );
    const custom = customLabelStock(
      { kind: 'die-cut', widthMm: 40, lengthMm: 30, marginMm: 1 },
      OTHER,
    );
    expect(printDialogHint(OTHER, custom)).toContain(
      'choose your label printer, set Paper size to the 40 × 30 mm label and',
    );
  });

  it('describes the unprinted strip', () => {
    expect(unprintedEdgeText(stock('dk-11221'))).toBe('the outer 3 mm of the label');
    expect(unprintedEdgeText(stock('dk-22205'))).toBe('1.5 mm at each side of the tape');
    expect(unprintedEdgeText(stock('dymo-30252'))).toBe('up to 5.8 mm at the edges');
  });
});

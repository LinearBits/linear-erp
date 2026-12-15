import { describe, expect, it } from 'vitest';
import {
  LABEL_PRINTERS,
  LABEL_STOCK_LINES,
  OTHER_PRINTER_ID,
  describeStock,
  findLabelStock,
  formatStockSize,
  getLabelPrinter,
  printersForStock,
  stockDesignSize,
  stockForPrinter,
} from './labelPrinters';

const ALL_STOCK = LABEL_STOCK_LINES.flatMap((line) => line.stock);

function printer(id: string) {
  const found = getLabelPrinter(id);
  expect(found, `missing printer ${id}`).not.toBeNull();
  return found!;
}

describe('label stock catalog', () => {
  it('gives every roll a unique id', () => {
    const ids = ALL_STOCK.map((stock) => stock.id);
    expect(new Set(ids).size).toBe(ids.length);
  });

  it('keeps a printable area inside every roll', () => {
    for (const stock of ALL_STOCK) {
      const { top, right, bottom, left } = stock.marginsMm;
      expect(Math.min(top, right, bottom, left)).toBeGreaterThanOrEqual(0);
      expect(stock.widthMm - left - right, stock.id).toBeGreaterThan(5);
      if (stock.lengthMm !== null)
        expect(stock.lengthMm - top - bottom, stock.id).toBeGreaterThan(5);
    }
  });

  it('cuts labels to a length and leaves continuous tape open-ended', () => {
    for (const stock of ALL_STOCK) {
      if (stock.kind === 'continuous') expect(stock.lengthMm).toBeNull();
      else expect(stock.lengthMm, stock.id).toBeGreaterThan(0);
      if (stock.kind === 'round') expect(stock.lengthMm).toBe(stock.widthMm);
    }
  });

  it('offers every roll on at least one printer', () => {
    for (const stock of ALL_STOCK)
      expect(printersForStock(stock).length, stock.id).toBeGreaterThan(0);
  });

  it('measures Brother DK rolls across the tape first', () => {
    expect(findLabelStock('dk-11209')).toMatchObject({
      widthMm: 62,
      lengthMm: 29,
      marginsMm: { top: 3, right: 1.5, bottom: 3, left: 1.5 },
    });
    expect(findLabelStock('dk-11201')).toMatchObject({
      widthMm: 29,
      lengthMm: 90,
    });
  });

  it('measures the dumbbell jewellery label from its die, not the driver', () => {
    const jewellery = findLabelStock('dymo-11351');
    // The LabelWriter PPD pages it as 54.33 × 22.58 mm — two label pitches.
    expect(jewellery).toMatchObject({
      code: '11351',
      widthMm: 54,
      lengthMm: 11,
      shapedDie: true,
    });
    expect(jewellery?.note).toBeTruthy();
  });

  it("reads DYMO margins from the driver's imageable area", () => {
    const address = findLabelStock('dymo-30252');
    expect(address?.widthMm).toBeCloseTo(27.87, 2);
    expect(address?.lengthMm).toBeCloseTo(88.9, 2);
    expect(address?.marginsMm.top).toBeCloseTo(5.84, 2);
    expect(address?.marginsMm.left).toBeCloseTo(1.52, 2);
  });
});

describe('label printers', () => {
  it('references known roll lines', () => {
    const lineIds = new Set(LABEL_STOCK_LINES.map((line) => line.id));
    for (const entry of LABEL_PRINTERS) {
      expect(entry.description.length).toBeGreaterThan(0);
      for (const id of entry.lineIds) expect(lineIds.has(id)).toBe(true);
    }
  });

  it('only offers rolls the printer is wide enough for', () => {
    const ql = stockForPrinter(printer('brother-ql')).map((stock) => stock.id);
    expect(ql).toContain('dk-11209');
    expect(ql).toContain('dk-22251');
    expect(ql).not.toContain('dk-11241');
    expect(ql).not.toContain('dk-22243');

    const wide = stockForPrinter(printer('brother-ql-wide'));
    expect(wide.map((stock) => stock.id)).toEqual(
      expect.arrayContaining([...ql, 'dk-11241', 'dk-22246']),
    );
    expect(stockForPrinter(printer('thermal-2in')).every((stock) => stock.widthMm <= 60)).toBe(
      true,
    );
  });

  it('leaves the other printer to a custom roll', () => {
    expect(stockForPrinter(printer(OTHER_PRINTER_ID))).toEqual([]);
  });
});

describe('stock helpers', () => {
  it('draws cut labels long side across unless they stand upright', () => {
    expect(stockDesignSize(findLabelStock('dk-11201')!)).toEqual({
      widthMm: 90,
      heightMm: 29,
    });
    expect(stockDesignSize(findLabelStock('dk-11202')!)).toEqual({
      widthMm: 62,
      heightMm: 100,
    });
    expect(stockDesignSize(findLabelStock('dk-22205')!)).toBeNull();
  });

  it('names a roll the way its box does', () => {
    expect(describeStock(findLabelStock('dk-11209')!)).toBe(
      'DK-11209 · Small address labels · 62 × 29 mm',
    );
    expect(formatStockSize(findLabelStock('dk-11218')!)).toBe('Ø 24 mm');
    expect(formatStockSize(findLabelStock('dk-22205')!)).toBe('62 mm wide');
    expect(describeStock(findLabelStock('dk-22205')!)).toBe(
      'DK-22205 · Continuous paper tape · 62 mm wide',
    );
    expect(describeStock(findLabelStock('thermal-40x30mm')!)).toBe('Price stickers · 40 × 30 mm');
  });
});

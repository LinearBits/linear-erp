import { afterAll, beforeAll, beforeEach, describe, expect, it } from 'vitest';
import { getLabelPrinter } from '../catalog/labelPrinters';
import { MemoryStorage } from '../test/memoryStorage';
import {
  CUSTOM_STOCK_ID,
  DEFAULT_LABEL_PRINT_SETUP,
  LABEL_PRINT_SETUP_KEY,
  adoptLabelStock,
  customMarginLimitMm,
  loadLabelPrintSetup,
  normalizeLabelPrintSetup,
  resolveLabelPrinter,
  saveLabelPrintSetup,
  type LabelPrintSetup,
} from './labelPrinterSetup';
import { STORAGE_PREFIX, estimateUsageBytes } from './storage';

const setup = (patch: Partial<LabelPrintSetup>): LabelPrintSetup => ({
  ...DEFAULT_LABEL_PRINT_SETUP,
  ...patch,
});

describe('normalizeLabelPrintSetup', () => {
  it('falls back to the defaults for missing or broken data', () => {
    expect(normalizeLabelPrintSetup(undefined)).toEqual(DEFAULT_LABEL_PRINT_SETUP);
    expect(
      normalizeLabelPrintSetup({
        printerId: 'laserjet',
        stockId: 7,
        rotation: 45,
        scaling: 'stretch',
        custom: { widthMm: 'wide', kind: 'roll' },
      }),
    ).toEqual(DEFAULT_LABEL_PRINT_SETUP);
  });

  it('drops a stock id no roll answers to', () => {
    // A roll dropped from the catalogue would otherwise leave the picker
    // showing one roll while the stored setup named another.
    expect(normalizeLabelPrintSetup({ stockId: 'dk-99999' }).stockId).toBe(
      DEFAULT_LABEL_PRINT_SETUP.stockId,
    );
    expect(normalizeLabelPrintSetup({ stockId: '' }).stockId).toBe(
      DEFAULT_LABEL_PRINT_SETUP.stockId,
    );
    expect(normalizeLabelPrintSetup({ stockId: CUSTOM_STOCK_ID }).stockId).toBe(CUSTOM_STOCK_ID);
    expect(normalizeLabelPrintSetup({ stockId: 'dk-11201' }).stockId).toBe('dk-11201');
  });

  it('keeps every valid choice', () => {
    const stored: LabelPrintSetup = {
      printerId: 'dymo-labelwriter',
      stockId: 'dymo-30252',
      custom: { kind: 'continuous', widthMm: 58, lengthMm: 40, marginMm: 2 },
      rotation: 270,
      scaling: 'printable',
    };
    expect(normalizeLabelPrintSetup(JSON.parse(JSON.stringify(stored)))).toEqual(stored);
  });
});

describe('resolveLabelPrinter', () => {
  it('uses the chosen roll when the printer takes it', () => {
    const { printer, stock, stockOptions } = resolveLabelPrinter(DEFAULT_LABEL_PRINT_SETUP);
    expect(printer.id).toBe('brother-ql');
    expect(stock.id).toBe('dk-11209');
    expect(stockOptions.some((entry) => entry.id === 'dk-11241')).toBe(false);
  });

  it("falls back to the printer's first roll for one it can't take", () => {
    const resolved = resolveLabelPrinter(setup({ stockId: 'dk-11241' }));
    expect(resolved.stock.id).toBe(resolved.stockOptions[0]!.id);
  });

  it("builds a custom roll inside the printer's limits", () => {
    const { stock } = resolveLabelPrinter(
      setup({
        stockId: CUSTOM_STOCK_ID,
        custom: { kind: 'die-cut', widthMm: 90, lengthMm: 2, marginMm: 40 },
      }),
    );
    expect(stock).toMatchObject({
      id: CUSTOM_STOCK_ID,
      widthMm: 62,
      lengthMm: 10,
    });
    // A 62 × 10 mm label has no room for a 10 mm edge, so the margin is capped
    // against the shorter side and the printable area never collapses.
    expect(stock.marginsMm.left).toBe(2.5);
    expect(stock.lengthMm! - stock.marginsMm.top - stock.marginsMm.bottom).toBe(5);

    const roomy = resolveLabelPrinter(
      setup({
        stockId: CUSTOM_STOCK_ID,
        custom: { kind: 'die-cut', widthMm: 60, lengthMm: 90, marginMm: 40 },
      }),
    ).stock;
    expect(roomy.marginsMm.top).toBe(10);

    // The field offers exactly the cap the roll is built with.
    const ql = getLabelPrinter('brother-ql')!;
    expect(
      customMarginLimitMm({ kind: 'die-cut', widthMm: 62, lengthMm: 10, marginMm: 10 }, ql),
    ).toBe(2.5);
    expect(
      customMarginLimitMm({ kind: 'continuous', widthMm: 62, lengthMm: 10, marginMm: 10 }, ql),
    ).toBe(10);

    const tape = resolveLabelPrinter(
      setup({
        printerId: 'other',
        stockId: 'dk-11209',
        custom: { kind: 'continuous', widthMm: 58, lengthMm: 30, marginMm: 1 },
      }),
    ).stock;
    expect(tape).toMatchObject({
      id: CUSTOM_STOCK_ID,
      widthMm: 58,
      lengthMm: null,
    });
  });
});

describe('adoptLabelStock', () => {
  it('keeps the printer when it takes the roll', () => {
    expect(adoptLabelStock(DEFAULT_LABEL_PRINT_SETUP, 'dk-11201')).toEqual(
      setup({ stockId: 'dk-11201' }),
    );
    expect(adoptLabelStock(DEFAULT_LABEL_PRINT_SETUP, 'dk-11209')).toBe(DEFAULT_LABEL_PRINT_SETUP);
  });

  it('moves to a printer that takes the roll', () => {
    expect(adoptLabelStock(DEFAULT_LABEL_PRINT_SETUP, 'dk-11241')).toMatchObject({
      printerId: 'brother-ql-wide',
      stockId: 'dk-11241',
    });
    expect(adoptLabelStock(DEFAULT_LABEL_PRINT_SETUP, 'dymo-30334')).toMatchObject({
      printerId: 'dymo-labelwriter',
    });
  });

  it('ignores an unknown roll', () => {
    expect(adoptLabelStock(DEFAULT_LABEL_PRINT_SETUP, 'nope')).toBe(DEFAULT_LABEL_PRINT_SETUP);
  });
});

describe('remembered label printer setup', () => {
  const memory = new MemoryStorage();
  const globals = globalThis as { window?: unknown };
  const previousWindow = globals.window;

  beforeAll(() => {
    globals.window = {
      localStorage: memory,
      dispatchEvent: () => true,
      addEventListener: () => undefined,
      removeEventListener: () => undefined,
    };
  });

  afterAll(() => {
    globals.window = previousWindow;
  });

  beforeEach(() => {
    memory.clear();
    memory.failWrites = false;
  });

  it("keeps its key under the app's storage prefix", () => {
    expect(LABEL_PRINT_SETUP_KEY).toBe(`${STORAGE_PREFIX}.label-printer:v1`);
    // Unchanged, so printers already set up on a device are still found.
    expect(LABEL_PRINT_SETUP_KEY).toBe('lb.erp.price-tags.label-printer:v1');
  });

  it('round-trips a setup and counts it towards the storage meter', () => {
    const stored = setup({ printerId: 'dymo-labelwriter', rotation: 90 });
    expect(saveLabelPrintSetup(stored)).toBe(true);
    expect(loadLabelPrintSetup()).toEqual(
      normalizeLabelPrintSetup(JSON.parse(JSON.stringify(stored))),
    );
    expect(estimateUsageBytes()).toBeGreaterThan(LABEL_PRINT_SETUP_KEY.length);
  });

  it('reports a failed write without throwing', () => {
    memory.failWrites = true;
    expect(saveLabelPrintSetup(DEFAULT_LABEL_PRINT_SETUP)).toBe(false);
    expect(memory.getItem(LABEL_PRINT_SETUP_KEY)).toBeNull();
  });
});

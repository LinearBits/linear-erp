import {
  LABEL_PRINTERS,
  findLabelStock,
  getLabelPrinter,
  printersForStock,
  stockForPrinter,
  uniformMargins,
  type LabelPrinter,
  type LabelStock,
} from '../catalog/labelPrinters';
import type { Mm } from '../types';
import type { LabelPlacementOptions, LabelRotation, LabelScaling } from './labelPrinterLayout';
import { STORAGE_PREFIX, readJson, writeJson } from './storage';
import { clamp } from '@/lib/utils/clamp';

/** The printer belongs to this browser, not to a project, so it is stored per device. */
export const LABEL_PRINT_SETUP_KEY = `${STORAGE_PREFIX}.label-printer:v1`;
export const CUSTOM_STOCK_ID = 'custom';

export interface CustomStockSetup {
  kind: 'die-cut' | 'continuous';
  widthMm: Mm;
  lengthMm: Mm;
  marginMm: Mm;
}

export interface LabelPrintSetup extends LabelPlacementOptions {
  printerId: string;
  stockId: string;
  custom: CustomStockSetup;
}

export interface ResolvedLabelPrinter {
  printer: LabelPrinter;
  stock: LabelStock;
  /** The catalogue rolls this printer takes; empty means custom stock only. */
  stockOptions: LabelStock[];
}

export const DEFAULT_LABEL_PRINT_SETUP: LabelPrintSetup = {
  printerId: 'brother-ql',
  stockId: 'dk-11209',
  custom: { kind: 'die-cut', widthMm: 50, lengthMm: 30, marginMm: 1.5 },
  rotation: 'auto',
  scaling: 'actual',
};

export const CUSTOM_STOCK_LIMITS = {
  minMm: 10,
  maxLengthMm: 450,
  maxMarginMm: 10,
};

const ROTATIONS: readonly LabelRotation[] = ['auto', 0, 90, 180, 270];
const SCALINGS: readonly LabelScaling[] = ['actual', 'label', 'printable'];

type Loose = Record<string, unknown>;

function record(value: unknown): Loose {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
    ? (value as Loose)
    : {};
}

function finiteOr(value: unknown, fallback: number): number {
  return typeof value === 'number' && Number.isFinite(value) ? value : fallback;
}

function oneOf<T>(options: readonly T[], value: unknown, fallback: T): T {
  return options.includes(value as T) ? (value as T) : fallback;
}

export function normalizeLabelPrintSetup(raw: unknown): LabelPrintSetup {
  const base = DEFAULT_LABEL_PRINT_SETUP;
  const candidate = record(raw);
  const custom = record(candidate.custom);
  const printerId =
    typeof candidate.printerId === 'string' && getLabelPrinter(candidate.printerId)
      ? candidate.printerId
      : base.printerId;
  // An id no roll answers to would leave the picker showing a different roll
  // from the stored one, so only a real roll or the custom one is kept.
  const stockId =
    typeof candidate.stockId === 'string' &&
    (candidate.stockId === CUSTOM_STOCK_ID || findLabelStock(candidate.stockId))
      ? candidate.stockId
      : base.stockId;
  return {
    printerId,
    stockId,
    custom: {
      kind: custom.kind === 'continuous' ? 'continuous' : 'die-cut',
      widthMm: finiteOr(custom.widthMm, base.custom.widthMm),
      lengthMm: finiteOr(custom.lengthMm, base.custom.lengthMm),
      marginMm: finiteOr(custom.marginMm, base.custom.marginMm),
    },
    rotation: oneOf(ROTATIONS, candidate.rotation, base.rotation),
    scaling: oneOf(SCALINGS, candidate.scaling, base.scaling),
  };
}

export function loadLabelPrintSetup(): LabelPrintSetup {
  return readJson(LABEL_PRINT_SETUP_KEY, normalizeLabelPrintSetup);
}

/** False when the browser's storage is full or blocked. */
export function saveLabelPrintSetup(setup: LabelPrintSetup): boolean {
  return writeJson(LABEL_PRINT_SETUP_KEY, setup);
}

/**
 * The widest unprinted edge a hand-typed roll can carry. A quarter of the
 * shortest side each way still leaves half of it to print on — without the
 * cap, a 100 × 10 mm roll with a 10 mm edge has no printable area at all.
 */
export function customMarginLimitMm(custom: CustomStockSetup, printer: LabelPrinter): Mm {
  const { minMm, maxLengthMm, maxMarginMm } = CUSTOM_STOCK_LIMITS;
  const widthMm = clamp(custom.widthMm, minMm, printer.maxWidthMm);
  const lengthMm = clamp(custom.lengthMm, minMm, maxLengthMm);
  // Tape grows to fit the design, so only a cut label is capped by its length.
  const shortestMm = custom.kind === 'continuous' ? widthMm : Math.min(widthMm, lengthMm);
  return Math.min(maxMarginMm, shortestMm / 4);
}

/** A roll typed in by hand, kept inside what the printer can take. */
export function customLabelStock(custom: CustomStockSetup, printer: LabelPrinter): LabelStock {
  const { minMm, maxLengthMm } = CUSTOM_STOCK_LIMITS;
  const widthMm = clamp(custom.widthMm, minMm, printer.maxWidthMm);
  const lengthMm = clamp(custom.lengthMm, minMm, maxLengthMm);
  const marginMm = clamp(custom.marginMm, 0, customMarginLimitMm(custom, printer));
  return {
    id: CUSTOM_STOCK_ID,
    code: '',
    name: custom.kind === 'continuous' ? 'Custom tape' : 'Custom labels',
    kind: custom.kind,
    widthMm,
    lengthMm: custom.kind === 'continuous' ? null : lengthMm,
    marginsMm: uniformMargins(marginMm),
  };
}

export function resolveLabelPrinter(setup: LabelPrintSetup): ResolvedLabelPrinter {
  const printer = getLabelPrinter(setup.printerId) ?? LABEL_PRINTERS[0];
  const stockOptions = stockForPrinter(printer!);
  const stock =
    setup.stockId === CUSTOM_STOCK_ID || stockOptions.length === 0
      ? customLabelStock(setup.custom, printer!)
      : (stockOptions.find((entry) => entry.id === setup.stockId) ?? stockOptions[0]);
  return { printer: printer!, stock: stock!, stockOptions };
}

/** Points the setup at a roll, moving to a printer that takes it if need be. */
export function adoptLabelStock(setup: LabelPrintSetup, stockId: string): LabelPrintSetup {
  const stock = findLabelStock(stockId);
  if (!stock) return setup;
  const current = getLabelPrinter(setup.printerId);
  if (current && stockForPrinter(current).some((entry) => entry.id === stockId))
    return setup.stockId === stockId ? setup : { ...setup, stockId };
  const printer = printersForStock(stock)[0];
  return printer ? { ...setup, printerId: printer.id, stockId } : setup;
}

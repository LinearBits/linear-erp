import {
  OTHER_PRINTER_ID,
  describeStock,
  formatStockSize,
  type LabelPrinter,
  type LabelStock,
} from '../../catalog/labelPrinters';
import {
  placeLabel,
  type LabelPlacement,
  type LabelPlacementOptions,
  type LabelScaling,
} from '../../lib/labelPrinterLayout';
import type { LabelPrintSetup } from '../../lib/labelPrinterSetup';
import type { SheetItem } from '../../lib/sheetItems';
import { MM_TO_PX, formatMm } from '../../lib/units';
import type { Mm } from '../../lib/types';
import { plural, type SheetNotice } from '../sheet/sheetPreviewModel';

const SIZE_TOLERANCE_MM = 0.5;

export type LabelPrinterNotice = SheetNotice<Partial<LabelPrintSetup>>;

export interface SizedPlacement {
  widthMm: Mm;
  heightMm: Mm;
  count: number;
  placement: LabelPlacement;
}

/** One placement per distinct design size, in the order the sizes first appear. */
export function placeDesignSizes(
  items: readonly SheetItem[],
  stock: LabelStock,
  options: LabelPlacementOptions,
): SizedPlacement[] {
  const sizes = new Map<string, SizedPlacement>();
  for (const { data } of items) {
    const { widthMm, heightMm } = data.size;
    const key = `${widthMm}x${heightMm}`;
    const known = sizes.get(key);
    if (known) known.count += 1;
    else
      sizes.set(key, {
        widthMm,
        heightMm,
        count: 1,
        placement: placeLabel(stock, { widthMm, heightMm }, options),
      });
  }
  return [...sizes.values()];
}

/**
 * Where the preview draws a design on its label. The canvas inside is already
 * at `zoom`, so the turn and the scale carry over unchanged and only the
 * offset becomes pixels — the same placement the PDF's `cm` matrix applies.
 */
export function previewDesignTransform(placement: LabelPlacement, zoom: number): string {
  const { a, b, c, d, e, f } = placement.transform;
  const px = MM_TO_PX * zoom;
  return `matrix(${a}, ${b}, ${c}, ${d}, ${e * px}, ${f * px})`;
}

export function describePlacement(placement: LabelPlacement): string {
  const size =
    Math.abs(placement.scale - 1) < 0.005 ? 'Actual size' : `${Math.round(placement.scale * 100)}%`;
  return placement.rotationDeg === 0 ? size : `${size} · turned ${placement.rotationDeg}°`;
}

function range(values: readonly number[]): string {
  const low = formatMm(Math.min(...values));
  const high = formatMm(Math.max(...values));
  return low === high ? `${low} mm` : `${low}–${high} mm`;
}

export function labelPrinterSpec(
  printer: LabelPrinter,
  stock: LabelStock,
  sizes: readonly SizedPlacement[],
): { printer: string; roll: string; page: string; placement: string } {
  const placements = new Set(sizes.map((size) => describePlacement(size.placement)));
  const lengths = sizes.map((size) => size.placement.pageHeightMm);
  return {
    printer: printer.name,
    roll: describeStock(stock),
    page:
      stock.lengthMm !== null
        ? `${formatMm(stock.widthMm)} × ${formatMm(stock.lengthMm)} mm`
        : lengths.length > 0
          ? `${formatMm(stock.widthMm)} mm wide · ${range(lengths)} long`
          : `${formatMm(stock.widthMm)} mm wide`,
    placement:
      placements.size === 0
        ? '—'
        : placements.size === 1
          ? [...placements][0]!
          : 'Varies by design',
  };
}

function dimensions(size: { widthMm: Mm; heightMm: Mm }): string {
  return `${formatMm(size.widthMm)} × ${formatMm(size.heightMm)} mm`;
}

/** A round label holds a design by its diagonal, a cut one by its sides. */
function diagonalMm(placement: LabelPlacement): Mm {
  return Math.hypot(placement.designRect.wMm, placement.designRect.hMm);
}

function overflows(stock: LabelStock, placement: LabelPlacement): boolean {
  const { designRect } = placement;
  if (placement.round) return diagonalMm(placement) > placement.pageWidthMm + SIZE_TOLERANCE_MM;
  return (
    designRect.wMm > placement.pageWidthMm + SIZE_TOLERANCE_MM ||
    (stock.lengthMm !== null && designRect.hMm > placement.pageHeightMm + SIZE_TOLERANCE_MM)
  );
}

function underfills(stock: LabelStock, placement: LabelPlacement): boolean {
  const { designRect } = placement;
  if (placement.round) return placement.pageWidthMm - diagonalMm(placement) > SIZE_TOLERANCE_MM;
  return (
    stock.lengthMm !== null &&
    (placement.pageWidthMm - designRect.wMm > SIZE_TOLERANCE_MM ||
      placement.pageHeightMm - designRect.hMm > SIZE_TOLERANCE_MM)
  );
}

/** The unprinted strip in words: "the outer 2 mm", "1.5 mm at the sides and 3 mm at each end". */
export function unprintedEdgeText(stock: LabelStock): string {
  const { top, right, bottom, left } = stock.marginsMm;
  if (stock.lengthMm === null)
    return `${formatMm(Math.max(left, right))} mm at each side of the tape`;
  if (top === bottom && left === right)
    return top === left
      ? `the outer ${formatMm(top)} mm of the label`
      : `${formatMm(left)} mm at the sides and ${formatMm(top)} mm at each end`;
  return `up to ${formatMm(Math.max(top, right, bottom, left))} mm at the edges`;
}

const fitAction = (scaling: LabelScaling, label: string, target: LabelScaling) =>
  scaling === target ? [] : [{ label, patch: { scaling: target } }];

/** Plain-language checks for label printer output, each with its one-click fix. */
export function labelPrinterNotices(input: {
  printer: LabelPrinter;
  stock: LabelStock;
  scaling: LabelScaling;
  sizes: readonly SizedPlacement[];
  itemCount: number;
  /** Distinct designs whose text, codes or photos reach the unprinted strip. */
  edgeDesignCount: number;
  unboundCount: number;
}): LabelPrinterNotice[] {
  const { printer, stock, scaling, sizes } = input;
  if (input.itemCount === 0) return [];
  const notices: LabelPrinterNotice[] = [];
  const label = formatStockSize(stock);

  const tooBig = sizes.find((size) => overflows(stock, size.placement));
  if (tooBig)
    notices.push({
      id: 'roll-overflow',
      tone: 'warning',
      title: 'Designs are bigger than the label',
      detail: `A ${dimensions(tooBig)} design doesn’t fit ${stock.lengthMm === null ? `across the ${formatMm(stock.widthMm)} mm tape` : `on the ${label} label`}, so its ${stock.kind === 'round' ? 'corners land on the backing paper' : 'edges are cut off'}.`,
      actions: fitAction(scaling, 'Fit to label', 'label'),
    });

  if (input.edgeDesignCount > 0)
    notices.push({
      id: 'roll-edge',
      tone: 'warning',
      title: `${plural(input.edgeDesignCount, 'design runs', 'designs run')} into the unprinted edge`,
      detail: `${printer.id === OTHER_PRINTER_ID ? 'The printer' : `The ${printer.name}`} can’t print ${unprintedEdgeText(stock)}, so text, codes or photos that close to the edge come out cut.`,
      actions: fitAction(scaling, 'Fit inside print area', 'printable'),
    });

  const small =
    scaling === 'actual' && !tooBig
      ? sizes.find((size) => underfills(stock, size.placement))
      : undefined;
  if (small)
    notices.push({
      id: 'roll-underfill',
      tone: 'info',
      title: 'Designs are smaller than the label',
      detail: `Each ${dimensions(small)} design is centered on the ${label} label with a blank border.`,
      actions: fitAction(scaling, 'Fit to label', 'label'),
    });

  if (stock.lengthMm !== null && sizes.length > 1)
    notices.push({
      id: 'roll-mixed',
      tone: 'info',
      title: 'Designs come in different sizes',
      detail: `Each one is placed on its own ${label} label. Resize them to the roll for an exact fit.`,
      actions: [],
    });

  if (stock.note)
    notices.push({
      id: 'roll-note',
      tone: 'info',
      title: [stock.code, stock.name].filter(Boolean).join(' '),
      detail: stock.note,
      actions: [],
    });

  if (input.unboundCount > 0)
    notices.push({
      id: 'unbound',
      tone: 'info',
      title: `${plural(input.unboundCount, 'design has', 'designs have')} no product`,
      detail: 'Product fields such as the name and price will print empty.',
      actions: [],
    });

  return notices;
}

/** What to pick in the system print dialog so each page lands on one label. */
export function printDialogHint(printer: LabelPrinter, stock: LabelStock): string {
  const target = printer.id === OTHER_PRINTER_ID ? 'your label printer' : `your ${printer.name}`;
  const code = stock.code ? ` (${stock.code})` : '';
  const paper =
    stock.lengthMm === null
      ? `the ${formatMm(stock.widthMm)} mm continuous tape${code}`
      : `the ${formatStockSize(stock)} label${code}`;
  return `In the print dialog, choose ${target}, set Paper size to ${paper} and Scale to 100% (Actual size). Each page prints one label.`;
}

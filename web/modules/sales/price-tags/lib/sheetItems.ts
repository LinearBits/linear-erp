import type { LabelData, LabelNodeShape, Product, SheetConfig } from '../types';
import { clampPrintCopies, expandRunItems, isPrintCopies } from './sheetMath';

export interface SheetItem {
  data: LabelData;
  product: Product | null;
}

export type SheetScope = 'all' | 'selected' | 'run';

export interface SheetItemsResult {
  items: SheetItem[];
  /** True when labels differ in physical size; the grid uses the first item's size. */
  mixedSizes: boolean;
  labelWidthMm: number;
  labelHeightMm: number;
  /** Products in scope whose own print copies replaced the sheet default. */
  productsWithCopies: number;
  /** Distinct designs in scope, before copies repeat them into `items`. */
  designCount: number;
}

export interface SheetItemsOptions {
  /** False lays out one tag per design, as a ZIP of files does. Default true. */
  productCopies?: boolean | undefined;
}

/** How many tags a product prints: its own copies, else the sheet default. */
export function copiesFor(
  product: Pick<Product, 'copies'> | null | undefined,
  copiesPerProduct: number,
): number {
  return productCopiesOf(product) ?? clampPrintCopies(copiesPerProduct);
}

function productCopiesOf(item: Pick<Product, 'copies'> | null | undefined): number | undefined {
  const copies = item?.copies;
  return isPrintCopies(copies) ? copies : undefined;
}

/** The design a run tiles: the chosen one while it exists, else the selection, else the first. */
export function runBaseNode(
  nodes: readonly LabelNodeShape[],
  runBaseNodeId?: string | null,
): LabelNodeShape | undefined {
  return (
    nodes.find((node) => node.id === runBaseNodeId) ??
    nodes.find((node) => node.selected) ??
    nodes[0]
  );
}

/** "Selected" with nothing selected lays out everything, so it reads as that. */
export function effectiveSheetScope(
  scope: SheetScope,
  nodes: readonly Pick<LabelNodeShape, 'selected'>[],
): SheetScope {
  return scope === 'selected' && !nodes.some((node) => node.selected) ? 'all' : scope;
}

/**
 * Turns canvas nodes into the ordered list of tags a sheet will hold.
 * 'run' repeats one base design across every product in order.
 */
export function collectSheetItems(
  state: {
    nodes: LabelNodeShape[];
    products: Record<string, Product>;
    productOrder: string[];
    sheet: SheetConfig;
  },
  scope: SheetScope = 'all',
  runBaseNodeId?: string | null,
  options: SheetItemsOptions = {},
): SheetItemsResult {
  const productOf = (data: LabelData): Product | null =>
    data.productId ? (state.products[data.productId] ?? null) : null;

  let base: SheetItem[] = [];

  if (scope === 'run') {
    const baseNode = runBaseNode(state.nodes, runBaseNodeId);
    if (baseNode) {
      const products = state.productOrder
        .map((id) => state.products[id])
        .filter((product): product is Product => Boolean(product));
      base =
        products.length > 0
          ? products.map((product) => ({ data: baseNode.data, product }))
          : [{ data: baseNode.data, product: productOf(baseNode.data) }];
    }
  } else {
    const nodes =
      effectiveSheetScope(scope, state.nodes) === 'selected'
        ? state.nodes.filter((node) => node.selected)
        : state.nodes;
    base = nodes.map((node) => ({
      data: node.data,
      product: productOf(node.data),
    }));
  }

  const productCopies = options.productCopies !== false;
  const items = expandRunItems(
    base,
    state.sheet.copiesPerProduct,
    productCopies ? (item) => productCopiesOf(item.product) : undefined,
  );
  const withCopies = new Set<string>();
  if (productCopies) {
    for (const item of base) {
      if (item.product && productCopiesOf(item.product) !== undefined)
        withCopies.add(item.product.id);
    }
  }
  const first = items[0]?.data.size;
  const mixedSizes = items.some(
    (item) =>
      first !== undefined &&
      (item.data.size.widthMm !== first.widthMm || item.data.size.heightMm !== first.heightMm),
  );

  return {
    items,
    mixedSizes,
    labelWidthMm: first?.widthMm ?? 60,
    labelHeightMm: first?.heightMm ?? 30,
    productsWithCopies: withCopies.size,
    designCount: base.length,
  };
}

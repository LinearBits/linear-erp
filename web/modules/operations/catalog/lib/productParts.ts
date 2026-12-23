import { formatQuantity } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';

export interface ProductPart {
  readonly product_id: string;
  readonly variant_id: string;
  readonly name: string;
  readonly sku: string;
  readonly unit_of_measure: string;
  readonly quantity: number;
  /** Left out for a role that does not see what products cost. */
  readonly unit_cost?: number | undefined;
  readonly tracks_batches: boolean;
  readonly tracks_serials: boolean;
  /** Why the part cannot be used now ("is archived"), or empty. */
  readonly problem: string;
}

export interface ProductPartList {
  /** Empty for the product's own list; a size with parts of its own has one too. */
  readonly variant_id: string;
  readonly unit_cost?: number | undefined;
  readonly components: readonly ProductPart[];
}

export interface ProductParts {
  readonly product_id: string;
  readonly bundle: boolean;
  readonly lists: readonly ProductPartList[];
  readonly part_of: readonly {
    readonly product_id: string;
    readonly name: string;
    readonly bundle: boolean;
  }[];
}

export function readProductParts(productId: string, signal: AbortSignal): Promise<ProductParts> {
  return callErpFunction<ProductParts>('getProductComponents', { product_id: productId }, signal);
}

/** How many of a product the parts in one warehouse are enough for. */
export interface ProductSupply {
  readonly product_id: string;
  readonly variant_id: string;
  readonly warehouse_id: string;
  readonly warehouse_name: string;
  readonly available: number;
  readonly limited_by: string;
  readonly problem: string;
}

export async function readProductSupply(
  productId: string,
  signal: AbortSignal,
): Promise<readonly ProductSupply[]> {
  const found = await callErpFunction<{ readonly items?: readonly ProductSupply[] | null }>(
    'getProductSupply',
    { product_ids: [productId] },
    signal,
  );
  return found.items ?? [];
}

/** A part as it is being edited. */
export interface PartDraft {
  readonly key: string;
  readonly productId: string;
  readonly variantId: string;
  readonly quantity: string;
}

let drafts = 0;
export const blankPart = (): PartDraft => ({
  key: `part-${++drafts}`,
  productId: '',
  variantId: '',
  quantity: '1',
});

export function partDrafts(list: ProductPartList | undefined): readonly PartDraft[] {
  return (list?.components ?? []).map((part) => ({
    ...blankPart(),
    productId: part.product_id,
    variantId: part.variant_id,
    quantity: String(part.quantity),
  }));
}

export interface PartProblem {
  readonly key: string;
  readonly field: 'item' | 'quantity';
  readonly message: string;
}

/** The first line that cannot be saved. `needsSize` says which products are stocked by size or colour. */
export function partProblem(
  parts: readonly PartDraft[],
  needsSize: (productId: string) => boolean,
): PartProblem | null {
  const seen = new Set<string>();
  for (const part of parts) {
    const at = (field: PartProblem['field'], message: string) => ({
      key: part.key,
      field,
      message,
    });
    if (!part.productId) return at('item', 'Choose an item, or remove this line.');
    if (!part.variantId && needsSize(part.productId))
      return at('item', 'Choose which size or colour it takes.');
    const item = `${part.productId}|${part.variantId}`;
    if (seen.has(item)) return at('item', 'This item is already on the list.');
    seen.add(item);
    if (!(Number(part.quantity) > 0)) return at('quantity', 'Enter how much of it one takes.');
  }
  return null;
}

/** "5 can be sold, then Tea runs out": what a warehouse's parts are enough for. */
export function supplyText(supply: ProductSupply, bundle: boolean): string {
  if (supply.problem) return `None: ${supply.limited_by ? '' : 'it '}${supply.problem}`;
  if (supply.available <= 0) return `None: there is not enough ${supply.limited_by}`;
  // Nobody sells half a gift box; something made may come by the kilo.
  const whole =
    bundle && supply.available >= 1 ? Math.floor(supply.available + 1e-6) : supply.available;
  return `${formatQuantity(whole)} can be ${bundle ? 'sold' : 'made'}, then ${supply.limited_by} runs out`;
}

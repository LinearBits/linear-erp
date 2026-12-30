import type { ErpRecord } from '@erp/kit/entity';
import { num, str } from '@erp/kit/supplyStock';
import { validDraftQuantity } from './lineDraft';

export const MAX_REQUEST_LINES = 200;

/** One line of a purchase request, in the product's own unit. */
export interface RequestLine {
  /** Its place in the request, which is how the server names it. */
  readonly index: number;
  readonly productId: string;
  readonly variantId: string;
  readonly description: string;
  readonly quantity: number;
  /** The order that brings it, once there is one. */
  readonly orderId: string;
  readonly orderNumber: string;
}

export function requestLines(request: ErpRecord): RequestLine[] {
  const items = Array.isArray(request['items']) ? (request['items'] as unknown[]) : [];
  return items.map((item, index) => {
    const row = (item ?? {}) as Record<string, unknown>;
    return {
      index,
      productId: str(row['product_id']),
      variantId: str(row['product_variant_id']),
      description: str(row['description']) || 'Item',
      quantity: num(row['quantity']),
      orderId: str(row['purchase_order_id']),
      orderNumber: str(row['order_number']),
    };
  });
}

/** What a buyer typed over a line. */
export interface LineChoice {
  readonly skip?: boolean;
  readonly supplier?: string;
  readonly quantity?: string;
}

export interface OrderLine {
  readonly line: number;
  readonly supplier_id: string;
  readonly quantity: number;
}

/** The lines to order as `orderPurchaseRequest` takes them, or what is missing. */
export function linesToOrder(
  lines: readonly RequestLine[],
  choices: ReadonlyMap<number, LineChoice>,
  usualSupplier: (productId: string) => string,
): { readonly lines: readonly OrderLine[]; readonly error?: string } {
  const out: OrderLine[] = [];
  for (const line of lines) {
    const choice = choices.get(line.index);
    if (line.orderId || choice?.skip) continue;
    const supplier = (choice?.supplier ?? usualSupplier(line.productId)).trim();
    if (!supplier) return { lines: [], error: `Choose a supplier for ${line.description}.` };
    const quantity = choice?.quantity === undefined ? line.quantity : Number(choice.quantity);
    if (!(quantity > 0) || !Number.isFinite(quantity))
      return { lines: [], error: `Enter a quantity above zero for ${line.description}.` };
    if (!validDraftQuantity(String(quantity)))
      return {
        lines: [],
        error: `Enter up to 9,999,999,999.9999 with at most four decimal places for ${line.description}.`,
      };
    out.push({ line: line.index, supplier_id: supplier, quantity });
  }
  return { lines: out };
}

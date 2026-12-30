import { num, text } from './documents';

/** One sales order line as its invoices have billed it so far. */
export interface OrderInvoiceLine {
  readonly index: number;
  readonly name: string;
  readonly ordered: number;
  readonly invoiced: number;
  readonly open: number;
  /** Delivered and not invoiced: billed without leaving stock again. */
  readonly delivered: number;
  readonly productId: string;
  readonly variantId: string;
}

const EPSILON = 0.00005;

/** What an order line's deliveries sent that no invoice has billed (the server keeps both counts). */
export function deliveredNotInvoiced(item: Readonly<Record<string, unknown>>): number {
  const left = num(item['delivered_quantity']) - num(item['delivered_invoiced_quantity']);
  return left < EPSILON ? 0 : Math.round(left * 1e4) / 1e4;
}

/** The order's lines with what is left to invoice (finance keeps `invoiced_quantity`). */
export function orderInvoiceLines(order: Record<string, unknown>): readonly OrderInvoiceLine[] {
  const items = Array.isArray(order['items']) ? (order['items'] as unknown[]) : [];
  return items.map((raw, index) => {
    const item = (raw && typeof raw === 'object' ? raw : {}) as Record<string, unknown>;
    const ordered = num(item['quantity']);
    const invoiced = Math.min(Math.max(num(item['invoiced_quantity']), 0), ordered);
    const name =
      text(item['product_name']) ||
      text(item['description']) ||
      text(item['sku']) ||
      `Line ${index + 1}`;
    const open = Math.round((ordered - invoiced) * 1e4) / 1e4;
    return {
      index,
      name,
      ordered,
      invoiced,
      open: open < EPSILON ? 0 : open,
      delivered: deliveredNotInvoiced(item),
      productId: text(item['product_id']),
      variantId: text(item['product_variant_id']) || text(item['variant_id']),
    };
  });
}

/** Whether any line is still open. */
export function hasOpenLines(lines: readonly OrderInvoiceLine[]): boolean {
  return lines.some((line) => line.open > 0);
}

/** A quantity error per line, by line index; empty when the draft can be sent. */
export function checkPartDraft(
  lines: readonly Pick<OrderInvoiceLine, 'index' | 'open'>[],
  draft: Readonly<Record<number, string>>,
  verb = 'invoice',
): { readonly lineErrors: Readonly<Record<number, string>>; readonly formError: string | null } {
  const lineErrors: Record<number, string> = {};
  let any = false;
  for (const line of lines) {
    const raw = (draft[line.index] ?? '').trim();
    if (raw === '') continue;
    const value = Number(raw);
    if (!Number.isFinite(value) || value < 0)
      lineErrors[line.index] = 'Enter a quantity of 0 or more.';
    else if (value > line.open + EPSILON)
      lineErrors[line.index] = `Only ${line.open} left to ${verb}.`;
    else if (value > 0) any = true;
  }
  return {
    lineErrors,
    formError:
      Object.keys(lineErrors).length === 0 && !any
        ? 'Enter a quantity on at least one line.'
        : null,
  };
}

/** The `invoiceSalesOrder` request for the draft's quantities; `unitsOf` adds a line's serials and batches. */
export function partInvoiceRequest(
  orderId: string,
  lines: readonly OrderInvoiceLine[],
  draft: Readonly<Record<number, string>>,
  warehouseId?: string,
  unitsOf: (index: number) => Record<string, unknown> = () => ({}),
): Record<string, unknown> {
  const picked = lines
    .map((line) => ({ line: line.index, quantity: Number((draft[line.index] ?? '').trim() || 0) }))
    .filter((entry) => entry.quantity > 0)
    .map((entry) => ({ ...entry, ...unitsOf(entry.line) }));
  return {
    sales_order_id: orderId,
    lines: picked,
    ...(warehouseId ? { warehouse_id: warehouseId } : {}),
  };
}

/** Every open line at its full open quantity. */
export function fullPartDraft(lines: readonly OrderInvoiceLine[]): Record<number, string> {
  return Object.fromEntries(
    lines.map((line) => [line.index, line.open > 0 ? String(line.open) : '']),
  );
}

/** What was delivered and not invoiced yet, on each line still open. */
export function deliveredPartDraft(lines: readonly OrderInvoiceLine[]): Record<number, string> {
  return Object.fromEntries(
    lines.map((line) => {
      const part = Math.min(line.open, line.delivered);
      return [line.index, part > 0 ? String(part) : ''];
    }),
  );
}

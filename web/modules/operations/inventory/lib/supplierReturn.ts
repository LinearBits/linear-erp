import type { ErpRecord } from '@erp/kit/entity';
import { num, str } from '@erp/kit/supplyStock';

export interface ReturnToSupplierResult {
  readonly receipt_number?: string;
  readonly value?: number;
  readonly bill_id?: string;
  readonly credit_note_id?: string;
  readonly purchase_order_status?: string;
  readonly already_returned?: boolean;
}

export type ReturnEntry = { readonly quantity: string; readonly serials: readonly string[] };
export type PastReturn = ReturnType<typeof pastReturns>[number];
export type HeldLine = ReturnType<typeof heldLines>[number];

export const EMPTY_RETURN_ENTRY: ReturnEntry = { quantity: '', serials: [] };

export const roundReturnQty = (n: number) => Math.round(n * 10_000) / 10_000;

const objects = (value: unknown): ErpRecord[] =>
  Array.isArray(value)
    ? value.filter((v): v is ErpRecord => Boolean(v) && typeof v === 'object')
    : [];

const strings = (value: unknown): string[] =>
  Array.isArray(value) ? value.map((v) => String(v).trim()).filter(Boolean) : [];

export function pastReturns(receipt: ErpRecord) {
  const payload = receipt['raw_payload'];
  const raw = payload && typeof payload === 'object' ? (payload as ErpRecord) : {};
  return objects(raw['supplier_returns']).map((r) => ({
    id: str(r['id']),
    date: str(r['date']),
    value: num(r['value']),
    replace: r['replace'] === true,
    reason: str(r['reason']),
    billId: str(r['bill_id']),
    creditNoteId: str(r['credit_note_id']),
    lines: objects(r['lines']).map((l) => ({
      line: num(l['line']),
      quantity: num(l['quantity']),
      serials: strings(l['serial_numbers']),
    })),
  }));
}

export function heldLines(receipt: ErpRecord, past: readonly PastReturn[]) {
  return objects(receipt['items']).map((item, index) => {
    const received = num(item['quantity']);
    const returned = num(item['returned_quantity']);
    const serials = strings(item['serial_numbers']);
    const gone = new Set(
      past.flatMap((r) => r.lines.filter((l) => l.line === index).flatMap((l) => l.serials)),
    );
    return {
      index,
      poLineId: str(item['po_line_id']),
      productId: str(item['product_id']),
      variantId: str(item['variant_id']),
      name: str(item['product_name']),
      received,
      returned,
      held: roundReturnQty(Math.max(0, received - returned)),
      unitCost: num(item['unit_cost']),
      tracked: serials.length > 0,
      serials: serials.filter((s) => !gone.has(s)),
    };
  });
}

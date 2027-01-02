import type { ErpRecord } from '@erp/kit/entity';
import { packsOfLine, unitsIn, type ItemUnit } from '@erp/kit/itemUnits';
import { num, str } from '@erp/kit/supplyStock';
import { currencyDecimals } from './landedCost';

/** Order statuses goods can be received against. */
export const RECEIVABLE_STATUSES = ['approved', 'sent', 'partially_received'] as const;

export function companyReceiptDay(timezone?: string, date = new Date()): string {
  const format = (timeZone: string) =>
    new Intl.DateTimeFormat('sv-SE', {
      timeZone,
      year: 'numeric',
      month: '2-digit',
      day: '2-digit',
    }).format(date);
  try {
    return format(timezone || 'UTC');
  } catch {
    return format('UTC');
  }
}

export interface OpenLine {
  readonly lineId: string;
  readonly productId: string;
  readonly variantId: string;
  readonly description: string;
  /** The pack it was ordered in, at the size it had then. */
  readonly pack: ItemUnit | null;
  readonly ordered: number;
  readonly received: number;
  readonly remaining: number;
  readonly unitPrice: number;
}

/** A purchase order's lines with what is still to come; fully received lines are kept with 0 left. */
export function openLines(items: readonly ErpRecord[], order?: ErpRecord): OpenLine[] {
  const lineAmounts = items.map((item) =>
    item['line_total'] == null
      ? num(item['quantity']) * num(item['unit_price'])
      : num(item['line_total']),
  );
  const lineSum = lineAmounts.reduce((sum, amount) => sum + amount, 0);
  const subtotal = order?.['subtotal'];
  const tax = num(order?.['tax_total']);
  const scale = 10 ** currencyDecimals(str(order?.['currency']));
  const inclusive =
    tax > 0 &&
    Math.round((num(subtotal) + tax) * scale) ===
      Math.round((lineSum - num(order?.['discount_total'])) * scale);
  const priced = num(subtotal) + (inclusive ? tax : 0);
  const ratio = subtotal == null || lineSum <= 0 ? 1 : Math.min(1, priced / lineSum);
  return items.map((item, index) => {
    const ordered = num(item['quantity']);
    const received = num(item['received_quantity']);
    return {
      lineId: str(item.id),
      productId: str(item['product_id']),
      variantId: str(item['product_variant_id']),
      description: str(item['description']),
      pack: packsOfLine(item)?.unit ?? null,
      ordered,
      received,
      remaining: Math.max(0, ordered - received),
      unitPrice:
        ordered > 0
          ? Math.max(
              0,
              (lineAmounts[index] ?? 0) * ratio - (inclusive ? num(item['tax_amount']) : 0),
            ) / ordered
          : 0,
    };
  });
}

export interface Tracked {
  readonly serial: boolean;
  readonly batch: boolean;
}

export interface LineEntry {
  /** As typed: of `pack` when there is one, else of the item's own unit. */
  readonly quantity: string;
  readonly pack?: ItemUnit | null | undefined;
  /** Serial numbers as typed, one per line (serial-tracked items). */
  readonly serials: string;
  readonly batch: string;
  readonly expiry: string;
}

export const EMPTY_ENTRY: LineEntry = { quantity: '', serials: '', batch: '', expiry: '' };

/** Serial numbers typed one per line (or comma separated), blanks dropped. */
export function splitSerials(text: string): string[] {
  return text
    .split(/[\n,]/)
    .map((s) => s.trim())
    .filter(Boolean);
}

/** Units an entry receives: its serials when serial-tracked, else what was typed. */
export function entryQuantity(entry: LineEntry, tracked: Tracked): number {
  if (tracked.serial) return splitSerials(entry.serials).length;
  const typed = Number(entry.quantity || 0);
  return entry.pack ? unitsIn(typed, entry.pack.units) : typed;
}

/** What is still due on an order line, in the packs it was ordered in when that is a whole number. */
export function dueEntry(line: OpenLine): LineEntry {
  const packs = line.pack ? line.remaining / line.pack.units : 0;
  return line.pack && Number.isInteger(packs)
    ? { ...EMPTY_ENTRY, quantity: String(packs), pack: line.pack }
    : { ...EMPTY_ENTRY, quantity: String(line.remaining) };
}

/** The packs an entry was counted in; the quantity next to them lets the server check the size. */
const packFields = (entry: LineEntry, tracked: Tracked) =>
  entry.pack && !tracked.serial
    ? { unit_of_measure: entry.pack.name, pack_quantity: Number(entry.quantity) }
    : {};

/** The control a receiving problem points at: a field of the form, or of one line. */
export type ReceiveField = 'supplier' | 'date' | 'item' | 'quantity' | 'serials' | 'batch' | 'cost';

/** Why a receipt cannot be sent, and the field to fix (`line` names the line it is on). */
export interface ReceiveProblem {
  readonly ok: false;
  readonly error: string;
  readonly field?: ReceiveField | undefined;
  readonly line?: string | undefined;
}

interface TrackedFields {
  serial_numbers?: string[];
  batch_number?: string;
  expiry_date?: string;
}

/** Quantity and tracking of one entry, or why it cannot be sent. Zero means "not this time". */
function readEntry(
  entry: LineEntry,
  tracked: Tracked,
  label: string,
): { ok: true; quantity: number; tracking: TrackedFields } | ReceiveProblem {
  const serials = splitSerials(entry.serials);
  const quantity = entryQuantity(entry, tracked);
  const counted: ReceiveField = tracked.serial ? 'serials' : 'quantity';
  if (!Number.isFinite(quantity) || quantity < 0) {
    return { ok: false, error: `${label}: enter a quantity of zero or more.`, field: counted };
  }
  if (quantity === 0) return { ok: true, quantity: 0, tracking: {} };
  if (tracked.serial && new Set(serials).size !== serials.length) {
    return { ok: false, error: `${label}: a serial number is listed twice.`, field: 'serials' };
  }
  if (tracked.batch && !entry.batch.trim()) {
    return {
      ok: false,
      error: `${label}: name the batch these units belong to.`,
      field: 'batch',
    };
  }
  const tracking: TrackedFields = {};
  if (tracked.serial) tracking.serial_numbers = serials;
  if (tracked.batch) {
    tracking.batch_number = entry.batch.trim();
    if (entry.expiry) tracking.expiry_date = entry.expiry;
  }
  return { ok: true, quantity, tracking };
}

export interface ReceiveOrderInput {
  readonly receiptId: string;
  readonly orderId: string;
  readonly warehouseId: string;
  readonly date: string;
  readonly notes: string;
  readonly lines: readonly OpenLine[];
  readonly entries: ReadonlyMap<string, LineEntry>;
  readonly trackingOf: (line: OpenLine) => Tracked;
  readonly labelOf: (line: OpenLine) => string;
}

/** The `receivePurchaseOrder` payload: one entry per line with a quantity above zero. */
export function buildReceiveOrderPayload(
  input: ReceiveOrderInput,
): { ok: true; payload: Record<string, unknown> } | ReceiveProblem {
  if (!input.orderId) return { ok: false, error: 'Pick the purchase order.' };
  const lines: Record<string, unknown>[] = [];
  for (const line of input.lines) {
    const entry = input.entries.get(line.lineId) ?? EMPTY_ENTRY;
    const read = readEntry(entry, input.trackingOf(line), input.labelOf(line));
    if (!read.ok) return { ...read, line: line.lineId };
    if (read.quantity === 0) continue;
    lines.push({
      po_line_id: line.lineId,
      quantity: read.quantity,
      ...packFields(entry, input.trackingOf(line)),
      ...read.tracking,
    });
  }
  if (lines.length === 0) return { ok: false, error: 'Enter what arrived on at least one line.' };
  return {
    ok: true,
    payload: {
      receipt_id: input.receiptId,
      purchase_order_id: input.orderId,
      warehouse_id: input.warehouseId,
      ...(input.date ? { received_date: input.date } : {}),
      ...(input.notes.trim() ? { notes: input.notes.trim() } : {}),
      lines,
    },
  };
}

export interface QuickLine {
  readonly key: string;
  readonly productId: string;
  readonly variantId: string;
  /** Of one pack when the line is counted in packs. */
  readonly unitCost: string;
  readonly entry: LineEntry;
}

/** What a line without an order comes to: packs, or units, times the cost of one. */
export function quickAmount(line: QuickLine, tracked: Tracked): number {
  const count =
    line.entry.pack && !tracked.serial
      ? Number(line.entry.quantity || 0)
      : entryQuantity(line.entry, tracked);
  return count * (Number(line.unitCost) || 0);
}

export interface QuickReceiveInput {
  readonly receiptId: string;
  readonly supplierId: string;
  readonly warehouseId: string;
  readonly date: string;
  readonly reference: string;
  readonly notes: string;
  readonly lines: readonly QuickLine[];
  readonly trackingOf: (line: QuickLine) => Tracked;
}

/** The `quickReceive` payload: goods from a supplier without a purchase order. */
export function buildQuickReceivePayload(
  input: QuickReceiveInput,
): { ok: true; payload: Record<string, unknown> } | ReceiveProblem {
  if (!input.supplierId) return { ok: false, error: 'Pick the supplier.', field: 'supplier' };
  const lines: Record<string, unknown>[] = [];
  const seenSerials = new Map<string, number>();
  let index = 0;
  for (const line of input.lines) {
    index += 1;
    if (!line.productId) {
      if (
        line.unitCost.trim() ||
        line.entry.quantity.trim() ||
        line.entry.serials.trim() ||
        line.entry.batch.trim()
      ) {
        return {
          ok: false,
          field: 'item',
          line: line.key,
          error: `Line ${index}: choose an item or remove this line.`,
        };
      }
      continue;
    }
    const label = `Line ${index}`;
    const tracked = input.trackingOf(line);
    const read = readEntry(line.entry, tracked, label);
    if (!read.ok) return { ...read, line: line.key };
    for (const serial of read.tracking.serial_numbers ?? []) {
      const previous = seenSerials.get(serial);
      if (previous !== undefined) {
        return {
          ok: false,
          field: 'serials',
          line: line.key,
          error: `${label}: this serial number is already on line ${previous}.`,
        };
      }
      seenSerials.set(serial, index);
    }
    if (read.quantity === 0) {
      return {
        ok: false,
        error: `${label}: enter how many arrived.`,
        field: tracked.serial ? 'serials' : 'quantity',
        line: line.key,
      };
    }
    const cost = Number(line.unitCost);
    if (!line.unitCost.trim() || !Number.isFinite(cost) || cost < 0) {
      return {
        ok: false,
        error: `${label}: enter the ${line.entry.pack ? `cost of one ${line.entry.pack.name}` : 'unit cost'} (zero for free goods).`,
        field: 'cost',
        line: line.key,
      };
    }
    lines.push({
      product_id: line.productId,
      ...(line.variantId ? { variant_id: line.variantId } : {}),
      quantity: read.quantity,
      ...(line.entry.pack && !tracked.serial ? { pack_cost: cost } : { unit_cost: cost }),
      ...packFields(line.entry, tracked),
      ...read.tracking,
    });
  }
  if (lines.length === 0) {
    return { ok: false, error: 'Add at least one item.', field: 'item', line: input.lines[0]?.key };
  }
  return {
    ok: true,
    payload: {
      receipt_id: input.receiptId,
      supplier_id: input.supplierId,
      warehouse_id: input.warehouseId,
      ...(input.date ? { received_date: input.date } : {}),
      ...(input.reference.trim() ? { reference: input.reference.trim() } : {}),
      ...(input.notes.trim() ? { notes: input.notes.trim() } : {}),
      lines,
    },
  };
}

/** Value of what an entry set receives at the order's line prices. */
export function receivingValue(
  lines: readonly OpenLine[],
  entries: ReadonlyMap<string, LineEntry>,
  tracked: (line: OpenLine) => Tracked,
): number {
  return lines.reduce((sum, line) => {
    const entry = entries.get(line.lineId);
    if (!entry) return sum;
    const quantity = entryQuantity(entry, tracked(line));
    return sum + (Number.isFinite(quantity) ? quantity * line.unitPrice : 0);
  }, 0);
}

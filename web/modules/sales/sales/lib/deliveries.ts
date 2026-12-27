import { erpModulePath } from '@erp/erpPaths';
import { countOf, formatQuantity } from '@erp/kit/format';
import type { ErpFieldOption, ErpRecord } from '@erp/kit/entity';
import { packLabel, packsOfLine } from '@erp/kit/itemUnits';
import { linePicksText } from '@erp/kit/trackingPicks';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { SALES_DELIVERY_STATUSES } from './statuses';
import { rawItems, text } from './documents';
import { shipLines, type ShipLine } from './shipLines';

/**
 * Deliveries of a sales order: how far its goods have got
 * (`getSalesOrderFulfilment`), what a new or draft delivery may send, and a
 * delivery's lines as they print. None of it carries a price.
 */

export interface FulfilmentLine {
  /** Its place on the order, from 0. */
  readonly line: number;
  readonly product_id: string;
  readonly product_variant_id: string;
  readonly name: string;
  readonly sku: string;
  readonly unit_of_measure: string;
  readonly ordered: number;
  readonly delivered: number;
  readonly shipped_with_invoices: number;
  readonly invoiced: number;
  readonly delivered_not_invoiced: number;
  /** On pick lists that have not been sent. */
  readonly picking: number;
  readonly to_deliver: number;
  readonly stocked: boolean;
  readonly set_aside: number;
  readonly available: number;
  readonly waiting: number;
}

export interface FulfilmentDelivery {
  readonly id: string;
  readonly delivery_number: string;
  readonly status: string;
  readonly carrier: string;
  readonly tracking_number: string;
  readonly quantity: number;
  readonly dispatched_at: string | null;
}

export interface SalesFulfilment {
  readonly sales_order_id: string;
  readonly status: string;
  readonly warehouse_id: string;
  readonly has_backorder: boolean;
  readonly lines: readonly FulfilmentLine[];
  readonly deliveries: readonly FulfilmentDelivery[];
}

/** Under `sales:`, so every sales write refreshes it. */
export function fulfilmentKey(orderId: string, warehouseId = ''): string {
  return `sales:fulfilment:${orderId}:${warehouseId}`;
}

export function loadFulfilment(
  orderId: string,
  warehouseId: string,
  signal: AbortSignal,
): Promise<SalesFulfilment> {
  return callErpFunction<SalesFulfilment>(
    'getSalesOrderFulfilment',
    { sales_order_id: orderId, warehouse_id: warehouseId },
    signal,
  );
}

/** Rereads what a delivery changes: itself, its order, and the stock it moved. */
export function refreshAfterDelivery(): void {
  invalidateErpResources(
    'entity:SalesDelivery:',
    'entity:SalesOrder:',
    'entity:StockLevel:',
    'inventory:',
    'sales:',
  );
}

const OPEN_ORDERS = new Set(['confirmed', 'processing']);

/** An order whose goods can still be sent. */
export function isDeliverable(order: ErpRecord): boolean {
  return OPEN_ORDERS.has(String(order['status'] ?? '').toLowerCase());
}

/** An order that has, or once had, goods to send. */
export function hasFulfilment(order: ErpRecord): boolean {
  return isDeliverable(order) || String(order['status'] ?? '').toLowerCase() === 'invoiced';
}

/** Where one order line stands, in words: "4 delivered · 2 to deliver · 1 waiting for stock". */
export function lineProgress(line: FulfilmentLine): string {
  const parts: readonly (readonly [number, string])[] = [
    [line.delivered, 'delivered'],
    [line.shipped_with_invoices, 'sent with an invoice'],
    [line.picking, 'on a pick list'],
    [line.to_deliver, 'to deliver'],
    [line.waiting, 'waiting for stock'],
  ];
  return parts
    .filter(([quantity]) => quantity > 0)
    .map(([quantity, what]) => `${formatQuantity(quantity)} ${what}`)
    .join(' · ');
}

/** An order line a delivery can send some of. */
export interface DeliverableLine extends ShipLine {
  readonly open: number;
  readonly unit: string;
  readonly stocked: boolean;
  /** What the warehouse can send for this order now: held for it, or free. */
  readonly inStock: number;
}

/**
 * The lines a new delivery can send, or those `delivery` (a draft) may be
 * changed to: what it already picks is open to it again.
 */
export function deliverableLines(
  fulfilment: SalesFulfilment,
  delivery?: ErpRecord,
): readonly DeliverableLine[] {
  const picked = new Map(
    (delivery ? shipLines(delivery) : []).map((line) => [orderLineOf(delivery, line.index), line]),
  );
  return fulfilment.lines
    .map((line) => {
      const own = picked.get(line.line);
      return {
        index: line.line,
        name: line.name,
        productId: line.product_id,
        variantId: line.product_variant_id,
        quantity: own?.quantity ?? 0,
        ...(own?.picks ? { picks: own.picks } : {}),
        open: line.to_deliver + (own?.quantity ?? 0),
        unit: line.unit_of_measure,
        stocked: line.stocked,
        inStock: line.set_aside + line.available,
      };
    })
    .filter((line) => line.open > 0);
}

function orderLineOf(delivery: ErpRecord | undefined, index: number): number {
  const item = rawItems(delivery?.['items'])[index] as Record<string, unknown> | undefined;
  return Number(item?.['sales_order_line'] ?? -1);
}

/**
 * The quantities a delivery starts with: the draft's own, else what is open
 * and can be sent now. A line with nothing in stock starts empty.
 */
export function startQuantities(
  lines: readonly DeliverableLine[],
  isDraft: boolean,
): Record<number, string> {
  return Object.fromEntries(
    lines.map((line) => {
      const start = isDraft
        ? line.quantity
        : line.stocked
          ? Math.min(line.open, Math.max(line.inStock, 0))
          : line.open;
      return [line.index, start > 0 ? String(start) : ''];
    }),
  );
}

export interface DeliveryDraft {
  readonly warehouseId: string;
  readonly shipTo: string;
  readonly deliveryZone: string;
  readonly carrier: string;
  readonly trackingNumber: string;
  readonly notes: string;
}

/** The lines of a create or update call for the quantities entered. */
export function deliveryRequestLines(
  lines: readonly DeliverableLine[],
  quantities: Readonly<Record<number, string>>,
  unitsOf: (index: number) => Record<string, unknown>,
): readonly Record<string, unknown>[] {
  return lines
    .map((line) => ({
      line: line.index,
      quantity: Number((quantities[line.index] ?? '').trim() || 0),
    }))
    .filter((entry) => entry.quantity > 0)
    .map((entry) => ({ ...entry, ...unitsOf(entry.line) }));
}

/** The header of a create or update call. */
export function deliveryRequestHeader(draft: DeliveryDraft): Record<string, unknown> {
  const deliveryZone = draft.deliveryZone.trim();
  return {
    warehouse_id: draft.warehouseId,
    ship_to: draft.shipTo.trim(),
    ...(deliveryZone ? { delivery_zone: deliveryZone } : {}),
    carrier: draft.carrier.trim(),
    tracking_number: draft.trackingNumber.trim(),
    notes: draft.notes.trim(),
  };
}

/** A part of a bundle on a delivery's line: what is picked for it. */
export interface DeliveryPart {
  readonly line: number;
  readonly product_id: string;
  readonly product_variant_id: string;
  readonly name: string;
  readonly sku: string;
  readonly quantity: number;
}

/** What the bundles on a delivery are made of, as sent or as they are now. */
export async function loadDeliveryParts(
  deliveryId: string,
  signal: AbortSignal,
): Promise<readonly DeliveryPart[]> {
  const read = await callErpFunction<{ readonly parts?: readonly DeliveryPart[] }>(
    'getSalesDeliveryParts',
    { delivery_id: deliveryId },
    signal,
  );
  return read?.parts ?? [];
}

export interface DeliveryPaperLine {
  readonly index: number;
  readonly key: string;
  readonly name: string;
  readonly detail: string;
  readonly units: string;
  readonly quantity: number;
  readonly unit: string;
}

/** A delivery's lines, or a document's goods, as they print. */
export function deliveryPaperLines(record: ErpRecord): readonly DeliveryPaperLine[] {
  return shipLines(record).map((line) => {
    const item = (rawItems(record['items'])[line.index] ?? {}) as Record<string, unknown>;
    const description = text(item['description']);
    const packed = packsOfLine(item);
    return {
      index: line.index,
      key: String(line.index),
      name: line.name,
      detail: [
        text(item['sku']),
        description && description !== line.name ? description : '',
        packed ? `${formatQuantity(packed.count)} ${packLabel(packed.unit)}` : '',
      ]
        .filter(Boolean)
        .join(' · '),
      units: linePicksText(item),
      quantity: line.quantity,
      unit: packed ? '' : text(item['unit_of_measure']),
    };
  });
}

/** "3 lines, 12 units" of a delivery. */
export function deliverySize(record: ErpRecord): string {
  const lines = deliveryPaperLines(record);
  const units = lines.reduce((sum, line) => sum + line.quantity, 0);
  return `${countOf(lines.length, 'line')}, ${formatQuantity(units)} ${units === 1 ? 'unit' : 'units'}`;
}

export function deliveryStatus(status: unknown): ErpFieldOption {
  const value = String(status ?? '').toLowerCase();
  return (
    SALES_DELIVERY_STATUSES.find((option) => option.value === value) ?? {
      value,
      label: value || '—',
      tone: 'neutral',
    }
  );
}

/** A delivery's own page. */
export function deliveryPath(id: string): string {
  return `${erpModulePath('sales', 'delivery')}?id=${encodeURIComponent(id)}`;
}

import type { ErpRecord } from '@erp/kit/entity';
import { num } from '@erp/kit/salesAnalytics';
import {
  NO_PICKS,
  picksError,
  picksPayload,
  resolvePicks,
  type LinePicks,
  type ResolvedPicks,
  type TrackingOptions,
} from '@erp/kit/trackingPicks';
import { isGiftCardSaleItem } from './giftCardSale';

/**
 * A till return from a receipt (linear-erp terminal `returns`): pick lines of
 * one sale and how many of each come back; checkout's `processReturn` prices
 * the refund from what the sale charged (`validateReturn` previews it), puts
 * damaged goods aside, and pays it out through the refund method. A sale's
 * lines carry `returned_quantity` once returned, so a line is never refunded
 * twice. A gift card the sale sold is never offered: the server refuses to
 * return one (a void refunds an unspent card).
 */

export interface SaleLine {
  /** Position on the sale's items. */
  readonly index: number;
  readonly productId: string;
  readonly variantId: string;
  readonly name: string;
  readonly sold: number;
  readonly returned: number;
  readonly returnable: number;
  /** What the customer paid per unit: after discounts, with its tax, as on the receipt. */
  readonly unitPrice: number;
  /** The serial numbers and batches it sold that are still out; null when it named none. */
  readonly units: TrackingOptions | null;
}

const text = (value: unknown) => (typeof value === 'string' ? value.trim() : '');

function itemsOf(raw: unknown): readonly Record<string, unknown>[] {
  let list = raw;
  if (typeof list === 'string') {
    try {
      list = JSON.parse(list);
    } catch {
      return [];
    }
  }
  return Array.isArray(list)
    ? list.filter((i): i is Record<string, unknown> => !!i && typeof i === 'object')
    : [];
}

function paidPerUnit(item: Record<string, unknown>, sold: number): number {
  const goods = num(item['line_total']);
  if (!(sold > 0) || !(goods > 0)) return num(item['unit_price']);
  return Math.round(((goods + num(item['tax_total'])) / sold) * 1000) / 1000;
}

/** The units a sale line sold, less those its returns brought back. */
function unitsStillOut(item: Record<string, unknown>): TrackingOptions | null {
  const serialsOf = (key: string) =>
    (Array.isArray(item[key]) ? item[key] : []).map(text).filter(Boolean);
  const batchesOf = (key: string) => {
    const out = new Map<string, number>();
    for (const raw of itemsOf(item[key])) {
      const number = text(raw['batch_number']);
      if (number) out.set(number, (out.get(number) ?? 0) + num(raw['quantity']));
    }
    return out;
  };
  const back = new Set(serialsOf('returned_serial_numbers'));
  const sold = serialsOf('serial_numbers');
  const batchesBack = batchesOf('returned_batches');
  const batches = [...batchesOf('batches')].map(([batchNumber, quantity]) => ({
    batchNumber,
    expiryDate: '',
    quantity: Math.round((quantity - (batchesBack.get(batchNumber) ?? 0)) * 1e4) / 1e4,
  }));
  if (sold.length === 0 && batches.length === 0) return null;
  const serials = sold.filter((serial) => !back.has(serial));
  return {
    serials: sold.length > 0 ? serials : null,
    serialCount: serials.length,
    batches: batches.length > 0 ? batches.filter((batch) => batch.quantity > 0) : null,
  };
}

export function saleLines(sale: ErpRecord): readonly SaleLine[] {
  return itemsOf(sale['items'])
    .flatMap((item, index) => {
      if (isGiftCardSaleItem(item)) return [];
      const sold = num(item['quantity']);
      const returned = Math.max(0, num(item['returned_quantity']));
      const name = text(item['product_name']) || text(item['item_name']) || 'Item';
      const variant = text(item['variant_name']);
      const line: SaleLine = {
        index,
        productId: text(item['product_id']),
        variantId: text(item['variant_id']),
        name:
          variant && !variant.toLowerCase().startsWith(name.toLowerCase())
            ? `${name} · ${variant}`
            : variant || name,
        sold,
        returned,
        returnable: Math.max(0, sold - returned),
        unitPrice: paidPerUnit(item, sold),
        units: unitsStillOut(item),
      };
      return [line];
    })
    .filter((line) => line.productId !== '');
}

/** How many of the sale's lines sold gift cards (never returnable). */
export function giftCardLineCount(sale: ErpRecord): number {
  return itemsOf(sale['items']).filter(isGiftCardSaleItem).length;
}

export const GIFT_CARDS_NOT_RETURNABLE =
  'Gift cards cannot be returned: void the sale to refund an unspent card.';

/** Whether a sale can take a return at all (a voided or fully refunded sale cannot). */
export function saleReturnable(sale: ErpRecord): { readonly ok: boolean; readonly why: string } {
  const status = String(sale['status'] ?? '').toLowerCase();
  if (status === 'voided' || sale['voided'] === true) {
    return { ok: false, why: 'This sale was voided.' };
  }
  if (status === 'refunded') return { ok: false, why: 'This sale is already fully refunded.' };
  if (status !== 'completed' && status !== 'partially_refunded') {
    return {
      ok: false,
      why: `A ${status.replace(/_/g, ' ') || 'pending'} sale cannot be returned.`,
    };
  }
  const lines = saleLines(sale);
  if (lines.length === 0 && giftCardLineCount(sale) > 0) {
    return { ok: false, why: GIFT_CARDS_NOT_RETURNABLE };
  }
  if (!lines.some((l) => l.returnable > 0)) {
    return { ok: false, why: 'Every item on this sale has already been returned.' };
  }
  return { ok: true, why: '' };
}

export type ReturnCondition = 'resellable' | 'opened' | 'damaged' | 'defective';

export const RETURN_CONDITIONS: readonly {
  readonly value: ReturnCondition;
  readonly label: string;
}[] = [
  { value: 'resellable', label: 'As new' },
  { value: 'opened', label: 'Opened' },
  { value: 'damaged', label: 'Damaged' },
  { value: 'defective', label: 'Defective' },
];

export const RETURN_REASONS = [
  'Changed mind',
  'Wrong size or variant',
  'Defective',
  'Damaged in transit',
  'Not as described',
  'Other',
] as const;

/** Damaged and defective units never go back into sellable stock (`ProcessReturnItem.restock`). */
export function conditionRestocks(condition: ReturnCondition): boolean {
  return condition !== 'damaged' && condition !== 'defective';
}

export interface ReturnPick {
  readonly index: number;
  readonly quantity: number;
  readonly reason: string;
  readonly condition: ReturnCondition;
  readonly restock: boolean;
  /** The serial numbers or batches chosen by hand. */
  readonly units?: LinePicks | undefined;
}

/** The units a line brings back: those chosen, else all of them when there is no choice to make. */
export function returnedUnits(units: TrackingOptions, pick: ReturnPick): ResolvedPicks {
  return resolvePicks(units, pick.units ?? NO_PICKS, pick.quantity, 'certain');
}

/** What is wrong with the units a line brings back, or null. */
export function returnedUnitsError(line: SaleLine, pick: ReturnPick): string | null {
  return line.units && picksError(line.units, returnedUnits(line.units, pick), pick.quantity);
}

export type RefundMethod = 'original_payment' | 'cash' | 'store_credit' | 'exchange_credit';

/** The picks that return something, clamped to what each line still allows. */
export function effectivePicks(
  lines: readonly SaleLine[],
  picks: readonly ReturnPick[],
): readonly (ReturnPick & { readonly line: SaleLine })[] {
  return picks.flatMap((pick) => {
    const line = lines.find((l) => l.index === pick.index);
    if (!line) return [];
    const quantity = Math.min(line.returnable, Math.max(0, pick.quantity));
    return quantity > 0 ? [{ ...pick, quantity, line }] : [];
  });
}

/** The `validateReturn` request (a preview: nothing is written). */
export function validateReturnPayload(
  saleId: string,
  lines: readonly SaleLine[],
  picks: readonly ReturnPick[],
  reason: string,
  windowToken = '',
): Record<string, unknown> {
  return {
    sale_id: saleId,
    reason,
    ...(windowToken ? { approval_token: windowToken } : {}),
    items: effectivePicks(lines, picks).map(({ line, quantity }) => ({
      product_id: line.productId,
      variant_id: line.variantId,
      sale_line_index: line.index,
      quantity,
    })),
  };
}

/** The `processReturn` request: refunds through `refundMethod` on the open till. */
export function processReturnPayload(input: {
  readonly saleId: string;
  readonly session: ErpRecord | null;
  readonly lines: readonly SaleLine[];
  readonly picks: readonly ReturnPick[];
  readonly refundMethod: RefundMethod;
  readonly reason: string;
  readonly notes: string;
  readonly cardRefundConfirmed: boolean;
  readonly cardRefundReference: string;
  readonly idempotencyKey: string;
}): Record<string, unknown> {
  return {
    sale_id: input.saleId,
    idempotency_key: input.idempotencyKey,
    refund_method: input.refundMethod,
    reason: input.reason.trim(),
    ...(input.notes.trim() ? { notes: input.notes.trim() } : {}),
    ...(input.session
      ? { session_id: input.session.id, register_id: input.session['register_id'] }
      : {}),
    items: effectivePicks(input.lines, input.picks).map(
      ({ line, quantity, reason, condition, restock, units, index }) => ({
        product_id: line.productId,
        variant_id: line.variantId,
        sale_line_index: line.index,
        product_name: line.name,
        quantity,
        reason: reason || input.reason.trim(),
        condition,
        restock: conditionRestocks(condition) && restock,
        ...(line.units
          ? picksPayload(
              returnedUnits(line.units, { index, quantity, reason, condition, restock, units }),
            )
          : {}),
      }),
    ),
    ...(input.cardRefundConfirmed
      ? {
          card_refund_confirmed: true,
          ...(input.cardRefundReference.trim()
            ? { card_refund_reference: input.cardRefundReference.trim() }
            : {}),
        }
      : {}),
  };
}

export interface ReturnPreview {
  readonly valid: boolean;
  readonly reason: string;
  /** Why it is refused (`return_window_expired` is one a manager can override). */
  readonly reasonCode: string;
  readonly issues: readonly string[];
  readonly subtotal: number;
  readonly tax: number;
  readonly fee: number;
  readonly net: number;
  /** Whether this cashier needs a manager's approval to refund it; assumed when the server does not say. */
  readonly needsApproval: boolean;
}

export function parseReturnPreview(raw: unknown): ReturnPreview {
  const row = (raw ?? {}) as Record<string, unknown>;
  return {
    valid: row['valid'] === true,
    reason: text(row['reason']),
    reasonCode: text(row['reason_code']),
    issues: Array.isArray(row['issues'])
      ? row['issues'].filter((i): i is string => typeof i === 'string')
      : [],
    subtotal: num(row['subtotal']),
    tax: num(row['tax_refund']),
    fee: num(row['total_restocking_fee']),
    net: num(row['net_refund']),
    needsApproval: row['refund_needs_approval'] !== false,
  };
}

/** Whole days since the sale was rung up: 0 when its date is missing, unreadable, or ahead of `now`. */
export function saleAgeDays(sale: ErpRecord | undefined, now: number): number {
  const raw = sale?.['sale_date'] ?? sale?.['created_at'];
  if (!raw) return 0;
  const ms = now - new Date(String(raw)).getTime();
  return Number.isFinite(ms) && ms > 0 ? Math.floor(ms / 86_400_000) : 0;
}

/** Did the sale take any card money (so an original-payment refund goes back to a card)? */
export function saleTookCard(sale: ErpRecord): boolean {
  const method = String(sale['payment_method'] ?? '').toLowerCase();
  if (method === 'card') return true;
  const payload = sale['raw_payload'];
  const details =
    payload && typeof payload === 'object'
      ? (payload as Record<string, unknown>)['payment_details']
      : null;
  const splits =
    details && typeof details === 'object'
      ? (details as Record<string, unknown>)['split_payments']
      : null;
  return (
    Array.isArray(splits) &&
    splits.some(
      (s) =>
        !!s && typeof s === 'object' && String((s as Record<string, unknown>)['method']) === 'card',
    )
  );
}

/**
 * The tenders a sale was paid with: each split payment's method, or its one
 * payment method, and the points (`loyalty_points`) and gift cards
 * (`gift_card`) that settled part of it first, which `payment_details` keeps
 * beside them.
 */
export function saleTenderMethods(sale: ErpRecord): readonly string[] {
  const payload = sale['raw_payload'];
  const raw =
    payload && typeof payload === 'object'
      ? (payload as Record<string, unknown>)['payment_details']
      : null;
  const details = raw && typeof raw === 'object' ? (raw as Record<string, unknown>) : {};
  const splits = details['split_payments'];
  const methods = Array.isArray(splits)
    ? splits.map((s) =>
        s && typeof s === 'object' ? text((s as Record<string, unknown>)['method']) : '',
      )
    : [text(sale['payment_method'])];
  const loyalty = details['loyalty'];
  if (
    loyalty &&
    typeof loyalty === 'object' &&
    (num((loyalty as Record<string, unknown>)['points_redeemed']) > 0 ||
      num((loyalty as Record<string, unknown>)['discount']) > 0)
  ) {
    methods.push('loyalty_points');
  }
  const cards = details['gift_card_redemptions'];
  if (Array.isArray(cards) && cards.length > 0) methods.push('gift_card');
  return [...new Set(methods.map((m) => m.toLowerCase()).filter((m) => m && m !== 'split'))];
}

/** How a refund that waits in the offline queue is paid at the till, or why it cannot wait. */
export type OfflineRefund =
  | { readonly ok: true; readonly method: 'cash' | 'card' }
  | { readonly ok: false; readonly why: string };

const RETRY_ONLINE = 'Retry once the till is back online.';

/**
 * Whether a refund the server could not be reached for may wait in the till's
 * offline queue. Only one the server already checked (a valid preview: the
 * lines and the return window), that this cashier may give alone or a manager
 * approved, and that the till pays without the server qualifies: cash from
 * this drawer, or a card refund already given on the terminal, on a sale paid
 * with that one tender.
 * Store credit, exchanges, gift cards, points and account credit are the
 * server's to pay, and so is cash back on a card sale without a manager's
 * approval. A sale paid partly with points gets that share back as points
 * whatever the refund method, so only the server can split its refund.
 */
export function offlineRefund(input: {
  readonly sale: ErpRecord;
  readonly method: RefundMethod;
  readonly preview: ReturnPreview | undefined;
  readonly cardRefundConfirmed: boolean;
  readonly tokens: Readonly<Record<string, string>>;
  /** Goods sold by serial number or batch come back: only the server knows which are out. */
  readonly tracked?: boolean;
}): OfflineRefund {
  if (input.tracked) {
    return {
      ok: false,
      why: `Goods sold by serial number or batch are taken back only with a connection. ${RETRY_ONLINE}`,
    };
  }
  if (!input.preview?.valid) {
    return {
      ok: false,
      why: `The refund was not checked by the server before the connection dropped. ${RETRY_ONLINE}`,
    };
  }
  if (input.preview.needsApproval && !input.tokens['approval_token']) {
    return {
      ok: false,
      why: `A manager must approve this refund, and only the server can check that. Do not hand any money back yet. ${RETRY_ONLINE}`,
    };
  }
  if (input.method === 'store_credit' || input.method === 'exchange_credit') {
    return { ok: false, why: `Store credit and exchanges need the server. ${RETRY_ONLINE}` };
  }
  const tenders = saleTenderMethods(input.sale);
  if (tenders.includes('loyalty_points')) {
    return {
      ok: false,
      why: `Part of this sale was paid with points, which go back as points: only the server can do that. ${RETRY_ONLINE}`,
    };
  }
  const onlyCash = tenders.length > 0 && tenders.every((m) => m === 'cash');
  if (input.method === 'cash') {
    if (onlyCash || input.tokens['cash_refund_approval_token']) return { ok: true, method: 'cash' };
    return {
      ok: false,
      why: `Cash back on a sale not paid in cash needs a manager's approval from the server. ${RETRY_ONLINE}`,
    };
  }
  if (onlyCash) return { ok: true, method: 'cash' };
  if (tenders.length === 1 && tenders[0] === 'card') {
    return input.cardRefundConfirmed
      ? { ok: true, method: 'card' }
      : { ok: false, why: 'Refund the card on the terminal first.' };
  }
  if (tenders.length > 0 && tenders.every((m) => m === 'cash' || m === 'card')) {
    return {
      ok: false,
      why: `This sale was split between cash and card, and only the server can split the refund. ${RETRY_ONLINE}`,
    };
  }
  return {
    ok: false,
    why: `This sale was paid with a gift card, points or account credit, which only the server can refund. ${RETRY_ONLINE}`,
  };
}

/** One tender a return paid back through (`processReturn` `refunds`). */
export interface ReturnRefund {
  readonly method: string;
  readonly amount: number;
  readonly status: string;
}

/** The `refunds` of a `processReturn` answer: the server's split of the refund by tender. */
export function parseRefunds(raw: unknown): readonly ReturnRefund[] {
  if (!Array.isArray(raw)) return [];
  return raw.flatMap((r) => {
    if (!r || typeof r !== 'object') return [];
    const row = r as Record<string, unknown>;
    return [
      {
        method: text(row['method']).toLowerCase(),
        amount: num(row['amount']),
        status: text(row['status']),
      },
    ];
  });
}

const REFUND_LABELS: Readonly<Record<string, string>> = {
  cash: 'Cash from the drawer',
  card: 'Card',
  loyalty_points: 'Points back to the loyalty account',
  store_credit: 'Store credit',
  exchange_credit: 'Exchange credit',
  gift_card: 'Back onto the gift card',
  account_credit: 'Customer account',
  mobile_payment: 'Mobile wallet',
  bank_transfer: 'Bank transfer',
  check: 'Bank (paid by cheque)',
};

export function refundLabel(method: string): string {
  return REFUND_LABELS[method] ?? (method.replace(/_/g, ' ') || 'Refund');
}

/** What the refunds paid through `method`: the drawer's cash, the points given back, the exchange credit. */
export function refundedThrough(refunds: readonly ReturnRefund[], method: string): number {
  return refunds.reduce((sum, r) => (r.method === method ? sum + r.amount : sum), 0);
}

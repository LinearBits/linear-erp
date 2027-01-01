import { useEffect, useRef } from 'react';
import type { CartDiscount, CartLine } from './cart';
import {
  parseParked,
  type OnlineOrderRef,
  type ParkedCart,
  type ParkedExchangeCredit,
  type ParkedTable,
} from './parked';
import type { OrderType } from './tableService';

/**
 * The sale in hand, kept in this tab's session storage so a reload (or a slip
 * of the back button) does not lose a half-rung cart. It belongs to one till
 * session: a cart from a closed session is never brought back. Session storage
 * is per tab, so a second tab on the same till starts empty instead of holding
 * a copy of a cart that could then be paid twice.
 */

export interface CartDraft {
  readonly lines: readonly CartLine[];
  readonly discount: CartDiscount | null;
  readonly customerId: string;
  readonly couponCode: string;
  readonly note?: string | undefined;
  readonly exchangeCredit?: ParkedExchangeCredit | null | undefined;
  readonly table?: ParkedTable | null | undefined;
  readonly ticketIds?: readonly string[] | undefined;
  readonly orderType?: OrderType | undefined;
  readonly salesRepId?: string | undefined;
  readonly onlineOrder?: OnlineOrderRef | null | undefined;
}

export function cartDraftKey(registerId: string): string {
  return `pos:cart:${registerId}`;
}

export function serializeCartDraft(
  registerId: string,
  sessionId: string,
  draft: CartDraft,
): string {
  return JSON.stringify({
    id: 'draft',
    registerId,
    sessionId,
    savedAt: new Date().toISOString(),
    lines: draft.lines,
    discount: draft.discount,
    customerId: draft.customerId,
    couponCode: draft.couponCode,
    ...(draft.note?.trim() ? { note: draft.note.trim() } : {}),
    ...(draft.exchangeCredit ? { exchangeCredit: draft.exchangeCredit } : {}),
    ...(draft.table ? { table: draft.table } : {}),
    ...(draft.ticketIds && draft.ticketIds.length > 0 ? { ticketIds: draft.ticketIds } : {}),
    ...(draft.orderType ? { orderType: draft.orderType } : {}),
    ...(draft.salesRepId ? { salesRepId: draft.salesRepId } : {}),
    ...(draft.onlineOrder ? { onlineOrder: draft.onlineOrder } : {}),
  });
}

/** The draft saved for this till session, or null; junk is dropped, never thrown. */
export function parseCartDraft(
  raw: string | null,
  registerId: string,
  sessionId: string,
): ParkedCart | null {
  if (!raw || !sessionId) return null;
  let row: unknown;
  try {
    row = JSON.parse(raw);
  } catch {
    return null;
  }
  if (!row || typeof row !== 'object') return null;
  if ((row as Record<string, unknown>)['sessionId'] !== sessionId) return null;
  return parseParked(JSON.stringify([row]), registerId)[0] ?? null;
}

function store(): Storage | null {
  try {
    return window.sessionStorage;
  } catch {
    return null;
  }
}

/**
 * Brings back this tab's unfinished cart once the till session is known, then
 * keeps the copy in step with the cart. Nothing is kept while a payment is in
 * flight, may have booked, or once the sale is booked: a reload then must not
 * offer the same cart for payment again.
 */
export function useCartDraft({
  registerId,
  sessionId,
  draft,
  keep,
  onRestore,
}: {
  readonly registerId: string;
  readonly sessionId: string;
  readonly draft: CartDraft;
  /** False while paying, while a failed payment may have booked, and after the sale is booked. */
  readonly keep: boolean;
  readonly onRestore: (cart: ParkedCart) => void;
}): void {
  const restoredFor = useRef('');
  const keptUnder = useRef('');
  const restore = useRef(onRestore);
  restore.current = onRestore;
  const {
    lines,
    discount,
    customerId,
    couponCode,
    note,
    exchangeCredit,
    table,
    ticketIds,
    orderType,
    salesRepId,
    onlineOrder,
  } = draft;

  useEffect(() => {
    if (!registerId || !sessionId) return;
    const storage = store();
    if (!storage) return;
    const key = cartDraftKey(registerId);
    const scope = `${registerId}:${sessionId}`;
    try {
      // The cart in hand moved to another till ("Change till" keeps it): the
      // last till's copy goes, or it would come back there once this one is sold.
      if (keptUnder.current && keptUnder.current !== key) storage.removeItem(keptUnder.current);
      keptUnder.current = key;
      if (restoredFor.current !== scope) {
        restoredFor.current = scope;
        const saved = parseCartDraft(storage.getItem(key), registerId, sessionId);
        if (saved && lines.length === 0) {
          restore.current(saved);
          return;
        }
      }
      if (keep && lines.length > 0) {
        storage.setItem(
          key,
          serializeCartDraft(registerId, sessionId, {
            lines,
            discount,
            customerId,
            couponCode,
            note,
            exchangeCredit,
            table,
            ticketIds,
            orderType,
            salesRepId,
            onlineOrder,
          }),
        );
      } else {
        storage.removeItem(key);
      }
    } catch {
      /* A full or blocked store only loses the reload copy; the sale in hand is untouched. */
    }
  }, [
    registerId,
    sessionId,
    keep,
    lines,
    discount,
    customerId,
    couponCode,
    note,
    exchangeCredit,
    table,
    ticketIds,
    orderType,
    salesRepId,
    onlineOrder,
  ]);
}

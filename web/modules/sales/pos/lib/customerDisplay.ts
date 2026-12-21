import { itemsInCart } from './cart';

/**
 * The customer display (linear-erp `CustomerDisplay`): a second screen that
 * shows the shopper the cart the till is ringing up. The till posts its state
 * on a same-origin `BroadcastChannel` named per register; a display that
 * opens asks for the current state with a `hello`. Nothing here is a record:
 * the sale itself is booked by the till.
 */

const CHANNEL_PREFIX = 'linearbits-erp-pos-display';

export function displayChannelName(registerId: string): string {
  return `${CHANNEL_PREFIX}:${registerId}`;
}

type DisplayPhase = 'idle' | 'cart' | 'paying' | 'paid';

/** What the shop has on, for the welcome screen to mention. */
export type DisplayOffer = 'loyalty' | 'gift-cards';

const OFFERS: readonly DisplayOffer[] = ['loyalty', 'gift-cards'];

export interface DisplayLine {
  readonly name: string;
  readonly quantity: number;
  /** What a line sold by weight, volume, or length is measured in. */
  readonly unit?: string | undefined;
  readonly unitPrice: number | null;
  readonly amount: number | null;
}

export interface DisplayState {
  readonly registerId: string;
  readonly registerName: string;
  readonly shopName: string;
  readonly offers: readonly DisplayOffer[];
  readonly cashierName: string;
  readonly phase: DisplayPhase;
  readonly lines: readonly DisplayLine[];
  readonly subtotal: number | null;
  readonly tax: number | null;
  readonly total: number | null;
  readonly taxIncluded: boolean;
  readonly currency: string;
  readonly customerName: string;
  readonly received: number | null;
  readonly change: number | null;
  /** When the till sent it (ms since epoch). */
  readonly at: number;
}

export type DisplayMessage =
  | { readonly type: 'state'; readonly state: DisplayState }
  | { readonly type: 'hello' }
  /** The till left the Sell screen: the display goes back to its welcome. */
  | { readonly type: 'closed'; readonly registerId: string; readonly at: number };

const PHASES: readonly DisplayPhase[] = ['idle', 'cart', 'paying', 'paid'];

const text = (value: unknown) => (typeof value === 'string' ? value : '');
const amount = (value: unknown): number | null =>
  typeof value === 'number' && Number.isFinite(value) ? value : null;

function parseLine(raw: unknown): DisplayLine | null {
  if (!raw || typeof raw !== 'object') return null;
  const row = raw as Record<string, unknown>;
  const quantity = amount(row['quantity']);
  if (quantity === null) return null;
  return {
    name: text(row['name']) || 'Item',
    quantity,
    ...(text(row['unit']) ? { unit: text(row['unit']) } : {}),
    unitPrice: amount(row['unitPrice']),
    amount: amount(row['amount']),
  };
}

/** A message from the channel, or null when it is not one this display understands. */
export function parseDisplayMessage(raw: unknown): DisplayMessage | null {
  if (!raw || typeof raw !== 'object') return null;
  const message = raw as Record<string, unknown>;
  if (message['type'] === 'hello') return { type: 'hello' };
  if (message['type'] === 'closed') {
    const registerId = text(message['registerId']);
    return registerId ? { type: 'closed', registerId, at: amount(message['at']) ?? 0 } : null;
  }
  if (message['type'] !== 'state') return null;
  const state = message['state'];
  if (!state || typeof state !== 'object') return null;
  const s = state as Record<string, unknown>;
  const registerId = text(s['registerId']);
  const phase = PHASES.find((p) => p === s['phase']);
  if (!registerId || !phase || !Array.isArray(s['lines'])) return null;
  return {
    type: 'state',
    state: {
      registerId,
      registerName: text(s['registerName']),
      shopName: text(s['shopName']),
      offers: OFFERS.filter((o) => Array.isArray(s['offers']) && s['offers'].includes(o)),
      cashierName: text(s['cashierName']),
      phase,
      lines: s['lines'].map(parseLine).filter((line): line is DisplayLine => line !== null),
      subtotal: amount(s['subtotal']),
      tax: amount(s['tax']),
      total: amount(s['total']),
      taxIncluded: s['taxIncluded'] === true,
      currency: text(s['currency']),
      customerName: text(s['customerName']),
      received: amount(s['received']),
      change: amount(s['change']),
      at: amount(s['at']) ?? 0,
    },
  };
}

export function itemCount(lines: readonly DisplayLine[]): number {
  return itemsInCart(lines);
}

/** A cart the till has not touched for this long is shown as idle on the admin display. */
export const DISPLAY_STALE_MS = 15 * 60_000;

export function isLiveCart(state: DisplayState | undefined, now: number): boolean {
  return (
    state !== undefined &&
    state.phase !== 'idle' &&
    state.lines.length > 0 &&
    now - state.at < DISPLAY_STALE_MS
  );
}

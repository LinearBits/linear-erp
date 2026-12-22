import type { CartLine, CartTotals } from './cart';
import type { DisplayOffer } from './customerDisplay';
import { serviceChargeLabel } from './tableService';
import type { DisplayDraft } from './useDisplayChannel';

/** The parts of a completed sale the shopper sees on the "Thank you" screen. */
interface PaidSale {
  readonly subtotal: number;
  readonly discount: number;
  readonly tax: number;
  readonly total: number;
  readonly change: number;
  readonly tenders: readonly { readonly amount: number }[];
  readonly lines: readonly {
    readonly name: string;
    readonly quantity: number;
    readonly unit?: string | undefined;
    readonly amount: number;
  }[];
}

/**
 * What the customer display shows for the till's current sale: the cart as it
 * is rung up (each line after its discounts, so the lines add up to the
 * total), the payment step, or the paid sale with its change.
 */
export function displayDraftOf(input: {
  readonly registerId: string;
  readonly registerName: string;
  readonly shopName: string;
  readonly offers: readonly DisplayOffer[];
  readonly cashierName: string;
  readonly taxIncluded: boolean;
  readonly currency: string;
  readonly customerName: string;
  readonly receipt: PaidSale | null;
  readonly lines: readonly CartLine[];
  readonly paying: boolean;
  readonly units: readonly number[];
  readonly totals: CartTotals | null;
}): DisplayDraft {
  const base = {
    registerId: input.registerId,
    registerName: input.registerName,
    shopName: input.shopName,
    offers: input.offers,
    cashierName: input.cashierName,
    taxIncluded: input.taxIncluded,
    currency: input.currency,
    customerName: input.customerName,
  };
  const { receipt, lines, totals } = input;
  if (receipt) {
    return {
      ...base,
      phase: 'paid',
      lines: receipt.lines.map((l) => ({ ...l, unitPrice: null })),
      subtotal: receipt.subtotal - receipt.discount,
      tax: receipt.tax,
      total: receipt.total,
      received: receipt.tenders.reduce((s, t) => s + t.amount, 0),
      change: receipt.change,
    };
  }
  const charge = totals?.serviceCharge;
  return {
    ...base,
    phase: lines.length === 0 ? 'idle' : input.paying ? 'paying' : 'cart',
    lines: [
      ...lines.map((l, i) => ({
        name: l.name,
        quantity: l.quantity,
        ...(l.unit ? { unit: l.unit } : {}),
        unitPrice: input.units[i] ?? null,
        amount: totals?.lines[i]?.net ?? null,
      })),
      ...(charge
        ? [
            {
              name: serviceChargeLabel(charge.pct),
              quantity: 1,
              unitPrice: null,
              amount: charge.amount,
            },
          ]
        : []),
    ],
    subtotal: totals ? totals.subtotal - totals.discount + (charge?.amount ?? 0) : null,
    tax: totals?.tax ?? null,
    total: totals?.total ?? null,
    received: null,
    change: null,
  };
}

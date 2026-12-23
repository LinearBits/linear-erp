import type { OrderType } from './tableService';

/** A booked sale as the till shows it once payment completes. */
export interface SaleReceipt {
  readonly saleId: string;
  readonly invoiceNumber: string;
  readonly subtotal: number;
  readonly discount: number;
  readonly tax: number;
  readonly tip?: number | undefined;
  readonly total: number;
  readonly tenders: readonly { readonly label: string; readonly amount: number }[];
  readonly change: number;
  readonly lines: readonly {
    readonly name: string;
    readonly quantity: number;
    /** What a line sold by weight, volume, or length is measured in. */
    readonly unit?: string | undefined;
    readonly amount: number;
    readonly serviceCharge?: boolean | undefined;
  }[];
  /** How the order was served, on a till that serves tables. */
  readonly orderType?: OrderType | undefined;
  readonly customer: string;
  readonly warnings: readonly string[];
  /** Taken without a connection: kept on this device, with no number until it is sent. */
  readonly offline?: boolean | undefined;
  /** Event tickets the sale issued, printed so the customer can show them at the door. */
  readonly tickets?: readonly SaleTicket[] | undefined;
}

/** Whether the sale's prices already hold its tax: the total is then the goods less discounts. */
export function taxIsIncluded(sale: {
  readonly subtotal: number;
  readonly discount: number;
  readonly tax: number;
  readonly total: number;
}): boolean {
  return sale.tax > 0 && Math.abs(sale.subtotal - sale.discount - sale.total) < 0.0005;
}

export interface SaleTicket {
  readonly code: string;
  readonly name: string;
}

/** The `tickets` of a `processSaleTransaction` answer. */
export function saleTickets(res: unknown): readonly SaleTicket[] {
  const list = res && typeof res === 'object' ? (res as Record<string, unknown>)['tickets'] : null;
  if (!Array.isArray(list)) return [];
  return list.flatMap((raw) => {
    if (!raw || typeof raw !== 'object') return [];
    const row = raw as Record<string, unknown>;
    const code = typeof row['code'] === 'string' ? row['code'].trim() : '';
    if (!code) return [];
    return [{ code, name: typeof row['name'] === 'string' ? row['name'] : '' }];
  });
}

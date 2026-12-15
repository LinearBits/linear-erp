import type { ErpRecord } from '@erp/kit/entity';
import { num, rawItems, text } from './documents';

/**
 * The "Issue credit note" form on a sales invoice: what is left to credit on
 * each line after the invoice's issued credit notes, the form's lines, and
 * the `issueCreditNote` request. It mirrors the server's checks
 * (`invoice_credit_note.go`) so the form says what is wrong before it asks;
 * the server still decides. Amounts are in the currency's minor units.
 */

/** Statuses an invoice can be credited in. */
const CREDITABLE = new Set(['sent', 'partially_paid', 'paid', 'overdue']);
const EPSILON = 1e-9;
export const MAX_REASON = 1000;

/** Whether the invoice takes a credit note here, and why not when it does not. */
export function creditNoteBlock(invoice: ErpRecord): string | null {
  if (text(invoice['invoice_type']) && text(invoice['invoice_type']) !== 'sales') {
    return 'Only a sales invoice can be credited.';
  }
  if (text(invoice['sale_id'])) {
    return 'This is a till sale. Take its goods back with a return at the till.';
  }
  if (text(invoice['external_source'])) return 'This invoice was booked by another system.';
  if (!CREDITABLE.has(text(invoice['status']).toLowerCase())) {
    return 'Only an issued invoice can be credited.';
  }
  return null;
}

/** A credit note that credits its invoice: issued, not a draft, cancelled or voided one. */
export function creditNoteCounts(note: ErpRecord): boolean {
  return !['', 'draft', 'cancelled', 'canceled', 'voided', 'void'].includes(
    text(note['status']).toLowerCase(),
  );
}

/** An amount in minor units, rounded half away from zero as the server rounds it. */
export function toMinor(value: number, digits: number): number {
  if (!Number.isFinite(value)) return 0;
  const sign = value < 0 ? -1 : 1;
  return sign * Math.round(Number(`${Math.abs(value).toFixed(digits + 4)}e${digits}`));
}

/** Minor units as a plain decimal for an input: 967 → "9.67". */
export function minorInput(minor: number, digits: number): string {
  return (minor / 10 ** digits).toFixed(digits);
}

/** A quantity without trailing zeros: 1.5, 3. */
export function quantityInput(value: number): string {
  return String(Math.round(value * 1e4) / 1e4);
}

export interface CreditableLine {
  readonly index: number;
  readonly name: string;
  readonly detail: string;
  readonly isProduct: boolean;
  readonly quantity: number;
  readonly unitPrice: number;
  /** Quantity × price less the line's own discount, before tax and the invoice discount. */
  readonly net: number;
  readonly creditedNet: number;
  readonly creditedQty: number;
  readonly restockedQty: number;
}

export const leftNet = (line: Pick<CreditableLine, 'net' | 'creditedNet'>) =>
  Math.max(0, line.net - line.creditedNet);
export const leftQty = (line: Pick<CreditableLine, 'quantity' | 'creditedQty'>) =>
  Math.max(0, line.quantity - line.creditedQty);

/**
 * The most a new credit note may credit of the line: what earlier notes left,
 * or all of it when they only lowered its price.
 */
export function creditableQty(line: CreditableLine): number {
  const left = leftQty(line);
  return left > EPSILON ? left : line.quantity;
}

function itemOf(value: unknown): Record<string, unknown> {
  return value && typeof value === 'object' ? (value as Record<string, unknown>) : {};
}

function lineKey(item: Record<string, unknown>): string {
  const product = text(item['product_id']);
  if (product) {
    return `p:${product}|${text(item['variant_id']) || text(item['product_variant_id'])}`;
  }
  return `d:${(text(item['description']) || text(item['product_name'])).toLowerCase()}`;
}

function lineNet(item: Record<string, unknown>, digits: number): number {
  const quantity = num(item['quantity']);
  const price = num(item['unit_price']);
  if (!(quantity > 0) || !(price >= 0)) return 0;
  const gross = toMinor(quantity * price, digits) / 10 ** digits;
  let discount = Math.max(0, num(item['discount']));
  if (text(item['discount_type']).toLowerCase() === 'percent') discount = (gross * discount) / 100;
  return Math.max(0, toMinor(gross - discount, digits));
}

/**
 * Credits with an original line index count against that line first. Older
 * credits are matched by product or description in invoice order.
 */
export function creditableLines(
  invoice: ErpRecord,
  notes: readonly ErpRecord[],
  digits: number,
): readonly CreditableLine[] {
  const lines = rawItems(invoice['items']).map((raw) => {
    const item = itemOf(raw);
    return {
      item,
      key: lineKey(item),
      quantity: Math.max(0, num(item['quantity'])),
      net: lineNet(item, digits),
      creditedNet: 0,
      creditedQty: 0,
      restockedQty: 0,
    };
  });
  const pools = new Map<string, { net: number; qty: number; restocked: number }>();
  for (const note of notes.filter(creditNoteCounts)) {
    for (const raw of rawItems(note['items'])) {
      const item = itemOf(raw);
      const key = lineKey(item);
      const net = lineNet(item, digits);
      const qty = Math.max(0, num(item['quantity']));
      const restocked = item['restock'] === true ? qty : 0;
      const source = item['credited_invoice_line'];
      const line = typeof source === 'number' ? lines[source] : undefined;
      if (line?.key === key) {
        line.creditedNet += net;
        line.creditedQty += qty;
        line.restockedQty += restocked;
        continue;
      }
      const pool = pools.get(key) ?? { net: 0, qty: 0, restocked: 0 };
      pool.net += net;
      pool.qty += qty;
      pool.restocked += restocked;
      pools.set(key, pool);
    }
  }
  return lines.map((line, index) => {
    const { item, key, quantity, net } = line;
    const pool = pools.get(key);
    if (pool) {
      const matchedNet = Math.min(leftNet(line), pool.net);
      const matchedQty = Math.min(leftQty(line), pool.qty);
      const matchedRestocked = Math.min(Math.max(0, quantity - line.restockedQty), pool.restocked);
      line.creditedNet += matchedNet;
      line.creditedQty += matchedQty;
      line.restockedQty += matchedRestocked;
      pool.net -= matchedNet;
      pool.qty -= matchedQty;
      pool.restocked -= matchedRestocked;
    }
    const name = text(item['product_name']) || text(item['description']) || `Line ${index + 1}`;
    const description = text(item['description']);
    return {
      index,
      name,
      detail: [text(item['sku']), description !== name ? description : '']
        .filter(Boolean)
        .join(' · '),
      isProduct: text(item['product_id']) !== '',
      quantity,
      unitPrice: Math.max(0, num(item['unit_price'])),
      net,
      creditedNet: line.creditedNet,
      creditedQty: line.creditedQty,
      restockedQty: line.restockedQty,
    };
  });
}

/**
 * A quantity's share of the line at the price it was sold for; all the
 * quantity left takes all that is left, so part credits add up exactly and
 * one note credits what a price reduction on part of the line left, as the
 * server does (`defaultCreditAmount`).
 */
export function defaultAmount(line: CreditableLine, quantity: number, digits: number): number {
  const left = leftNet(line);
  const gross = toMinor(quantity * line.unitPrice, digits);
  if (line.quantity <= 0) return Math.min(left, gross);
  const qtyLeft = leftQty(line);
  if (qtyLeft > EPSILON) {
    if (quantity >= qtyLeft - EPSILON) return left;
    const share = toMinor(((line.net / 10 ** digits) * quantity) / line.quantity, digits);
    return Math.min(share, left, gross);
  }
  // Earlier notes used up the quantity but not the amount (a price
  // allowance): what is left is spread over the whole quantity.
  if (quantity >= line.quantity - EPSILON) return Math.min(left, gross);
  const share = toMinor(((left / 10 ** digits) * quantity) / line.quantity, digits);
  return Math.min(share, left, gross);
}

export interface CreditDraftLine {
  readonly quantity: string;
  readonly amount: string;
  readonly restock: boolean;
}

/** Every line credited in full of what is left: the form's starting point. */
export function fullCreditDraft(
  lines: readonly CreditableLine[],
  digits: number,
): readonly CreditDraftLine[] {
  return lines.map((line) =>
    leftNet(line) > 0
      ? {
          quantity: quantityInput(creditableQty(line)),
          amount: minorInput(defaultAmount(line, creditableQty(line), digits), digits),
          restock: false,
        }
      : { quantity: '0', amount: '', restock: false },
  );
}

/** No line credited. */
export function emptyCreditDraft(lines: readonly CreditableLine[]): readonly CreditDraftLine[] {
  return lines.map(() => ({ quantity: '0', amount: '', restock: false }));
}

function parseNumber(value: string): number | null {
  const raw = value.trim();
  if (raw === '') return null;
  const n = Number(raw);
  return Number.isFinite(n) ? n : Number.NaN;
}

/** A new quantity typed on a line: its amount follows, at the price it was sold for. */
export function withQuantity(
  line: CreditableLine,
  draft: CreditDraftLine,
  value: string,
  digits: number,
): CreditDraftLine {
  const quantity = parseNumber(value);
  const amount =
    quantity !== null && quantity > 0 && quantity <= creditableQty(line) + EPSILON
      ? minorInput(defaultAmount(line, quantity, digits), digits)
      : '';
  return { ...draft, quantity: value, amount, restock: quantity ? draft.restock : false };
}

export interface CreditLineError {
  readonly quantity?: string;
  readonly amount?: string;
}

export interface PlannedCredit {
  readonly line: number;
  readonly quantity: number;
  readonly amount: number;
  readonly restock: boolean;
}

export interface CreditCheck {
  readonly planned: readonly PlannedCredit[];
  readonly lineErrors: Readonly<Record<number, CreditLineError>>;
  readonly reasonError: string | null;
  readonly formError: string | null;
}

/** The form's lines checked as the server checks them; lines at zero are left out. */
export function checkCreditDraft(
  lines: readonly CreditableLine[],
  draft: readonly CreditDraftLine[],
  reason: string,
  digits: number,
  money: (minor: number) => string,
): CreditCheck {
  const planned: PlannedCredit[] = [];
  const lineErrors: Record<number, CreditLineError> = {};
  lines.forEach((line, i) => {
    const entry = draft[i];
    if (!entry) return;
    const quantity = parseNumber(entry.quantity);
    if (quantity === null || quantity === 0) return;
    if (!(quantity > 0)) {
      lineErrors[i] = { quantity: 'Enter a quantity of 0 or more.' };
      return;
    }
    const most = creditableQty(line);
    if (quantity > most + EPSILON) {
      lineErrors[i] = {
        quantity:
          line.creditedQty > EPSILON
            ? `Only ${quantityInput(most)} left to credit.`
            : `The invoice sold ${quantityInput(line.quantity)}.`,
      };
      return;
    }
    const restockable = Math.max(0, line.quantity - line.restockedQty);
    if (entry.restock && line.isProduct && quantity > restockable + EPSILON) {
      lineErrors[i] = { quantity: `Only ${quantityInput(restockable)} left to put back in stock.` };
      return;
    }
    // Held to what is left of the line, which after a price reduction on part
    // of it is more than the quantity left comes to at its price.
    const left = leftNet(line);
    const typed = parseNumber(entry.amount);
    const amount = typed === null ? defaultAmount(line, quantity, digits) : toMinor(typed, digits);
    if (!(amount > 0)) {
      lineErrors[i] = { amount: 'Enter an amount greater than zero.' };
    } else if (amount > left) {
      lineErrors[i] = { amount: `Only ${money(left)} is left to credit on this line.` };
    } else {
      planned.push({
        line: i,
        quantity,
        amount,
        restock: entry.restock && line.isProduct,
      });
    }
  });
  const trimmed = reason.trim();
  const reasonError = !trimmed
    ? 'Say why you are crediting this invoice.'
    : trimmed.length > MAX_REASON
      ? `Keep the reason under ${MAX_REASON} characters.`
      : null;
  const formError =
    planned.length === 0 && Object.keys(lineErrors).length === 0
      ? 'Enter a quantity on at least one line.'
      : null;
  return { planned, lineErrors, reasonError, formError };
}

/** The `issueCreditNote` payload. */
export function creditNoteRequest(
  invoiceId: string,
  reason: string,
  planned: readonly PlannedCredit[],
  digits: number,
): Record<string, unknown> {
  return {
    invoice_id: invoiceId,
    reason: reason.trim(),
    lines: planned.map((p) => ({
      line: p.line,
      quantity: p.quantity,
      amount: p.amount / 10 ** digits,
      ...(p.restock ? { restock: true } : {}),
    })),
  };
}

export interface CreditEstimate {
  /** The credited lines, before tax and the invoice discount. */
  readonly lines: number;
  /** The note's share of the invoice's own discount. */
  readonly discount: number;
  /** About what the note will total with tax; exact when it credits the last of the invoice. */
  readonly total: number;
  /** What the invoice's earlier credit notes total. */
  readonly creditedBefore: number;
  /** What is left of the invoice to credit. */
  readonly leftToCredit: number;
}

/**
 * What the note will come to: its lines, its share of the invoice discount
 * (the rest of it on the note that credits the last of the invoice), and tax
 * at the invoice's own rate. The server works out the tax exactly.
 */
export function creditEstimate(
  invoice: ErpRecord,
  lines: readonly CreditableLine[],
  planned: readonly PlannedCredit[],
  notes: readonly ErpRecord[],
  digits: number,
): CreditEstimate {
  const counted = notes.filter(creditNoteCounts);
  const total = toMinor(num(invoice['total']), digits);
  const creditedBefore = counted.reduce((sum, n) => sum + toMinor(num(n['total']), digits), 0);
  const leftToCredit = Math.max(0, total - creditedBefore);
  const net = planned.reduce((sum, p) => sum + p.amount, 0);
  const taken = new Map<number, number>();
  for (const p of planned) taken.set(p.line, (taken.get(p.line) ?? 0) + p.amount);
  const last = net > 0 && lines.every((line) => leftNet(line) - (taken.get(line.index) ?? 0) <= 0);
  const invoiceNet = lines.reduce((sum, line) => sum + line.net, 0);
  const invoiceDiscount = toMinor(num(invoice['discount']), digits);
  const discountLeft = Math.max(
    0,
    invoiceDiscount - counted.reduce((sum, n) => sum + toMinor(num(n['discount']), digits), 0),
  );
  let discount = 0;
  if (invoiceDiscount > 0 && invoiceNet > 0 && net > 0) {
    discount = last ? discountLeft : Math.round((invoiceDiscount * net) / invoiceNet);
    discount = Math.max(0, Math.min(discount, discountLeft, net));
  }
  const base = invoiceNet - invoiceDiscount;
  const withTax = base > 0 ? Math.round(((net - discount) * total) / base) : net - discount;
  return {
    lines: net,
    discount,
    total: last ? leftToCredit : Math.min(withTax, leftToCredit),
    creditedBefore,
    leftToCredit,
  };
}

/** Where the credit goes once issued: off what the invoice still owes, the rest to the customer. */
export function creditOutcome(
  invoice: ErpRecord,
  estimate: number,
  digits: number,
): { readonly offInvoice: number; readonly toCustomer: number } {
  const owed = Math.max(0, toMinor(num(invoice['balance_due']), digits));
  const offInvoice = Math.min(owed, estimate);
  return { offInvoice, toCustomer: Math.max(0, estimate - offInvoice) };
}

/** `issueCreditNote`'s answer. */
export interface IssuedCreditNote {
  readonly credit_note_id?: string;
  readonly credit_note_number?: string;
  readonly invoice_number?: string;
  readonly total?: number;
  readonly applied_to_invoice?: number;
  readonly applied_elsewhere?: number;
  readonly on_account?: number;
}

/** The toast after issuing: the note, and where its credit went. */
export function issuedCreditText(
  result: IssuedCreditNote,
  money: (value: number) => string,
): string {
  const number = text(result.credit_note_number);
  const head = `${number ? `Credit note ${number}` : 'Credit note'} issued for ${money(num(result.total))}`;
  const parts = [
    num(result.applied_to_invoice) > 0
      ? `${money(num(result.applied_to_invoice))} off ${text(result.invoice_number) || 'the invoice'}`
      : '',
    num(result.applied_elsewhere) > 0
      ? `${money(num(result.applied_elsewhere))} off the customer's other invoices`
      : '',
    num(result.on_account) > 0 ? `${money(num(result.on_account))} on the customer's account` : '',
  ].filter(Boolean);
  return parts.length ? `${head}: ${parts.join(', ')}.` : `${head}.`;
}

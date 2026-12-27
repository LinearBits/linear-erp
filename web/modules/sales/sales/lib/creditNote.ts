import type { ErpRecord } from '@erp/kit/entity';
import {
  NO_PICKS,
  picksError,
  picksPayload,
  resolvePicks,
  type BatchPick,
  type LinePicks,
  type ResolvedPicks,
  type TrackingOptions,
} from '@erp/kit/trackingPicks';
import { num, text } from './documents';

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
  readonly creditableQty: number;
  readonly defaultAmount: number;
  /** The serial numbers and batches it shipped that have not come back. */
  readonly serialNumbers?: readonly string[];
  readonly batches?: readonly BatchPick[];
}

export const leftNet = (line: Pick<CreditableLine, 'net' | 'creditedNet'>) =>
  Math.max(0, line.net - line.creditedNet);

export interface CreditNotePreview {
  readonly lines: readonly CreditableLine[];
  readonly estimate: CreditEstimate;
}

export interface CreditDraftLine {
  readonly quantity: string;
  readonly amount: string;
  readonly restock: boolean;
  readonly automatic?: boolean;
  /** Which of the tracked units come back, when chosen by hand. */
  readonly picks?: LinePicks;
}

/** What the line can take back by serial number or batch, or null when it names none. */
export function returnable(line: CreditableLine): TrackingOptions | null {
  const serials = line.serialNumbers?.length ? line.serialNumbers : null;
  const batches = line.batches?.length
    ? line.batches.map((b) => ({
        batchNumber: b.batch_number,
        expiryDate: '',
        quantity: b.quantity,
      }))
    : null;
  return serials || batches ? { serials, serialCount: serials?.length ?? 0, batches } : null;
}

/** The units that come back: those chosen, else all that are left when there is no choice. */
export function returnedUnits(options: TrackingOptions, draft: CreditDraftLine): ResolvedPicks {
  return resolvePicks(options, draft.picks ?? NO_PICKS, Number(draft.quantity) || 0, 'certain');
}

/** Every line credited in full of what is left: the form's starting point. */
export function fullCreditDraft(
  lines: readonly CreditableLine[],
  digits: number,
): readonly CreditDraftLine[] {
  return lines.map((line) =>
    leftNet(line) > 0
      ? {
          quantity: quantityInput(line.creditableQty),
          amount: minorInput(line.defaultAmount, digits),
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

export function withQuantity(draft: CreditDraftLine, value: string): CreditDraftLine {
  const selected = Number(value) > 0;
  return {
    quantity: value,
    amount: '',
    restock: selected && draft.restock,
    automatic: selected,
    ...(draft.picks ? { picks: draft.picks } : {}),
  };
}

export interface CreditLineError {
  readonly quantity?: string;
  readonly amount?: string;
  readonly units?: string;
}

export interface PlannedCredit {
  readonly line: number;
  readonly quantity: number;
  readonly amount?: number;
  readonly restock: boolean;
  readonly units?: ResolvedPicks;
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
    const most = line.creditableQty;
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
      lineErrors[i] = {
        quantity: `Only ${quantityInput(restockable)} left to put back in stock.`,
      };
      return;
    }
    const options = entry.restock && line.isProduct ? returnable(line) : null;
    const units = options ? returnedUnits(options, entry) : undefined;
    const unitsError = options && units ? picksError(options, units, quantity) : null;
    if (unitsError) {
      lineErrors[i] = { units: unitsError };
      return;
    }
    // Held to what is left of the line, which after a price reduction on part
    // of it is more than the quantity left comes to at its price.
    const left = leftNet(line);
    const typed = parseNumber(entry.amount);
    const amount = typed === null ? undefined : toMinor(typed, digits);
    if (amount !== undefined && !(amount > 0)) {
      lineErrors[i] = { amount: 'Enter an amount greater than zero.' };
    } else if (amount !== undefined && amount > left) {
      lineErrors[i] = {
        amount: `Only ${money(left)} is left to credit on this line.`,
      };
    } else {
      planned.push({
        line: i,
        quantity,
        ...(amount === undefined ? {} : { amount }),
        restock: entry.restock && line.isProduct,
        ...(units ? { units } : {}),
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
  draft = false,
): Record<string, unknown> {
  return {
    invoice_id: invoiceId,
    reason: reason.trim(),
    ...(draft ? { draft: true } : {}),
    lines: planned.map((p) => ({
      line: p.line,
      quantity: p.quantity,
      ...(p.amount === undefined ? {} : { amount: p.amount / 10 ** digits }),
      ...(p.restock ? { restock: true } : {}),
      ...(p.units ? picksPayload(p.units) : {}),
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

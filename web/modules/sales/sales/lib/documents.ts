import { erpModulePath } from '@erp/erpPaths';
import { localDayOf } from '@erp/kit/days';
import { currencyMinorUnits } from '@erp/kit/format';
import { packLabel, packsOfLine } from '@erp/kit/itemUnits';
import { linePicksText } from '@erp/kit/trackingPicks';
import type { ErpEntityAction, ErpFieldOption, ErpRecord, ErpTone } from '@erp/kit/entity';
import {
  CREDIT_NOTE_ACTIONS,
  INVOICE_ACTIONS,
  QUOTATION_ACTIONS,
  SALES_ORDER_ACTIONS,
  SHIP_FROM_WAREHOUSE,
} from './actions';
import {
  CREDIT_NOTE_STATUSES,
  INVOICE_SOURCES,
  INVOICE_STATUSES,
  QUOTATION_STATUSES,
  SALES_ORDER_STATUSES,
} from './statuses';

/**
 * Sales documents (quotation, sales order, invoice, credit note) as one shape
 * for the document page: which entity and columns each kind uses, its lines
 * and totals read from the record, and an invoice's payment state. The
 * documents linked to one live in `documentLinks.ts`.
 */

export type DocumentKind = 'quotation' | 'order' | 'invoice' | 'credit-note';

export interface DocumentSpec {
  readonly kind: DocumentKind;
  readonly entity: 'Quotation' | 'SalesOrder' | 'Invoice';
  /** The list surface in the sales module. */
  readonly surface: 'quotations' | 'orders' | 'invoices' | 'credit-notes';
  /** The document page (the surface's `recordPage`). */
  readonly page: DocumentKind;
  readonly title: string;
  readonly resource: 'quotations' | 'sales_orders' | 'invoices';
  readonly numberField: string;
  readonly dateField: string;
  readonly dueField: string | null;
  readonly dueLabel: string;
  readonly discountKey: string;
  readonly taxKey: string;
  /** `emailSalesDocument`'s `document` value. */
  readonly emailDocument: 'quotation' | 'sales_order' | 'invoice';
  readonly statuses: readonly ErpFieldOption[];
  readonly actions: readonly ErpEntityAction[];
}

export const DOCUMENT_SPECS: Readonly<Record<DocumentKind, DocumentSpec>> = {
  quotation: {
    kind: 'quotation',
    entity: 'Quotation',
    surface: 'quotations',
    page: 'quotation',
    title: 'Quotation',
    resource: 'quotations',
    numberField: 'quotation_number',
    dateField: 'created_at',
    dueField: 'valid_until',
    dueLabel: 'Valid until',
    discountKey: 'discount_amount',
    taxKey: 'tax_amount',
    emailDocument: 'quotation',
    statuses: QUOTATION_STATUSES,
    actions: QUOTATION_ACTIONS,
  },
  order: {
    kind: 'order',
    entity: 'SalesOrder',
    surface: 'orders',
    page: 'order',
    title: 'Sales order',
    resource: 'sales_orders',
    numberField: 'order_number',
    dateField: 'order_date',
    dueField: 'delivery_date',
    dueLabel: 'Delivery',
    discountKey: 'discount_amount',
    taxKey: 'tax_amount',
    emailDocument: 'sales_order',
    statuses: SALES_ORDER_STATUSES,
    actions: SALES_ORDER_ACTIONS.map((action) =>
      action.id === 'invoice'
        ? {
            ...action,
            confirm: 'Creates the invoice for this order at its agreed prices.',
            input: SHIP_FROM_WAREHOUSE,
          }
        : action,
    ),
  },
  invoice: {
    kind: 'invoice',
    entity: 'Invoice',
    surface: 'invoices',
    page: 'invoice',
    title: 'Invoice',
    resource: 'invoices',
    numberField: 'invoice_number',
    dateField: 'invoice_date',
    dueField: 'due_at',
    dueLabel: 'Due',
    discountKey: 'discount',
    taxKey: 'tax',
    emailDocument: 'invoice',
    statuses: INVOICE_STATUSES,
    actions: INVOICE_ACTIONS,
  },
  'credit-note': {
    kind: 'credit-note',
    entity: 'Invoice',
    surface: 'credit-notes',
    page: 'credit-note',
    title: 'Credit note',
    resource: 'invoices',
    numberField: 'invoice_number',
    dateField: 'invoice_date',
    dueField: null,
    dueLabel: '',
    discountKey: 'discount',
    taxKey: 'tax',
    emailDocument: 'invoice',
    statuses: CREDIT_NOTE_STATUSES,
    actions: CREDIT_NOTE_ACTIONS,
  },
};

export const num = (value: unknown): number => {
  const n = typeof value === 'string' && value.trim() === '' ? Number.NaN : Number(value);
  return Number.isFinite(n) ? n : 0;
};

export const text = (value: unknown): string =>
  typeof value === 'string' && value.trim() ? value.trim() : '';

function finite(value: unknown): number | null {
  if (value === null || value === undefined || value === '') return null;
  const n = Number(value);
  return Number.isFinite(n) ? n : null;
}

/**
 * Where a document booked by another system came from ("Linear Learn ·
 * Stripe"), with that system's reference; null for one entered in the ERP.
 */
export function documentSource(record: ErpRecord): { label: string; reference: string } | null {
  const source = text(record['external_source']);
  if (!source) return null;
  const option = INVOICE_SOURCES.find((o) => o.value === source);
  return { label: option?.label ?? source, reference: text(record['external_ref']) };
}

/** A record's status option, or a plain one for a value the list does not know. */
export function statusOptionOf(spec: DocumentSpec, record: ErpRecord): ErpFieldOption {
  const value = String(record['status'] ?? '').toLowerCase();
  return (
    spec.statuses.find((option) => option.value === value) ?? {
      value,
      label: value ? value.replace(/_/g, ' ') : '—',
      tone: 'neutral',
    }
  );
}

export function documentNumber(spec: DocumentSpec, record: ErpRecord): string {
  return text(record[spec.numberField]);
}

/** "Quotation Q-0012", or "Draft invoice" before the server numbers it. */
export function documentTitle(spec: DocumentSpec, record: ErpRecord): string {
  const number = documentNumber(spec, record);
  return number ? `${spec.title} ${number}` : `Draft ${spec.title.toLowerCase()}`;
}

interface DocumentLine {
  readonly key: string;
  readonly name: string;
  readonly detail: string;
  /** As it was entered: in packs, with the price of one, for a line in packs. */
  readonly quantity: number;
  readonly unit: string;
  readonly unitPrice: number;
  /** The line's own discount, as an amount. */
  readonly discount: number;
  /** After the line discount, before tax. */
  readonly net: number;
  readonly tax: number;
}

export function rawItems(value: unknown): unknown[] {
  if (Array.isArray(value)) return value;
  if (typeof value === 'string' && value.trim().startsWith('[')) {
    try {
      const parsed: unknown = JSON.parse(value);
      return Array.isArray(parsed) ? parsed : [];
    } catch {
      return [];
    }
  }
  if (value && typeof value === 'object' && Array.isArray((value as { items?: unknown }).items)) {
    return (value as { items: unknown[] }).items;
  }
  return [];
}

/**
 * The record's `items` as printable lines. Documents written by the ERP's
 * pricing carry `subtotal` (after the line discount) and `tax_amount`; till
 * invoices carry `line_total` and `tax_total`; older rows only quantity and
 * price, so the net is worked out when no stated amount is there.
 *
 * A till line is stored as paid, after its share of every discount of the sale
 * and before tax. It is listed at the price asked, as on the PDF: the discount
 * is taken off once, under the lines.
 */
export function documentLines(record: ErpRecord): readonly DocumentLine[] {
  const inclusive = tillPricesIncludeTax(record);
  return rawItems(record['items'])
    .filter((item): item is Record<string, unknown> => !!item && typeof item === 'object')
    .map((item, index) => {
      const packed = packsOfLine(item as ErpRecord);
      const quantity = packed?.count ?? num(item['quantity'] ?? item['qty']);
      const unitPrice = packed?.price ?? num(item['unit_price'] ?? item['price']);
      const gross = quantity * unitPrice;
      const hasDiscount =
        item['discount'] !== undefined && item['discount'] !== null && item['discount'] !== '';
      const rawDiscount = num(
        hasDiscount ? item['discount'] : (item['discount_total'] ?? item['discount_amount']),
      );
      const percent =
        hasDiscount && text(item['discount_type']).toLowerCase().startsWith('percent');
      const discount = percent ? (gross * rawDiscount) / 100 : rawDiscount;
      const subtotal = finite(item['subtotal']);
      const paid = finite(item['line_total']);
      const stated = paid ?? finite(item['total']);
      const tax = num(item['tax_amount'] ?? item['tax_total'] ?? item['tax']);
      const reduced = finite(item['discount_total']);
      const listed =
        finite(record['total']) !== null && subtotal === null && paid !== null && reduced !== null
          ? paid + reduced
          : null;
      const name =
        text(item['product_name']) ||
        text(item['item_name']) ||
        text(item['name']) ||
        text(item['description']) ||
        `Line ${index + 1}`;
      const description = text(item['description']);
      const sku = text(item['sku']);
      return {
        key: text(item['id']) || `${index}`,
        name,
        detail: [sku, description && description !== name ? description : '', linePicksText(item)]
          .filter(Boolean)
          .join(' · '),
        quantity,
        unit: packed ? packLabel(packed.unit) : text(item['unit_of_measure']),
        unitPrice:
          listed !== null && quantity > 0 ? (listed + (inclusive ? tax : 0)) / quantity : unitPrice,
        discount: listed !== null ? 0 : discount,
        net:
          listed ??
          subtotal ??
          (stated !== null && stated > 0 ? stated : Math.max(0, gross - discount)),
        tax,
      };
    });
}

/**
 * Whether the lines' prices already hold their tax, while their amounts are
 * before tax: price times quantity then is not the amount, so the paper says so.
 */
export function pricesIncludeTax(lines: readonly DocumentLine[], currency?: string): boolean {
  const unit = 1 / 10 ** currencyMinorUnits(currency);
  return lines.some(
    (line) =>
      line.tax >= unit &&
      Math.abs(line.quantity * line.unitPrice - line.discount - line.net - line.tax) < 2 * unit,
  );
}

/** Whether the sale's total is its subtotal less the discount, the tax inside it. */
function tillPricesIncludeTax(sale: ErpRecord): boolean {
  const tax = num(sale['tax']);
  const net = num(sale['subtotal']) - num(sale['discount']);
  const total = num(sale['total']);
  return tax > 0 && Math.abs(total - net) < Math.abs(total - (net + tax));
}

export interface DocumentTotals {
  readonly subtotal: number;
  readonly discount: number;
  readonly tax: number;
  readonly total: number;
  /** Invoices only. */
  readonly paid: number | null;
  readonly balance: number | null;
}

/**
 * The header totals the server stored, with the lines' sum when a subtotal is
 * missing. The subtotal shown is before the header discount, so the rows add
 * up: server-priced documents store it after the discount, till sales before.
 */
export function documentTotals(spec: DocumentSpec, record: ErpRecord): DocumentTotals {
  const lines = documentLines(record);
  const discount = num(record[spec.discountKey]);
  const tax = finite(record[spec.taxKey]) ?? lines.reduce((sum, line) => sum + line.tax, 0);
  const stored = finite(record['total']);
  const subtotal =
    stored !== null
      ? Math.round((stored - tax + discount) * 1e4) / 1e4
      : (finite(record['subtotal']) ?? lines.reduce((sum, line) => sum + line.net, 0));
  const total = stored ?? Math.max(0, subtotal - discount + tax);
  const isInvoice = spec.entity === 'Invoice';
  const paid = isInvoice ? num(record['amount_paid']) : null;
  const balance = isInvoice
    ? (finite(record['balance_due']) ?? Math.max(0, total - (paid ?? 0)))
    : null;
  return { subtotal, discount, tax, total, paid, balance };
}

export interface PaymentState {
  readonly label: string;
  readonly tone: ErpTone;
  readonly paid: number;
  readonly balance: number;
  readonly total: number;
  /** 0–1 of the total paid. */
  readonly share: number;
  /** Days past due while money is still owed; null when not overdue. */
  readonly overdueDays: number | null;
  /** Money can still be recorded against it. */
  readonly payable: boolean;
}

const OPEN_INVOICE = new Set(['sent', 'partially_paid', 'overdue']);
const DAY_MS = 86_400_000;

/** Days from `from` to `to` (`YYYY-MM-DD`), negative when `to` is earlier. */
export function dayDiff(from: string, to: string): number {
  return Math.round((Date.parse(`${to}T00:00:00Z`) - Date.parse(`${from}T00:00:00Z`)) / DAY_MS);
}

/**
 * The calendar day an invoice falls due: a date as entered (or stored as UTC
 * midnight) is that day; an instant (issued plus its payment terms) is the
 * day it falls on in the company's time zone, as the server reads it.
 */
export function dueDayOf(value: unknown): string {
  const raw = text(value);
  const at = Date.parse(raw);
  if (raw.length > 10 && !Number.isNaN(at) && at % DAY_MS === 0) {
    return new Date(at).toISOString().slice(0, 10);
  }
  return localDayOf(raw) ?? '';
}

/** Where an invoice stands with its money on `today` (`YYYY-MM-DD`). */
export function paymentState(invoice: ErpRecord, today: string): PaymentState {
  const status = String(invoice['status'] ?? '').toLowerCase();
  const total = num(invoice['total']);
  const paid = num(invoice['amount_paid']);
  const balance = finite(invoice['balance_due']) ?? Math.max(0, total - paid);
  const share = total > 0 ? Math.min(1, Math.max(0, (total - balance) / total)) : 0;
  const open = OPEN_INVOICE.has(status) && balance > 0;
  const due = dueDayOf(invoice['due_at']);
  const overdueDays = open && due !== '' && due < today ? dayDiff(due, today) : null;
  const base = { paid: total - balance, balance, total, share, overdueDays, payable: open };
  if (status === 'draft') return { ...base, label: 'Not issued', tone: 'neutral', payable: false };
  if (status === 'cancelled') return { ...base, label: 'Cancelled', tone: 'neutral' };
  if (status === 'voided') return { ...base, label: 'Voided', tone: 'bad' };
  if (status === 'paid' || (OPEN_INVOICE.has(status) && balance <= 0)) {
    return { ...base, label: 'Paid', tone: 'good', payable: false };
  }
  if (overdueDays !== null) return { ...base, label: 'Overdue', tone: 'bad' };
  if (share > 0) return { ...base, label: 'Partly paid', tone: 'warn' };
  return { ...base, label: 'Unpaid', tone: 'accent' };
}

function roundMoney(value: number, decimals: number): number {
  if (!Number.isFinite(value)) return value;
  const textValue = String(Math.abs(value));
  const scaled = textValue.includes('e')
    ? Math.abs(value) * 10 ** decimals
    : Number(`${textValue}e${decimals}`);
  return ((value < 0 ? -1 : 1) * Math.round(scaled)) / 10 ** decimals;
}

/**
 * Finance's "Record payment" for an invoice: it reads `kind`, `party`,
 * `invoice` and `amount` and fills its form from them.
 */
export function recordPaymentPath(invoice: ErpRecord, balance: number): string {
  const params = new URLSearchParams({ kind: 'receipt' });
  const customer = text(invoice['customer_id']);
  if (customer) params.set('party', customer);
  if (typeof invoice.id === 'string' && invoice.id) params.set('invoice', invoice.id);
  // To the invoice currency's minor unit: a KWD balance of 12.345 is not 12.35.
  const digits = currencyMinorUnits(text(invoice['currency']));
  const amount = roundMoney(balance, digits);
  if (amount > 0) params.set('amount', String(amount));
  return `${erpModulePath('finance', 'record-payment')}?${params.toString()}`;
}

/** A document's own page in the sales module. */
export function documentPath(kind: DocumentKind, id: string): string {
  return `${erpModulePath('sales', DOCUMENT_SPECS[kind].page)}?id=${encodeURIComponent(id)}`;
}

/** What a sales invoice record is: a credit note or a customer invoice. */
export function invoiceKind(record: ErpRecord): DocumentKind {
  return text(record['invoice_type']) === 'credit_note' ? 'credit-note' : 'invoice';
}

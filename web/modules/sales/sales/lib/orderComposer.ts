import { isCustomFieldKey } from '@erp-platform/api/customFields';
import { inputValueOf, type ErpRecord } from '@erp/kit/entity';
import { DEFAULT_DOCUMENT_CURRENCIES } from '@erp/kit/formDefaults';
import { packsOfLine, packValues, unitsIn, type ItemUnit } from '@erp/kit/itemUnits';
import { composerFields } from './composerFields';
import { num, rawItems, text, type DocumentKind } from './documents';
import { nextKey } from './priceListItems';

export type DocKind = 'Quotation' | 'SalesOrder' | 'Invoice';

export const DOC_KINDS: Readonly<
  Record<
    DocKind,
    {
      readonly page: DocumentKind;
      readonly label: string;
      readonly resource: string;
      /** The status whose lines and prices can still change. */
      readonly draft: string;
    }
  >
> = {
  Quotation: { page: 'quotation', label: 'Quotation', resource: 'quotations', draft: 'draft' },
  SalesOrder: { page: 'order', label: 'Sales order', resource: 'sales_orders', draft: 'pending' },
  Invoice: { page: 'invoice', label: 'Invoice', resource: 'invoices', draft: 'draft' },
};

export const KIND_OPTIONS = Object.keys(DOC_KINDS) as DocKind[];

export function docKindOf(type: string | null): DocKind {
  return type === 'invoice' ? 'Invoice' : type === 'order' ? 'SalesOrder' : 'Quotation';
}

export interface LineDraft {
  readonly id: string;
  readonly productId: string;
  readonly variantId: string;
  /** The catalog name of the picked product (an invoice line's fallback description). */
  readonly productName: string;
  readonly description: string;
  /** In `unit` when the line is in packs, else in the product's own unit. */
  readonly quantity: number;
  readonly unit: ItemUnit | null;
  /** For one of what `quantity` counts. */
  readonly unitPrice: number;
  /** Taken off the line: an amount, or a percent of it when `discountPercent`. */
  readonly discount: number;
  readonly discountPercent: boolean;
  /** The price was typed: a new quote (customer, quantity, variant) no longer replaces it. */
  readonly manualPrice: boolean;
  readonly pricing?: 'pending' | 'unavailable' | undefined;
  readonly variantPending?: boolean;
  /** The line as it was saved, for what the form does not show (its warehouse, booking, units). */
  readonly stored?: Readonly<Record<string, unknown>>;
}

export interface DocumentDraft {
  readonly customerId: string;
  readonly currency: string;
  readonly discount: string;
  readonly notes: string;
  /** The document's other fields as typed, by column (`composerFields`). */
  readonly fields: Readonly<Record<string, string>>;
  /** The company's own fields of the document a new one is copied from. */
  readonly custom?: Readonly<Record<string, string>>;
  readonly lines: readonly LineDraft[];
}

export const newLine = (): LineDraft => ({
  id: nextKey('line'),
  productId: '',
  variantId: '',
  productName: '',
  description: '',
  quantity: 1,
  unit: null,
  unitPrice: 0,
  discount: 0,
  discountPercent: true,
  manualPrice: false,
});

export const emptyDraft = (currency: string): DocumentDraft => ({
  customerId: '',
  currency,
  discount: '0',
  notes: '',
  fields: {},
  lines: [newLine()],
});

/** A new line never inherits a saved line's warehouse, serial numbers or batches. */
export function duplicateLine(line: LineDraft): LineDraft {
  const { stored: _stored, ...copy } = line;
  return { ...copy, id: nextKey('line') };
}

export function lineDiscount(line: LineDraft): number {
  const gross = (Number(line.quantity) || 0) * (Number(line.unitPrice) || 0);
  const off = Math.max(0, Number(line.discount) || 0);
  return Math.min(line.discountPercent ? (gross * off) / 100 : off, gross);
}

export const lineAmount = (line: LineDraft) =>
  (Number(line.quantity) || 0) * (Number(line.unitPrice) || 0) - lineDiscount(line);

/** What is wrong with the lines' discounts, or null. */
export function discountError(lines: readonly LineDraft[]): string | null {
  const at = lines.findIndex((line) => {
    const gross = (Number(line.quantity) || 0) * (Number(line.unitPrice) || 0);
    return line.discountPercent ? line.discount > 100 : line.discount > gross + 0.00005;
  });
  return at < 0 ? null : `The discount on line ${at + 1} is more than the line.`;
}

export const hasProductLines = (kind: DocKind) => kind !== 'Invoice';
const discountKey = (kind: DocKind) => (hasProductLines(kind) ? 'discount_amount' : 'discount');

/** What the draft still misses before it can be saved, or null. */
export function missingFrom(kind: DocKind, draft: DocumentDraft): string | null {
  const { lines } = draft;
  if (!draft.customerId) return 'Pick a customer';
  if (lines.some((l) => !l.productId && (hasProductLines(kind) || !l.description.trim())))
    return hasProductLines(kind)
      ? 'Pick a product on every line'
      : 'Give every line a product or a description';
  if (lines.some((l) => !(l.quantity > 0))) return 'Give every line a quantity above zero';
  if (lines.some((line) => line.productId && line.variantPending))
    return 'Choose a variant on every product that needs one';
  if (lines.some((line) => !Number.isFinite(line.unitPrice) || line.unitPrice < 0))
    return 'Enter a non-negative unit price on every line';
  if (
    lines.some(
      (line) =>
        !Number.isFinite(line.quantity) || line.quantity !== Number(line.quantity.toFixed(4)),
    )
  )
    return 'Use at most four decimal places for quantities';
  if (lines.some((line) => !Number.isFinite(line.discount) || line.discount < 0))
    return 'Enter a non-negative discount on every line';
  const discount = Number(draft.discount);
  const subtotal = lines.reduce((sum, line) => sum + lineAmount(line), 0);
  if (!Number.isFinite(discount) || discount < 0) return 'Enter a non-negative document discount';
  if (discount > subtotal + 0.00005)
    return 'Keep the document discount at or below the line subtotal';
  return null;
}

/** Whether the record's lines and prices can still be changed here. */
export function isEditable(kind: DocKind, record: ErpRecord): boolean {
  if (text(record['status']).toLowerCase() !== DOC_KINDS[kind].draft) return false;
  return kind !== 'Invoice' || isPlainInvoice(record);
}

/** Whether a copy of the record can be started. */
export const isCopyable = (kind: DocKind, record: ErpRecord): boolean =>
  rawItems(record['items']).length > 0 && (kind !== 'Invoice' || isPlainInvoice(record));

function isPlainInvoice(record: ErpRecord): boolean {
  const type = text(record['invoice_type']) || 'sales';
  return type === 'sales' && !text(record['sale_id']) && record['is_opening'] !== true;
}

/** An invoice of a sales order bills the order's lines at the order's prices: those stay as they are. */
export const billsOrder = (kind: DocKind, record: ErpRecord | null): boolean =>
  kind === 'Invoice' && !!record && !!text(record['sales_order_id']);

/** The calendar fields a copy starts without: they belong to the document they were set on. */
const NOT_COPIED = new Set(['valid_until', 'delivery_date', 'invoice_date', 'due_at', 'reference']);

/** What a line keeps from the saved one when it is copied to another document. */
const COPIED_LINE_KEYS = [
  'product_id',
  'unit_of_measure',
  'units_per_pack',
  'sku',
  'warehouse_id',
] as const;

/** What a save works out again from the line's quantity, unit, price and discount. */
const RECOMPUTED_LINE_KEYS = [
  'subtotal',
  'tax_amount',
  'taxes',
  'discount',
  'discount_type',
  'unit_price',
  'units_per_pack',
  'pack_quantity',
  'pack_price',
] as const;

function lineOf(kind: DocKind, raw: unknown, copy: boolean): LineDraft {
  const item = (raw && typeof raw === 'object' ? raw : {}) as Record<string, unknown>;
  const productId = text(item['product_id']);
  const name = text(item['product_name']);
  const stored = copy
    ? Object.fromEntries(COPIED_LINE_KEYS.flatMap((key) => (item[key] ? [[key, item[key]]] : [])))
    : item;
  const packs = packsOfLine(item);
  return {
    ...newLine(),
    productId,
    variantId: text(item['product_variant_id']) || text(item['variant_id']),
    productName: name,
    description: hasProductLines(kind) ? name : text(item['description']) || name,
    quantity: packs?.count ?? num(item['quantity']),
    unit: packs?.unit ?? null,
    unitPrice: packs?.price ?? num(item['unit_price']),
    discount: num(item['discount']),
    discountPercent:
      num(item['discount']) === 0 || text(item['discount_type']).toLowerCase() === 'percent',
    manualPrice: true,
    stored,
  };
}

/** The form for a saved document: to edit it, or to start a copy of it. */
export function draftFromRecord(
  kind: DocKind,
  record: ErpRecord,
  copy: boolean,
  currency: string,
): DocumentDraft {
  const lines = rawItems(record['items']).map((item) => lineOf(kind, item, copy));
  return {
    customerId: text(record['customer_id']),
    currency: text(record['currency']) || currency,
    discount: String(num(record[discountKey(kind)])),
    notes: text(record['notes']),
    fields: Object.fromEntries(
      composerFields(kind)
        .filter((field) => !copy || !NOT_COPIED.has(field.key))
        .map((field) => [field.key, inputValueOf(field, record[field.key])] as const)
        .filter(([, value]) => value !== ''),
    ),
    ...(copy
      ? {
          custom: Object.fromEntries(
            Object.entries(record)
              .filter(([key, value]) => isCustomFieldKey(key) && value !== null && value !== '')
              .map(([key, value]) => [key, String(value)]),
          ),
        }
      : {}),
    lines: lines.length ? lines : [newLine()],
  };
}

function itemPayload(kind: DocKind, line: LineDraft): Record<string, unknown> {
  const products = hasProductLines(kind);
  const description = line.description.trim() || (products ? '' : line.productName);
  const same = line.stored && text(line.stored['product_id']) === line.productId;
  const kept: Record<string, unknown> = same ? { ...line.stored } : {};
  const size = num(kept['units_per_pack']);
  // The line keeps the pack it was agreed in, though the product's changed since.
  const samePack =
    line.unit !== null &&
    size === line.unit.units &&
    text(kept['unit_of_measure']) === line.unit.name;
  if (size > 0) delete kept['unit_of_measure'];
  for (const key of RECOMPUTED_LINE_KEYS) delete kept[key];
  // Units were chosen for the quantity the line had.
  const priorVariant =
    text(line.stored?.['product_variant_id']) || text(line.stored?.['variant_id']);
  if (
    same &&
    (num(line.stored?.['quantity']) !== lineUnits(line) || priorVariant !== line.variantId)
  ) {
    delete kept['serial_numbers'];
    delete kept['batches'];
  }
  if (!products && line.stored) delete kept['product_name'];
  return {
    ...kept,
    product_id: line.productId || undefined,
    [products ? 'product_variant_id' : 'variant_id']: line.variantId || undefined,
    [products ? 'product_name' : 'description']: description || undefined,
    ...linePricing(line),
    ...(samePack ? { units_per_pack: size } : {}),
    ...(line.discount > 0
      ? {
          discount: line.discount,
          ...(line.discountPercent ? { discount_type: 'percent' } : {}),
        }
      : {}),
  };
}

function headerPayload(kind: DocKind, draft: DocumentDraft): Record<string, unknown> {
  return {
    customer_id: draft.customerId,
    items: draft.lines.map((line) => itemPayload(kind, line)),
    [discountKey(kind)]: Math.max(0, Number(draft.discount) || 0),
    ...(kind === 'SalesOrder' ? {} : { currency: draft.currency }),
    notes: draft.notes.trim(),
    ...Object.fromEntries(
      composerFields(kind).map((field) => [field.key, (draft.fields[field.key] ?? '').trim()]),
    ),
  };
}

/** A new document: what was left empty is not sent, so the server's defaults fill it. */
export function createPayload(kind: DocKind, draft: DocumentDraft): Record<string, unknown> {
  return Object.fromEntries(
    Object.entries(headerPayload(kind, draft)).filter(([, value]) => value !== ''),
  );
}

/** Only what the form changed since `before`; a cleared field is sent as null. */
export function updatePayload(
  kind: DocKind,
  before: DocumentDraft,
  draft: DocumentDraft,
): Record<string, unknown> {
  const old = headerPayload(kind, before);
  return Object.fromEntries(
    Object.entries(headerPayload(kind, draft))
      .filter(([key, value]) => JSON.stringify(value) !== JSON.stringify(old[key]))
      .map(([key, value]) => [key, value === '' ? null : value]),
  );
}

/** How much of the product's own unit the line comes to, which is what prices break on. */
export const lineUnits = (line: LineDraft) =>
  line.unit ? unitsIn(line.quantity, line.unit.units) : line.quantity;

/** The quantity and price a line saves: a pack's price stays the price of the pack. */
export const linePricing = (line: LineDraft): Record<string, unknown> => ({
  ...packValues(line.quantity, line.unit),
  [line.unit ? 'pack_price' : 'unit_price']: line.unitPrice,
});

/** What a draft holds that a save would keep; a fresh form reads the same as a saved one. */
export function draftSignature(draft: DocumentDraft): string {
  return JSON.stringify([
    draft.customerId,
    draft.currency,
    Number(draft.discount) || 0,
    draft.notes.trim(),
    Object.entries(draft.fields)
      .map(([key, value]) => [key, value.trim()] as const)
      .filter(([, value]) => value !== '')
      .toSorted(([a], [b]) => a.localeCompare(b)),
    draft.lines.map((l) => [
      l.productId,
      l.variantId,
      l.description.trim(),
      l.quantity,
      l.unit?.name ?? '',
      l.unitPrice,
      l.discount,
      l.discount > 0 && l.discountPercent,
    ]),
  ]);
}

/** The currencies the document may be in: the company's own first, then the ones Settings allows. */
export function currencyChoices(
  company: Readonly<Record<string, unknown>> | null | undefined,
  base: string,
  current: string,
): readonly string[] {
  let settings: unknown = company?.['settings'];
  if (typeof settings === 'string') {
    try {
      settings = JSON.parse(settings);
    } catch {
      settings = null;
    }
  }
  const chosen =
    settings && typeof settings === 'object'
      ? (settings as Record<string, unknown>)['document_currencies']
      : undefined;
  const allowed = !company
    ? []
    : Array.isArray(chosen)
      ? chosen.map((code) => String(code).toUpperCase())
      : [...DEFAULT_DOCUMENT_CURRENCIES];
  return [...new Set([base, current, ...allowed].filter(Boolean))];
}

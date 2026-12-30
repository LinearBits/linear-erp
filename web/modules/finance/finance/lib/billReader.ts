import { createEntity, erpRequest, listEntities, sendErpFile } from '@erp-platform/api/client';
import { addAttachment } from '@erp-platform/api/attachments';
import type { ErpEntityField } from '@erp/kit/entity';
import { isIsoDay } from '@erp/kit/days';
import { collectPages } from '@erp/kit/collectPages';
import { ErpApiError, unwrapData } from '@erp-platform/api/http';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { bookingFields, suggestedBooking, type Booking, type LastBooking } from './billBooking';

/** One line of a bill as printed. A figure the document does not show is null. */
interface ExtractedBillLine {
  readonly description: string;
  readonly sku?: string | undefined;
  readonly quantity: number | null;
  readonly unit_price: number | null;
  readonly discount: number | null;
  readonly amount: number | null;
}

/** What a supplier's bill says, read off the document (`POST /api/v1/ai/bill`). */
export interface ExtractedBill {
  readonly is_bill: boolean;
  readonly document_kind: string;
  readonly supplier_name: string;
  readonly supplier_tax_id?: string | undefined;
  readonly bill_number: string;
  readonly bill_date: string;
  readonly due_date: string;
  readonly currency: string;
  readonly payment_terms?: string | undefined;
  readonly purchase_order?: string | undefined;
  readonly lines: readonly ExtractedBillLine[];
  readonly subtotal: number | null;
  readonly discount: number | null;
  readonly tax: number | null;
  readonly other_charges: number | null;
  readonly total: number | null;
  readonly uncertain: readonly string[];
}

/** One thing the server verified about the reading by arithmetic. */
interface BillCheck {
  readonly code: string;
  readonly ok: boolean;
  readonly message: string;
}

export interface BillReading {
  readonly bill: ExtractedBill;
  readonly checks: readonly BillCheck[];
}

/** The server's limits (`modules/ai` bill reader): a PDF or one picture. */
const PDF_MAX_BYTES = 10 * 1024 * 1024;
const IMAGE_MAX_BYTES = 5 * 1024 * 1024;
const IMAGE_TYPES = ['.png', '.jpg', '.jpeg', '.webp', '.gif'];
export const BILL_FILE_ACCEPT = ['.pdf', ...IMAGE_TYPES].join(',');

function extensionOf(name: string): string {
  const dot = name.lastIndexOf('.');
  return dot < 0 ? '' : name.slice(dot).toLowerCase();
}

/** Why a file cannot be read as a bill, or null when it can be sent. */
export function fileProblem(file: { readonly name: string; readonly size: number }): string | null {
  const ext = extensionOf(file.name);
  const isImage = IMAGE_TYPES.includes(ext);
  if (ext !== '.pdf' && !isImage) return 'Choose a PDF or a picture (PNG, JPEG, WebP or GIF).';
  if (file.size === 0) return 'That file is empty.';
  if (isImage && file.size > IMAGE_MAX_BYTES) return 'A picture can be up to 5 MB.';
  if (file.size > PDF_MAX_BYTES) return 'A PDF can be up to 10 MB.';
  return null;
}

/** Whether this server can read documents at all: asked before a file is sent for nothing. */
async function readerSetUp(signal?: AbortSignal): Promise<boolean> {
  try {
    const status = unwrapData<{ readonly reason?: string }>(
      await erpRequest('/api/v1/ai/assistant', { method: 'GET', read: true, signal }),
    );
    return status.reason !== 'not_configured';
  } catch {
    // The question could not be asked: let the reading itself say what is wrong.
    return true;
  }
}

/** Has a document read. It is not stored: `saveBill` keeps it with the bill. */
export async function readBill(file: File, signal?: AbortSignal): Promise<BillReading> {
  if (!(await readerSetUp(signal))) throw new Error('Reading bills is not set up on this server.');
  return sendErpFile<BillReading>('/api/v1/ai/bill/files', file, file.name, {
    signal,
    // Sending a long scan and reading it takes longer than the default request timeout.
    timeoutMs: 240_000,
  });
}

/** A bill line being edited: what the ERP prices a line from. */
export interface DraftLine {
  readonly description: string;
  readonly quantity: string;
  readonly unitPrice: string;
  readonly discount: string;
  /** The tax rate the supplier charges on the line, in percent; empty taxes it by the company's rules. */
  readonly taxRate: string;
  /** Where the line is booked; null books it as the supplier's last bill did. */
  readonly booking: Booking | null;
  /** The branch, department or project the line is for; empty for none. */
  readonly costCenterId: string;
}

/** Whether the line prices include tax for this bill, or as the company setting says. */
export type PricesIncludeTax = 'company' | 'yes' | 'no';

/** The bill being reviewed, as form text. */
export interface BillDraft {
  readonly supplierId: string;
  readonly reference: string;
  readonly billDate: string;
  readonly dueDate: string;
  readonly currency: string;
  readonly notes: string;
  readonly pricesIncludeTax: PricesIncludeTax;
  readonly lines: readonly DraftLine[];
}

export const SUPPLIER: ErpEntityField = {
  key: 'supplier_id',
  label: 'Supplier',
  type: 'ref',
  refEntity: 'Vendor',
  required: true,
};
export const BILL_DATE: ErpEntityField = {
  key: 'invoice_date',
  label: 'Bill date',
  type: 'date',
  required: true,
};
export const DUE_DATE: ErpEntityField = { key: 'due_at', label: 'Due date', type: 'date' };
export const PRICES_INCLUDE_TAX: ErpEntityField = {
  key: 'prices_include_tax',
  label: 'Prices include tax',
  type: 'enum',
  required: true,
  options: [
    { value: 'company', label: 'As the company setting' },
    { value: 'yes', label: 'Yes' },
    { value: 'no', label: 'No' },
  ],
};

export const EMPTY_LINE: DraftLine = {
  description: '',
  quantity: '1',
  unitPrice: '',
  discount: '',
  taxRate: '',
  booking: null,
  costCenterId: '',
};

/** The form for a bill entered by hand: dated today, with one empty line. */
export function emptyDraft(today: string): BillDraft {
  return {
    supplierId: '',
    reference: '',
    billDate: today,
    dueDate: '',
    currency: '',
    notes: '',
    pricesIncludeTax: 'company',
    lines: [EMPTY_LINE],
  };
}

const text = (value: number | null | undefined) =>
  value === null || value === undefined ? '' : String(value);

/**
 * The form a reading starts as. A line the document prices only by its
 * amount is entered as one unit at that amount; nothing else is worked out.
 */
export function draftOf(bill: ExtractedBill): BillDraft {
  const notes = [
    bill.purchase_order ? `Purchase order ${bill.purchase_order}` : '',
    bill.payment_terms ? `Terms: ${bill.payment_terms}` : '',
  ].filter(Boolean);
  return {
    supplierId: '',
    reference: bill.bill_number,
    billDate: bill.bill_date,
    dueDate: bill.due_date,
    currency: bill.currency,
    notes: notes.join('. '),
    pricesIncludeTax: 'company',
    lines: bill.lines.map((line) => {
      const priced = line.unit_price !== null;
      return {
        description: line.description,
        quantity: priced ? text(line.quantity ?? 1) : '1',
        unitPrice: priced ? text(line.unit_price) : text(line.amount),
        discount: priced ? text(line.discount) : '',
        taxRate: '',
        booking: null,
        costCenterId: '',
      };
    }),
  };
}

const amountOf = (raw: string): number | null => {
  const value = raw.trim();
  if (!/^(?:\d+(?:\.\d*)?|\.\d+)$/.test(value)) return null;
  const amount = Number(value);
  return Number.isFinite(amount) ? amount : null;
};

export function lineAmount(line: DraftLine): number | null {
  const quantity = amountOf(line.quantity);
  const price = amountOf(line.unitPrice);
  const discount = line.discount.trim() ? amountOf(line.discount) : 0;
  if (!quantity || price === null || discount === null) return null;
  const amount = quantity * price - discount;
  return Number.isFinite(amount) && amount >= -1e-9 ? Math.max(amount, 0) : null;
}

/** What stops a draft from being saved, in the order of the form. */
export function draftProblems(draft: BillDraft): readonly string[] {
  const problems: string[] = [];
  if (!draft.supplierId) problems.push('Choose the supplier.');
  if (!isIsoDay(draft.billDate)) problems.push('Give the bill date.');
  if (draft.dueDate && !isIsoDay(draft.dueDate)) problems.push('Give a valid due date.');
  else if (draft.dueDate && draft.billDate && draft.dueDate < draft.billDate)
    problems.push('The due date is before the bill date.');
  if (draft.currency && !/^[A-Za-z]{3}$/.test(draft.currency.trim()))
    problems.push('The currency is a three-letter code, or empty for the company currency.');
  if (draft.lines.length === 0) problems.push('Add at least one line.');
  draft.lines.forEach((line, index) => {
    const quantity = amountOf(line.quantity);
    const price = amountOf(line.unitPrice);
    const discount = line.discount.trim() === '' ? 0 : amountOf(line.discount);
    if (!line.description.trim()) problems.push(`Line ${index + 1} needs a description.`);
    if (quantity === null || quantity <= 0)
      problems.push(`Line ${index + 1} needs a quantity above zero.`);
    if (price === null || price < 0) problems.push(`Line ${index + 1} needs a price.`);
    if (discount === null || discount < 0)
      problems.push(`Line ${index + 1} has a discount that is not an amount.`);
    else if (quantity && price !== null && lineAmount(line) === null)
      problems.push(`Line ${index + 1} has a discount above its price or an invalid amount.`);
    const rate = line.taxRate.trim() === '' ? 0 : amountOf(line.taxRate);
    if (rate === null || rate < 0 || rate > 100)
      problems.push(`Line ${index + 1} has a tax rate that is not between 0 and 100.`);
  });
  return problems;
}

/**
 * The supplier bill to create: an `Invoice` of type `purchase`, as a draft.
 * The ERP prices it from the lines with the company's tax rules, so no total
 * is sent. A currency is sent only when it is not the company's own, and
 * whether prices include tax only when the person chose it for this bill.
 * `last` is how the supplier's last bill was booked, for the lines left as it was.
 */
export function billPayload(
  draft: BillDraft,
  companyCurrency: string | undefined,
  last: LastBooking = [],
): Record<string, unknown> {
  const currency = draft.currency.trim().toUpperCase();
  return {
    invoice_type: 'purchase',
    status: 'draft',
    supplier_id: draft.supplierId,
    invoice_date: draft.billDate,
    ...(draft.dueDate ? { due_at: draft.dueDate } : {}),
    ...(draft.reference.trim() ? { supplier_invoice_ref: draft.reference.trim() } : {}),
    ...(currency && currency !== (companyCurrency ?? '').toUpperCase() ? { currency } : {}),
    ...(draft.notes.trim() ? { notes: draft.notes.trim() } : {}),
    ...(draft.pricesIncludeTax !== 'company'
      ? { raw_payload: { prices_include_tax: draft.pricesIncludeTax === 'yes' } }
      : {}),
    items: draft.lines.map((line) => {
      const discount = amountOf(line.discount) ?? 0;
      const taxRate = amountOf(line.taxRate);
      return {
        description: line.description.trim(),
        quantity: amountOf(line.quantity) ?? 0,
        unit_price: amountOf(line.unitPrice) ?? 0,
        ...(discount > 0 ? { discount } : {}),
        ...(taxRate !== null ? { tax_rate: taxRate } : {}),
        ...bookingFields(line.booking ?? suggestedBooking(last, line.description)),
        ...(line.costCenterId ? { cost_center_id: line.costCenterId } : {}),
      };
    }),
  };
}

export interface SupplierMatch {
  readonly id: string;
  readonly name: string;
}

const plain = (name: string) =>
  name
    .toLowerCase()
    .replace(/[^\p{L}\p{N}]+/gu, ' ')
    .trim();

/** Suppliers whose name is like the one on the bill; the first is an exact match when there is one. */
export async function findSuppliers(
  name: string,
  signal?: AbortSignal,
): Promise<readonly SupplierMatch[]> {
  const wanted = plain(name);
  if (!wanted) return [];
  const page = await listEntities('Vendor', {
    q: name.trim(),
    searchFields: ['name'],
    size: 8,
    fields: ['id', 'name'],
    signal,
  });
  const found = page.items.flatMap((item) =>
    typeof item.id === 'string' && typeof item['name'] === 'string'
      ? [{ id: item.id, name: item['name'] }]
      : [],
  );
  return [...found].sort(
    (a, b) => Number(plain(b.name) === wanted) - Number(plain(a.name) === wanted),
  );
}

/** The supplier to preselect: only one whose name is the bill's, never a near miss. */
export function sureSupplier(candidates: readonly SupplierMatch[], name: string): string {
  const wanted = plain(name);
  const exact = candidates.filter((candidate) => plain(candidate.name) === wanted);
  return exact.length === 1 && exact[0] ? exact[0].id : '';
}

export interface ExistingBill {
  readonly id: string;
  readonly number: string;
  readonly status: string;
}

/** A bill already entered for this supplier under the same supplier reference. */
export async function findDuplicate(
  supplierId: string,
  reference: string,
): Promise<ExistingBill | null> {
  if (!supplierId || !reference.trim()) return null;
  let hasMore = false;
  const matches = await collectPages(
    async (page, size) => {
      const result = await listEntities('Invoice', {
        page,
        size,
        sort: 'id',
        filter: {
          invoice_type: 'purchase',
          supplier_id: supplierId,
          supplier_invoice_ref: reference.trim(),
        },
        fields: ['id', 'invoice_number', 'status'],
      });
      hasMore = result.hasMore;
      return { items: result.items, total: result.total ?? result.items.length };
    },
    { size: 50, maxPages: Infinity },
  );
  const live = matches.items.find(
    (item) => item['status'] !== 'cancelled' && item['status'] !== 'voided',
  );
  if (
    !live &&
    !matches.truncated &&
    !hasMore &&
    new Set(matches.items.map((item) => item.id)).size === matches.items.length
  )
    return null;
  if (!live || typeof live.id !== 'string' || !live.id)
    throw new Error('Could not check every bill with this reference. Try again before saving.');
  return {
    id: live.id,
    number: typeof live['invoice_number'] === 'string' ? live['invoice_number'] : '',
    status: typeof live['status'] === 'string' ? live['status'] : '',
  };
}

export interface SavedBill {
  readonly id: string;
  readonly subtotal: number;
  readonly tax: number;
  readonly total: number;
  /** Whether the source document was attached to the bill; false when there was none. */
  readonly attached: boolean;
}

const figure = (value: unknown) =>
  typeof value === 'number' && Number.isFinite(value) ? value : 0;

export async function attachBillDocument(id: string, document: File): Promise<boolean> {
  try {
    await addAttachment('Invoice', id, document);
    return true;
  } catch {
    return false;
  }
}

/**
 * Saves the draft bill, then attaches the document it was read from, if any.
 * The bill stands whether or not the attachment does: `attached` says which.
 */
export async function saveBill(
  payload: Record<string, unknown>,
  document?: File,
): Promise<SavedBill> {
  const created = await createEntity('Invoice', payload);
  if (typeof created.id !== 'string') throw new ErpApiError('The bill was not saved.', 0);
  const attached = document ? await attachBillDocument(created.id, document) : false;
  invalidateErpResources('entity:Invoice:');
  return {
    id: created.id,
    subtotal: figure(created['subtotal']),
    tax: figure(created['tax']),
    total: figure(created['total']),
    attached,
  };
}

/** How far the ERP's total is from the document's, or null when they agree (or none was printed). */
export function totalGap(saved: number, printed: number | null): number | null {
  if (printed === null) return null;
  const gap = Math.round((saved - printed) * 100) / 100;
  return Math.abs(gap) < 0.01 ? null : gap;
}

function reasonOf(error: unknown): string | undefined {
  if (!(error instanceof ErpApiError)) return undefined;
  const details = error.details;
  if (details && typeof details === 'object' && 'reason' in details) {
    const reason = (details as { readonly reason?: unknown }).reason;
    return typeof reason === 'string' ? reason : undefined;
  }
  return undefined;
}

/** What to tell the person when a document could not be read. */
export function readingError(error: unknown): string {
  switch (reasonOf(error)) {
    case 'refused':
      return 'The document could not be read. Enter the bill by hand.';
    case 'not_configured':
      return 'Reading bills is not set up on this server.';
    default:
  }
  if (error instanceof ErpApiError && error.status === 429) {
    return 'The service is busy, or this workspace has used its AI budget for the month. Try again later.';
  }
  if (error instanceof ErpApiError && error.status === 403) {
    return 'Your role may not enter supplier bills.';
  }
  if (error instanceof Error && error.message.trim()) return error.message;
  return 'The document could not be read. Try again.';
}

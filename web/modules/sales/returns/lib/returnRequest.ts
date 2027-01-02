import { erpModulePath } from '@erp/erpPaths';
import type { ErpFieldOption, ErpRecord } from '@erp/kit/entity';
import { formatDecimal } from '@erp/kit/format';
import {
  NO_PICKS,
  picksError,
  picksPayload,
  resolvePicks,
  type LinePicks,
  type TrackingOptions,
} from '@erp/kit/trackingPicks';
import { RMA_CONDITIONS, RMA_DISPOSITIONS } from './statuses';

/**
 * A return request from the sale it is for to how it ends: the lines a sale or
 * invoice has left to return, what arrived of each in which condition, and the
 * refund, credit or replacement that settles it.
 */

export type Outcome = 'refund' | 'store_credit' | 'credit_note' | 'replacement';

interface UnitBatch {
  readonly batch_number: string;
  readonly quantity: number;
}

/** A line of the sale or invoice as `getRmaSource` gives it. */
export interface SourceLine {
  readonly line: number;
  readonly product_id?: string;
  readonly name: string;
  readonly sku?: string;
  readonly sold: number;
  readonly returnable: number;
  readonly unit_price: number;
  readonly serial_numbers?: readonly string[] | null;
  readonly batches?: readonly UnitBatch[] | null;
}

export interface ReturnSource {
  readonly sale_id?: string;
  readonly invoice_id?: string;
  readonly number: string;
  readonly customer_name?: string;
  readonly currency?: string;
  readonly outcomes: readonly Outcome[];
  readonly lines: readonly SourceLine[];
  readonly restocking_fee_percent: number;
  readonly suggested_outcome?: string;
}

export interface ReceivedPart {
  readonly quantity: number;
  readonly condition: string;
  readonly disposition: string;
  readonly serial_numbers?: readonly string[];
  readonly batches?: readonly UnitBatch[];
  readonly adjustments?: readonly { readonly id: string; readonly number: string }[];
}

/** One line of a request. */
export interface RequestItem {
  readonly id: string;
  readonly name: string;
  readonly sku: string;
  readonly quantity: number;
  readonly unitPrice: number;
  readonly sourceLine: number | null;
  readonly condition: string;
  readonly disposition: string;
  readonly received: readonly ReceivedPart[];
}

const text = (value: unknown): string => (typeof value === 'string' ? value.trim() : '');
const num = (value: unknown): number => {
  const n = Number(value);
  return Number.isFinite(n) ? n : 0;
};
const round = (value: number) => Math.round(value * 1e4) / 1e4;

export function returnQuantity(value: number): string {
  const rounded = round(value);
  const digits = String(rounded).split('.')[1]?.length ?? 0;
  return formatDecimal(rounded, digits);
}

export function matchesSourceLine(line: SourceLine, search: string): boolean {
  const query = search.trim().toLowerCase();
  if (!query) return true;
  return [
    line.name,
    line.sku ?? '',
    ...(line.serial_numbers ?? []),
    ...(line.batches ?? []).map((batch) => batch.batch_number),
  ].some((value) => value.toLowerCase().includes(query));
}

export function requestItem(row: ErpRecord): RequestItem {
  const received = Array.isArray(row['received']) ? (row['received'] as ReceivedPart[]) : [];
  const rawLine = row['source_line'];
  const parsedLine =
    rawLine === null || rawLine === undefined || rawLine === '' ? NaN : Number(rawLine);
  return {
    id: String(row.id ?? ''),
    name: text(row['product_name']) || 'Item',
    sku: text(row['sku']),
    quantity: num(row['quantity']),
    unitPrice: num(row['unit_price']),
    sourceLine: Number.isInteger(parsedLine) && parsedLine >= 0 ? parsedLine : null,
    condition: text(row['condition']) || 'opened',
    disposition: text(row['disposition']) || 'restock',
    received,
  };
}

const optionLabel = (options: readonly ErpFieldOption[], value: string) =>
  options.find((option) => option.value === value)?.label ?? value;

export const conditionLabel = (value: string) => optionLabel(RMA_CONDITIONS, value);
export const dispositionLabel = (value: string) => optionLabel(RMA_DISPOSITIONS, value);

/** A typed quantity: null when it is not a number the server takes. */
function quantityOf(value: string): number | null {
  const typed = value.trim();
  if (!typed) return 0;
  const n = Number(typed);
  return Number.isFinite(n) && n >= 0 && round(n) === n ? n : null;
}

const BAD_QUANTITY = 'Enter a quantity of 0 or more, with at most four decimals.';

export interface AskDraft {
  readonly quantity: string;
  readonly condition: string;
}

/** The goods a new request asks to return, or what is wrong with each. */
export function askedLines(
  lines: readonly SourceLine[],
  drafts: Readonly<Record<number, AskDraft>>,
): {
  readonly asked: readonly { line: number; quantity: number; condition: string }[];
  readonly errors: Readonly<Record<number, string>>;
} {
  const asked: { line: number; quantity: number; condition: string }[] = [];
  const errors: Record<number, string> = {};
  for (const line of lines) {
    const draft = drafts[line.line];
    if (!draft) continue;
    const quantity = quantityOf(draft.quantity);
    if (quantity === null) errors[line.line] = BAD_QUANTITY;
    else if (quantity > line.returnable)
      errors[line.line] = `Only ${returnQuantity(line.returnable)} can still come back.`;
    else if (quantity > 0) asked.push({ line: line.line, quantity, condition: draft.condition });
  }
  return { asked, errors };
}

/** One part of a line on the "what arrived" form. */
export interface PartDraft {
  readonly key: number;
  readonly quantity: string;
  readonly condition: string;
  readonly disposition: string;
  readonly picks: LinePicks;
}

export type ReceiveDraft = Readonly<Record<string, readonly PartDraft[]>>;

/** What was recorded as arrived, or everything that was approved when nothing was yet. */
export function startReceive(items: readonly RequestItem[]): ReceiveDraft {
  return Object.fromEntries(
    items.map((item) => [
      item.id,
      item.received.length > 0
        ? item.received.map((part, key) => ({
            key,
            quantity: String(part.quantity),
            condition: part.condition,
            disposition: part.disposition,
            picks: {
              serials: part.serial_numbers?.length ? part.serial_numbers : null,
              batches: part.batches?.length
                ? Object.fromEntries(part.batches.map((b) => [b.batch_number, String(b.quantity)]))
                : null,
            },
          }))
        : [
            {
              key: 0,
              quantity: String(item.quantity),
              condition: item.condition,
              disposition: item.disposition,
              picks: NO_PICKS,
            },
          ],
    ]),
  );
}

/** Another part of a line: what is left of it, for the user to say in which condition. */
export function addedPart(item: RequestItem, parts: readonly PartDraft[]): PartDraft {
  const listed = parts.reduce((sum, part) => sum + (quantityOf(part.quantity) ?? 0), 0);
  return {
    key: Math.max(-1, ...parts.map((part) => part.key)) + 1,
    quantity: String(round(Math.max(0, item.quantity - listed))),
    condition: 'damaged',
    disposition: 'scrap',
    picks: NO_PICKS,
  };
}

/** The serial numbers and batches of a line the customer still has; null for goods without either. */
export function unitsOf(line: SourceLine | undefined): TrackingOptions | null {
  const serials = line?.serial_numbers?.length ? line.serial_numbers : null;
  const batches = line?.batches?.length
    ? line.batches.map((b) => ({
        batchNumber: b.batch_number,
        expiryDate: '',
        quantity: b.quantity,
      }))
    : null;
  return serials || batches ? { serials, serialCount: serials?.length ?? 0, batches } : null;
}

export interface PartError {
  readonly quantity?: string | undefined;
  readonly units?: string | undefined;
}

export interface ReceiveCheck {
  readonly lines: readonly { item_id: string; parts: readonly Record<string, unknown>[] }[];
  readonly arrived: number;
  readonly remaining: Readonly<Record<string, number>>;
  /** By `<item id>:<part key>`. */
  readonly errors: Readonly<Record<string, PartError>>;
  /** By item id. */
  readonly itemErrors: Readonly<Record<string, string>>;
}

/** The `receiveRmaRequest` lines of a draft, or what is wrong with it. */
export function checkReceive(
  items: readonly RequestItem[],
  draft: ReceiveDraft,
  source: readonly SourceLine[] | undefined,
): ReceiveCheck {
  const errors: Record<string, PartError> = {};
  const itemErrors: Record<string, string> = {};
  const remaining: Record<string, number> = {};
  let arrived = 0;
  const sourceByLine = source ? new Map(source.map((line) => [line.line, line])) : null;
  const lines = items.map((item) => {
    const units = unitsOf(
      item.sourceLine === null ? undefined : sourceByLine?.get(item.sourceLine),
    );
    const named = new Set<string>();
    const batchAllocated = new Map<string, number>();
    const batchAvailable = new Map(
      (units?.batches ?? []).map((batch) => [batch.batchNumber, batch.quantity]),
    );
    let total = 0;
    const parts = (draft[item.id] ?? []).flatMap((part) => {
      const key = `${item.id}:${part.key}`;
      const quantity = quantityOf(part.quantity);
      if (quantity === null) {
        errors[key] = { quantity: BAD_QUANTITY };
        return [];
      }
      if (quantity === 0) return [];
      total += quantity;
      const chosen = units ? resolvePicks(units, part.picks, quantity, 'certain') : null;
      const wrong = units && chosen ? picksError(units, chosen, quantity) : null;
      const twice = chosen?.serials.find((serial) => named.has(serial));
      chosen?.serials.forEach((serial) => named.add(serial));
      let overBatch: string | null = null;
      for (const batch of chosen?.batches ?? []) {
        const next = round((batchAllocated.get(batch.batch_number) ?? 0) + batch.quantity);
        batchAllocated.set(batch.batch_number, next);
        const most = batchAvailable.get(batch.batch_number);
        if (!overBatch && most !== undefined && next > most + 0.00005) {
          overBatch = `Only ${returnQuantity(most)} of batch ${batch.batch_number} can be taken across all parts.`;
        }
      }
      if (wrong) errors[key] = { units: wrong };
      else if (twice) errors[key] = { units: `${twice} is chosen for another part already.` };
      else if (overBatch) errors[key] = { units: overBatch };
      return [
        {
          quantity,
          condition: part.condition,
          disposition: part.disposition,
          ...(chosen ? picksPayload(chosen) : {}),
        },
      ];
    });
    const balance = round(item.quantity - total);
    remaining[item.id] = balance;
    if (balance < 0)
      itemErrors[item.id] =
        `${returnQuantity(item.quantity)} was approved, and this adds up to ${returnQuantity(total)}.`;
    arrived = round(arrived + total);
    return { item_id: item.id, parts };
  });
  return { lines, arrived, remaining, errors, itemErrors };
}

/** The return policy's own words for an outcome this page names otherwise. */
const POLICY_OUTCOMES: Readonly<Record<string, Outcome>> = {
  replace: 'replacement',
  exchange: 'replacement',
  credit: 'credit_note',
};

/** The outcome the return policy decided, when this sale or invoice can end in it. */
export function suggestedOutcome(source: ReturnSource): Outcome | undefined {
  const said = (source.suggested_outcome ?? '').trim().toLowerCase();
  return source.outcomes.find((outcome) => outcome === (POLICY_OUTCOMES[said] ?? said));
}

/** What each way of ending a request does, in words. */
export function outcomeHint(outcome: Outcome, till: boolean): string {
  switch (outcome) {
    case 'refund':
      return till
        ? 'Pays the money back the way it was paid, or in cash or to the card.'
        : 'Credits the goods and pays the customer back what they had paid for them.';
    case 'store_credit':
      return 'Keeps the money as store credit, for the customer to spend at the till.';
    case 'credit_note':
      return 'Takes the goods off what the customer owes, or leaves the credit on their account.';
    case 'replacement':
      return 'Credits the goods and drafts an order for the same items at the same price.';
  }
}

/** What arrived, at its price on the document, which holds the tax when that document's prices do. */
export function arrivedValue(items: readonly RequestItem[]): number {
  return items.reduce(
    (sum, item) => sum + item.received.reduce((n, part) => n + part.quantity, 0) * item.unitPrice,
    0,
  );
}

export interface SettleDraft {
  readonly outcome: Outcome | '';
  readonly fee: string;
  readonly method: string;
  readonly session: string;
  readonly cardDone: boolean;
  readonly cardReference: string;
  readonly account: string;
  readonly reference: string;
}

export type SettleField = 'outcome' | 'fee' | 'session' | 'account';

/** The `settleRmaRequest` call of a draft, or what is wrong with it. */
export function settleRequest(
  id: string,
  till: boolean,
  draft: SettleDraft,
  sessions: readonly ErpRecord[],
):
  | { readonly payload: Readonly<Record<string, unknown>> }
  | { readonly field: SettleField; readonly error: string } {
  if (!draft.outcome) return { field: 'outcome', error: 'Choose how this return ends.' };
  const fee = draft.fee.trim() === '' ? 0 : Number(draft.fee);
  if (!Number.isFinite(fee) || fee < 0 || fee >= 100)
    return { field: 'fee', error: 'Enter a percentage from 0 to less than 100.' };
  const payload: Record<string, unknown> = {
    id,
    outcome: draft.outcome,
    restocking_fee_percent: fee,
  };
  if (draft.outcome !== 'refund') return { payload };
  if (!till) {
    if (!draft.account)
      return { field: 'account', error: 'Choose the account the money leaves from.' };
    payload['payment_account_id'] = draft.account;
    if (draft.reference.trim()) payload['reference'] = draft.reference.trim();
    return { payload };
  }
  payload['refund_method'] = draft.method;
  if (draft.method === 'cash') {
    if (!draft.session)
      return { field: 'session', error: 'Choose the open till the cash comes from.' };
    const session = sessions.find((row) => row.id === draft.session);
    if (session) {
      payload['session_id'] = session.id;
      payload['register_id'] = session['register_id'];
    }
  }
  if (draft.method !== 'cash' && draft.cardDone) {
    payload['card_refund_confirmed'] = true;
    if (draft.cardReference.trim()) payload['card_refund_reference'] = draft.cardReference.trim();
  }
  return { payload };
}

export interface SettledRequest {
  readonly request?: ErpRecord;
  readonly already_settled?: boolean;
  readonly refund_pending?: boolean;
  readonly adjustments?: readonly { readonly number?: string; readonly pending?: boolean }[];
}

/** What to tell the user a settlement did. */
export function settledText(result: SettledRequest): string {
  if (result.already_settled) return 'This request was already settled that way';
  const waiting = (result.adjustments ?? []).filter((a) => a.pending).length;
  return [
    'RMA request settled',
    result.refund_pending ? 'The refund waits for approval' : '',
    waiting > 0 ? 'Taking the unsellable goods out of stock waits for approval' : '',
  ]
    .filter(Boolean)
    .join('. ');
}

export interface ResultLink {
  readonly key: string;
  readonly label: string;
  readonly to: string;
}

const record = (module: string, surface: string, id: string) =>
  `${erpModulePath(module, surface)}?record=${encodeURIComponent(id)}`;
const document = (kind: string, id: string) =>
  `${erpModulePath('sales', kind)}?id=${encodeURIComponent(id)}`;

/** The sale or invoice a request is for. */
export function sourceLink(row: ErpRecord): ResultLink | null {
  const number = text(row['source_number']);
  const invoice = text(row['invoice_id']);
  if (invoice)
    return { key: 'invoice', label: `Invoice ${number}`.trim(), to: document('invoice', invoice) };
  const sale = text(row['sale_id']);
  return sale
    ? { key: 'sale', label: `Till sale ${number}`.trim(), to: record('pos', 'sales', sale) }
    : null;
}

/** The documents a settled request made. */
export function resultLinks(row: ErpRecord): readonly ResultLink[] {
  const made: readonly [string, string, (id: string) => string][] = [
    ['return', 'Return', (id) => record('returns', 'refunds', id)],
    ['credit_note', 'Credit note', (id) => document('credit-note', id)],
    ['refund_payment', 'Refund', (id) => record('finance', 'payments', id)],
    ['replacement_order', 'Replacement order', (id) => document('order', id)],
  ];
  return made.flatMap(([key, label, to]) => {
    const id = text(row[`${key}_id`]);
    return id ? [{ key, label: `${label} ${text(row[`${key}_number`])}`.trim(), to: to(id) }] : [];
  });
}

export const adjustmentPath = (id: string) => record('inventory', 'adjustments', id);

export interface EndedBefore {
  readonly outcome: string;
  readonly documents: string;
  readonly reopenedAt: string;
  readonly reason: string;
}

/** The times a request had ended before it was reopened, oldest first. */
export function endedBefore(row: ErpRecord): readonly EndedBefore[] {
  let payload: unknown = row['raw_payload'];
  if (typeof payload === 'string') {
    try {
      payload = JSON.parse(payload);
    } catch {
      return [];
    }
  }
  const list =
    payload && typeof payload === 'object' ? (payload as ErpRecord)['ended_before'] : undefined;
  if (!Array.isArray(list)) return [];
  return (list as ErpRecord[]).map((ended) => ({
    outcome: text(ended['resolution']),
    documents: resultLinks(ended)
      .map((link) => link.label)
      .join(', '),
    reopenedAt: text(ended['reopened_at']),
    reason: text(ended['reopen_reason']),
  }));
}

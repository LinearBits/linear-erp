import { erpModulePath } from '@erp/erpPaths';
import type { ErpFieldOption, ErpRecord } from '@erp/kit/entity';
import { num, text } from './customer360';
import { formatDate } from './format';
import { addMoney, companyRate, sumMoney, type CurrencyAmount } from './money';
import {
  INVOICE_STATUSES,
  optionFor,
  ORDER_STATUSES,
  QUOTATION_STATUSES,
  SALE_STATUSES,
  TICKET_STATUSES,
} from './documentStatuses';

/**
 * The customer's activity across modules as one timeline (linear-erp
 * `CustomerProfile360` activity feed): quotations, orders, invoices and
 * credit notes, payments, till sales and returns, tickets, and points.
 * Each source is read newest first and merged here.
 */

export type ActivityKind =
  | 'quotation'
  | 'order'
  | 'invoice'
  | 'credit_note'
  | 'payment'
  | 'sale'
  | 'return'
  | 'ticket'
  | 'loyalty';

export interface ActivityEvent {
  readonly key: string;
  readonly kind: ActivityKind;
  /** ISO date or timestamp. */
  readonly at: string;
  readonly title: string;
  readonly detail: string;
  /** Money moved, signed from the customer's side of the account (a payment is negative). */
  readonly amount: number | null;
  /** The document's own currency; '' for the company currency. */
  readonly currency: string;
  readonly points: number | null;
  readonly status: ErpFieldOption | null;
  readonly to: string;
}

const PAYMENT_STATUSES: readonly ErpFieldOption[] = [
  { value: 'completed', label: 'Completed', tone: 'good' },
  { value: 'pending', label: 'Pending', tone: 'warn' },
  { value: 'cancelled', label: 'Cancelled', tone: 'neutral' },
  { value: 'voided', label: 'Voided', tone: 'bad' },
  { value: 'refunded', label: 'Refunded', tone: 'accent' },
];

const LEDGER_LABELS: Readonly<Record<string, string>> = {
  EARN: 'Earned',
  REDEEM: 'Redeemed',
  VOID: 'Voided',
  RETURN: 'Returned',
  RETURN_RESTORE: 'Restored',
};

const id = (row: ErpRecord) => (typeof row.id === 'string' ? row.id : '');
const humanize = (value: string) => value.replace(/_/g, ' ');
/** `GOODWILL` and `pos_sale` read as "Goodwill" and "Pos sale". */
const sentence = (value: string) => {
  const words = humanize(value).toLowerCase();
  return words.charAt(0).toUpperCase() + words.slice(1);
};

function recordLink(module: string, surface: string, row: ErpRecord): string {
  return `${erpModulePath(module, surface)}?record=${encodeURIComponent(id(row))}`;
}

function pageLink(module: string, page: string, row: ErpRecord): string {
  return `${erpModulePath(module, page)}?id=${encodeURIComponent(id(row))}`;
}

/** One source row as a timeline event; null when it has no date to place it by. */
export function toActivityEvent(kind: ActivityKind, row: ErpRecord): ActivityEvent | null {
  const base = { key: `${kind}:${id(row)}`, kind, points: null, currency: text(row['currency']) };
  const created = text(row['created_at']);
  switch (kind) {
    case 'quotation': {
      const at = created;
      const validUntil = formatDate(text(row['valid_until']).slice(0, 10), '');
      return at
        ? {
            ...base,
            at,
            title: `Quotation ${text(row['quotation_number']) || '(draft)'}`,
            detail: validUntil ? `Valid until ${validUntil}` : '',
            amount: num(row['total']),
            status: optionFor(QUOTATION_STATUSES, row['status']),
            to: pageLink('sales', 'quotation', row),
          }
        : null;
    }
    case 'order': {
      const at = text(row['order_date']) || created;
      return at
        ? {
            ...base,
            at,
            title: `Order ${text(row['order_number']) || '(pending)'}`,
            detail: '',
            amount: num(row['total']),
            status: optionFor(ORDER_STATUSES, row['status']),
            to: pageLink('sales', 'order', row),
          }
        : null;
    }
    case 'invoice':
    case 'credit_note': {
      const at = text(row['invoice_date']) || created;
      const credit = kind === 'credit_note';
      const balance = num(row['balance_due']);
      return at
        ? {
            ...base,
            at,
            title: `${credit ? 'Credit note' : 'Invoice'} ${text(row['invoice_number']) || '(draft)'}`,
            detail: !credit && balance > 0 && balance < num(row['total']) ? 'Part paid' : '',
            amount: credit ? -num(row['total']) : num(row['total']),
            status: optionFor(INVOICE_STATUSES, row['status']),
            to: pageLink('sales', credit ? 'credit-note' : 'invoice', row),
          }
        : null;
    }
    case 'payment': {
      const at = text(row['paid_at']) || created;
      // Payments are `in` (received) or `out` (paid back to the customer).
      const refund = text(row['direction']).toLowerCase() === 'out';
      return at
        ? {
            ...base,
            at,
            title: `${refund ? 'Refund' : 'Payment'} ${text(row['payment_number'])}`.trim(),
            detail: humanize(text(row['payment_method'])),
            amount: refund ? num(row['amount']) : -num(row['amount']),
            status: optionFor(PAYMENT_STATUSES, row['status']),
            to: recordLink('finance', 'payments', row),
          }
        : null;
    }
    case 'sale': {
      const at = text(row['sale_date']) || created;
      return at
        ? {
            ...base,
            at,
            title: `Till sale ${text(row['sale_number'])}`.trim(),
            detail: humanize(text(row['payment_method'])),
            amount: num(row['total']),
            status: optionFor(SALE_STATUSES, row['status']),
            to: recordLink('pos', 'sales', row),
          }
        : null;
    }
    case 'return': {
      const at = text(row['return_date']) || text(row['returned_at']) || created;
      const voided = row['voided'] === true;
      return at
        ? {
            ...base,
            at,
            title: `Return ${text(row['return_number'])}`.trim(),
            detail: text(row['payment_method_refunded'])
              ? `Refunded to ${humanize(text(row['payment_method_refunded']))}`
              : '',
            amount: -num(row['total']),
            status: voided ? { value: 'voided', label: 'Voided', tone: 'bad' } : null,
            to: recordLink('returns', 'refunds', row),
          }
        : null;
    }
    case 'ticket': {
      const at = text(row['opened_at']) || created;
      return at
        ? {
            ...base,
            at,
            title: text(row['subject']) || `Ticket ${text(row['ticket_number'])}`.trim(),
            detail: [text(row['ticket_number']), humanize(text(row['priority']))]
              .filter(Boolean)
              .join(' · '),
            amount: null,
            status: optionFor(TICKET_STATUSES, row['status']),
            to: recordLink('support', 'tickets', row),
          }
        : null;
    }
    case 'loyalty': {
      const at = text(row['awarded_at']) || created;
      const type = text(row['transaction_type']).toUpperCase();
      const points = num(row['points']);
      return at
        ? {
            ...base,
            at,
            title: `${LEDGER_LABELS[type] ?? 'Points'} ${Math.abs(points)} points`,
            detail: sentence(text(row['reference_type'])),
            amount: null,
            points,
            status:
              text(row['status']).toLowerCase() === 'voided'
                ? { value: 'voided', label: 'Voided', tone: 'bad' }
                : null,
            to: recordLink('loyalty', 'ledger', row),
          }
        : null;
    }
    default:
      return null;
  }
}

/** Every source's events, newest first, up to `limit`. */
export function mergeActivity(
  sources: readonly { readonly kind: ActivityKind; readonly rows: readonly ErpRecord[] }[],
  limit = 60,
): readonly ActivityEvent[] {
  const events: ActivityEvent[] = [];
  for (const { kind, rows } of sources) {
    for (const row of rows) {
      const event = toActivityEvent(kind, row);
      if (event) events.push(event);
    }
  }
  return events
    .sort((a, b) => Date.parse(b.at) - Date.parse(a.at) || a.key.localeCompare(b.key))
    .slice(0, limit);
}

/** The feed's filter tabs: everything, or one family of kinds. */
export type ActivityFilter = 'all' | 'documents' | 'money' | 'service' | 'loyalty';

const FILTER_KINDS: Readonly<Record<ActivityFilter, readonly ActivityKind[] | null>> = {
  all: null,
  documents: ['quotation', 'order', 'invoice', 'credit_note'],
  money: ['payment', 'sale', 'return', 'invoice', 'credit_note'],
  service: ['ticket'],
  loyalty: ['loyalty'],
};

/** The events a filter tab keeps, in feed order. */
export function filterActivity(
  events: readonly ActivityEvent[],
  filter: ActivityFilter,
): readonly ActivityEvent[] {
  const kinds = FILTER_KINDS[filter];
  return kinds ? events.filter((event) => kinds.includes(event.kind)) : events;
}

/** How many events each filter tab keeps (the tabs' badges). */
export function activityFilterCounts(
  events: readonly ActivityEvent[],
): Readonly<Record<ActivityFilter, number>> {
  const count = (filter: ActivityFilter) => filterActivity(events, filter).length;
  return {
    all: events.length,
    documents: count('documents'),
    money: count('money'),
    service: count('service'),
    loyalty: count('loyalty'),
  };
}

/** `YYYY-MM` of a bare day as written, of a timestamp in the viewer's zone; '' when undated. */
function monthKey(at: string): string {
  if (/^\d{4}-\d{2}-\d{2}$/.test(at)) return at.slice(0, 7);
  const date = new Date(at);
  if (Number.isNaN(date.getTime())) return '';
  return `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, '0')}`;
}

/**
 * The feed split into calendar months (`key` is `YYYY-MM`, or '' for undated
 * events), keeping the feed's order inside and between months.
 */
export function groupActivityByMonth(
  events: readonly ActivityEvent[],
): readonly { readonly key: string; readonly events: readonly ActivityEvent[] }[] {
  const months = new Map<string, ActivityEvent[]>();
  for (const event of events) {
    const key = monthKey(event.at);
    const list = months.get(key);
    if (list) list.push(event);
    else months.set(key, [event]);
  }
  return [...months].map(([key, list]) => ({ key, events: list }));
}

export interface LifetimeValue {
  /** Billed and rung up, less credit notes and till refunds, in the company currency. */
  readonly net: number;
  readonly gross: number;
  readonly refunds: number;
  /** The net of documents in another currency with no exchange rate on record, per currency. */
  readonly unconverted: readonly CurrencyAmount[];
  readonly purchases: number;
  /** `gross` per purchase it adds up. */
  readonly average: number;
  readonly first: string;
  readonly last: string;
}

/**
 * What the customer has spent: issued invoices and standing till sales, less
 * credit notes and returns, in the company currency (`currency`). An invoice
 * checkout raised for a till sale (`sale_id`) is the same money as the sale,
 * so it is counted once. A document in another currency counts at the rate it
 * was booked at; one without a rate is kept apart in its own currency.
 */
export function lifetimeValue(
  input: {
    readonly invoices: readonly ErpRecord[];
    readonly sales: readonly ErpRecord[];
    readonly creditNotes: readonly ErpRecord[];
    readonly returns: readonly ErpRecord[];
  },
  currency?: string | undefined,
): LifetimeValue {
  const total = (row: ErpRecord) => num(row['total']);
  const invoices = input.invoices.filter((row) => !text(row['sale_id']) && total(row) > 0);
  const sales = input.sales.filter((row) => total(row) > 0);
  const gross = addMoney(sumMoney(invoices, total, currency), sumMoney(sales, total, currency));
  const refunds = addMoney(
    sumMoney(input.creditNotes, total, currency),
    sumMoney(
      input.returns.filter((row) => row['voided'] !== true),
      total,
      currency,
    ),
  );
  const net = addMoney(gross, refunds, -1);
  const converted =
    invoices.filter((row) => companyRate(row, currency) !== null).length + sales.length;
  const days = [
    ...invoices.map((row) => text(row['invoice_date']) || text(row['created_at'])),
    ...sales.map((row) => text(row['sale_date']) || text(row['created_at'])),
  ]
    .map((at) => at.slice(0, 10))
    .filter(Boolean)
    .sort();
  return {
    net: net.base,
    gross: gross.base,
    refunds: refunds.base,
    unconverted: net.other,
    purchases: invoices.length + sales.length,
    average: converted ? gross.base / converted : 0,
    first: days[0] ?? '',
    last: days[days.length - 1] ?? '',
  };
}

export interface StatementAging {
  readonly balance: number;
  readonly currency: string;
  readonly from: string;
  readonly to: string;
  readonly buckets: readonly {
    readonly key: string;
    readonly label: string;
    readonly amount: number;
  }[];
}

/** `getCustomerStatement` → the closing balance and its aging. */
export function parseStatement(raw: unknown): StatementAging | null {
  if (!raw || typeof raw !== 'object') return null;
  const row = raw as Record<string, unknown>;
  if (!('closing_balance' in row)) return null;
  const aging = (row['aging'] && typeof row['aging'] === 'object' ? row['aging'] : {}) as Record<
    string,
    unknown
  >;
  return {
    balance: num(row['closing_balance']),
    currency: text(row['currency']),
    from: text(row['from']),
    to: text(row['to']),
    buckets: [
      { key: 'current', label: 'Not yet due', amount: num(aging['current']) },
      { key: 'days_1_30', label: '1–30 days late', amount: num(aging['days_1_30']) },
      { key: 'days_31_60', label: '31–60 days late', amount: num(aging['days_31_60']) },
      { key: 'days_61_90', label: '61–90 days late', amount: num(aging['days_61_90']) },
      { key: 'over_90', label: 'Over 90 days late', amount: num(aging['over_90']) },
    ],
  };
}

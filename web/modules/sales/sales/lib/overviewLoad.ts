import { countByField } from '@erp/kit/groupedCounts';
import { addDays, localDayStart, localIsoDay } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { listEntities } from '@erp-platform/api/client';
import {
  BILLED_INVOICE_STATUSES,
  invoiceDay,
  LIVE_ORDER_STATUSES,
  LOST_QUOTE_STATUSES,
  OPEN_ORDER_STATUSES,
  OPEN_QUOTE_STATUSES,
  QUOTED_STATUSES,
  UNPAID_INVOICE_STATUSES,
  WON_QUOTE_STATUSES,
} from './overview';
import { collectPages } from './paged';

/** Open quotes, orders, and unpaid invoices read for the pipeline and aging figures. */
const OPEN_SAMPLE = 200;
export const BILLED_PAGE = 200;
export const BILLED_PAGES = 5;
const LATEST = 4;

export interface TillSale {
  readonly id?: string;
  readonly sale_number?: string;
  readonly customer_name?: string;
  readonly total?: number;
  readonly payment_method?: string;
  readonly currency?: string;
  readonly sale_date?: string;
}

export interface RecentTillSales {
  readonly sales?: readonly TillSale[];
  readonly items?: readonly TillSale[];
}

export interface DocumentCounts {
  readonly total_count?: number;
  readonly total_amount?: number;
  readonly amounts_by_currency?: Readonly<Record<string, number>>;
}

function count(entity: string, filter: Record<string, unknown>, signal: AbortSignal) {
  return listEntities(entity, { filter, size: 1, fields: ['id'], signal }).then((p) => p.total);
}

async function quotationCounts(from: string, signal: AbortSignal) {
  const filter = { created_at: { $gte: localDayStart(from) } };
  const grouped = await countByField(
    'Quotation',
    'status',
    QUOTED_STATUSES,
    filter,
    '',
    undefined,
    signal,
  );
  const groups = [QUOTED_STATUSES, WON_QUOTE_STATUSES, LOST_QUOTE_STATUSES] as const;
  if (grouped) {
    return groups.map((values) =>
      values.reduce((sum, status) => sum + (grouped.counts[status] ?? 0), 0),
    );
  }
  signal.throwIfAborted();
  return Promise.all(
    groups.map((values) => count('Quotation', { ...filter, status: { $in: values } }, signal)),
  );
}

export async function loadQuotations(from: string, signal: AbortSignal) {
  const [[quoted = 0, won = 0, lost = 0], open, latest] = await Promise.all([
    quotationCounts(from, signal),
    listEntities('Quotation', {
      filter: { status: { $in: OPEN_QUOTE_STATUSES } },
      size: OPEN_SAMPLE,
      fields: ['id', 'total', 'currency', 'status'],
      signal,
    }),
    listEntities('Quotation', {
      sort: '-created_at',
      size: LATEST,
      fields: [
        'id',
        'quotation_number',
        'customer_name',
        'total',
        'currency',
        'status',
        'created_at',
      ],
      signal,
    }),
  ]);
  return { quoted, won, lost, open: open.items, openTotal: open.total, latest: latest.items };
}

export async function loadOrders(from: string, signal: AbortSignal) {
  const [ordered, open, latest] = await Promise.all([
    count(
      'SalesOrder',
      { created_at: { $gte: localDayStart(from) }, status: { $in: LIVE_ORDER_STATUSES } },
      signal,
    ),
    listEntities('SalesOrder', {
      filter: { status: { $in: OPEN_ORDER_STATUSES } },
      size: OPEN_SAMPLE,
      fields: ['id', 'total', 'currency', 'status'],
      signal,
    }),
    listEntities('SalesOrder', {
      sort: '-order_date',
      size: LATEST,
      fields: [
        'id',
        'order_number',
        'customer_name',
        'total',
        'currency',
        'status',
        'order_date',
        'created_at',
      ],
      signal,
    }),
  ]);
  return { ordered, open: open.items, openTotal: open.total, latest: latest.items };
}

/**
 * Issued sales invoices dated from `from` to `to`, a page at a time up to the
 * cap. `invoice_date` is mixed: a typed invoice carries its day at midnight
 * UTC, a till sale the instant it was rung up. So the read starts at whichever
 * comes first, that day's UTC midnight or its start in the company's zone, and
 * the rows whose day (`invoiceDay`) falls outside the window are dropped: the
 * total, the trend, and the counts then cover the same invoices.
 */
function billedFilter(from: string, to?: string) {
  const utcStart = `${from}T00:00:00.000Z`;
  const zoneStart = localDayStart(from);
  const end = to ? addDays(to, 1) : null;
  const utcEnd = end ? `${end}T00:00:00.000Z` : '';
  const zoneEnd = end ? localDayStart(end) : '';
  return {
    invoice_type: 'sales',
    invoice_date: {
      $gte: zoneStart < utcStart ? zoneStart : utcStart,
      ...(end ? { $lt: zoneEnd > utcEnd ? zoneEnd : utcEnd } : {}),
    },
    status: { $in: BILLED_INVOICE_STATUSES },
  };
}

async function billedRows(
  from: string,
  to: string,
  signal: AbortSignal,
  filter: ReturnType<typeof billedFilter>,
) {
  const read = await collectPages<ErpRecord>(
    (page, size) =>
      listEntities('Invoice', {
        filter,
        sort: '-invoice_date',
        page,
        size,
        fields: [
          'id',
          'customer_id',
          'customer_name',
          'total',
          'balance_due',
          'invoice_date',
          'currency',
          'status',
        ],
        signal,
      }),
    BILLED_PAGE,
    BILLED_PAGES,
  );
  const inWindow = (row: ErpRecord) => {
    const day = invoiceDay(row);
    return day !== null && day >= from && day <= to;
  };
  const rows = read.rows.filter(inWindow);
  const dropped = read.rows.filter((row) => !inWindow(row));
  const total = read.total - dropped.length;
  return { rows, total, capped: read.capped, dropped };
}

export function loadPreviousInvoices(from: string, to: string, signal: AbortSignal) {
  return billedRows(from, to, signal, billedFilter(from, to));
}

export async function loadBilled(from: string, signal: AbortSignal, to: string = localIsoDay()) {
  const filter = billedFilter(from);
  const [{ rows, total, capped, dropped }, paidRead, latest] = await Promise.all([
    billedRows(from, to, signal, filter),
    count('Invoice', { ...filter, status: 'paid' }, signal),
    listEntities('Invoice', {
      filter: { invoice_type: 'sales' },
      sort: '-invoice_date',
      size: LATEST,
      fields: [
        'id',
        'invoice_number',
        'customer_name',
        'total',
        'currency',
        'status',
        'invoice_date',
        'created_at',
      ],
      signal,
    }),
  ]);
  const paid = Math.max(0, paidRead - dropped.filter((row) => row['status'] === 'paid').length);
  return { rows, total, capped, paid, latest: latest.items };
}

/** Every issued invoice still owed, oldest due first. */
export function loadUnpaid(signal: AbortSignal) {
  return listEntities('Invoice', {
    filter: { invoice_type: 'sales', status: { $in: UNPAID_INVOICE_STATUSES } },
    sort: 'due_at',
    size: OPEN_SAMPLE,
    fields: [
      'id',
      'invoice_number',
      'customer_id',
      'customer_name',
      'balance_due',
      'total',
      'due_at',
      'currency',
      'status',
    ],
    signal,
  });
}

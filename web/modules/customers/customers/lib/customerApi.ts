import type { ErpRecord } from '@erp/kit/entity';
import { callErpFunction, erpRequest, listEntities } from '@erp-platform/api/client';
import { ErpApiError, unwrapData } from '@erp-platform/api/http';
import {
  BILLED_INVOICE_STATUSES,
  COUNTED_SALE_STATUSES,
  parseInteractions,
  parseLoyaltyBalance,
  type LoyaltyBalance,
} from './customer360';
import {
  lifetimeValue,
  mergeActivity,
  parseStatement,
  type ActivityEvent,
  type ActivityKind,
  type LifetimeValue,
  type StatementAging,
} from './timeline';

/**
 * The customers backend's commands (backend/erp/internal/modules/customers:
 * `listInteractions`, `logInteraction`) and the loyalty balance route
 * (`GET /api/v1/loyalty/points/{customerId}`).
 */

/** How many `entity` records match `filter` (one-row read; the total is what matters). */
export async function countRecords(
  entity: string,
  filter: Readonly<Record<string, unknown>>,
  signal?: AbortSignal,
): Promise<number> {
  return (await listEntities(entity, { filter: { ...filter }, size: 1, fields: ['id'], signal }))
    .total;
}

export async function fetchInteractions(
  customerId: string,
  page: number,
  size: number,
  signal?: AbortSignal,
) {
  return parseInteractions(
    await callErpFunction<unknown>(
      'listInteractions',
      { entity_type: 'customer', entity_id: customerId, page, size },
      signal,
    ),
  );
}

export async function logInteraction(payload: Record<string, unknown>): Promise<void> {
  await callErpFunction('logInteraction', payload);
}

/** The customer's points account; null when the customer is not enrolled. */
export async function fetchLoyaltyBalance(
  customerId: string,
  signal?: AbortSignal,
): Promise<LoyaltyBalance | null> {
  try {
    return parseLoyaltyBalance(
      unwrapData<unknown>(
        await erpRequest(`/api/v1/loyalty/points/${encodeURIComponent(customerId)}`, { signal }),
      ),
    );
  } catch (err) {
    if (err instanceof ErpApiError && err.status === 404) return null;
    throw err;
  }
}

const ACTIVITY_SIZE = 15;

/** One source of the activity timeline: the entity, how it is found, and its newest-first sort. */
interface ActivitySource {
  readonly kind: ActivityKind;
  readonly entity: string;
  readonly filter?: Readonly<Record<string, unknown>>;
  /** Columns the server cannot filter by are matched by search instead (the full id). */
  readonly searchField?: string;
  readonly sort: string;
  readonly fields: readonly string[];
}

/** The sources the viewer may read, given the tenant's modules and permissions. */
export function activitySources(
  customerId: string,
  can: (permission: string) => boolean,
  on: (code: string) => boolean,
): readonly ActivitySource[] {
  const sources: ActivitySource[] = [];
  const byCustomer = { customer_id: customerId };
  if (can('quotations:view'))
    sources.push({
      kind: 'quotation',
      entity: 'Quotation',
      filter: byCustomer,
      sort: '-created_at',
      fields: [
        'id',
        'quotation_number',
        'status',
        'total',
        'currency',
        'valid_until',
        'created_at',
      ],
    });
  if (can('sales_orders:view'))
    sources.push({
      kind: 'order',
      entity: 'SalesOrder',
      filter: byCustomer,
      sort: '-order_date',
      fields: ['id', 'order_number', 'status', 'total', 'order_date', 'created_at'],
    });
  if (can('invoices:view')) {
    sources.push({
      kind: 'invoice',
      entity: 'Invoice',
      filter: { ...byCustomer, invoice_type: 'sales' },
      sort: '-invoice_date',
      fields: [
        'id',
        'invoice_number',
        'status',
        'total',
        'balance_due',
        'currency',
        'invoice_date',
        'created_at',
      ],
    });
    sources.push({
      kind: 'credit_note',
      entity: 'Invoice',
      filter: { ...byCustomer, invoice_type: 'credit_note' },
      sort: '-invoice_date',
      fields: ['id', 'invoice_number', 'status', 'total', 'currency', 'invoice_date', 'created_at'],
    });
  }
  if (can('payments:view'))
    sources.push({
      kind: 'payment',
      entity: 'Payment',
      filter: byCustomer,
      sort: '-paid_at',
      fields: [
        'id',
        'payment_number',
        'amount',
        'currency',
        'direction',
        'payment_method',
        'status',
        'paid_at',
        'created_at',
      ],
    });
  if (on('pos') && can('sales:view'))
    sources.push({
      kind: 'sale',
      entity: 'Sale',
      filter: byCustomer,
      sort: '-sale_date',
      fields: ['id', 'sale_number', 'status', 'total', 'payment_method', 'sale_date', 'created_at'],
    });
  if (on('returns') && can('returns:view'))
    sources.push({
      kind: 'return',
      entity: 'Return',
      filter: byCustomer,
      sort: '-return_date',
      fields: [
        'id',
        'return_number',
        'total',
        'voided',
        'payment_method_refunded',
        'return_date',
        'created_at',
      ],
    });
  if (on('tickets') && can('tickets:view'))
    sources.push({
      kind: 'ticket',
      entity: 'Ticket',
      filter: byCustomer,
      sort: '-created_at',
      fields: ['id', 'ticket_number', 'subject', 'priority', 'status', 'opened_at', 'created_at'],
    });
  if (on('loyalty') && can('loyalty_ledgers:view'))
    sources.push({
      kind: 'loyalty',
      entity: 'LoyaltyLedger',
      searchField: 'customer_id',
      sort: '-created_at',
      fields: [
        'id',
        'customer_id',
        'transaction_type',
        'points',
        'reference_type',
        'status',
        'awarded_at',
        'created_at',
      ],
    });
  return sources;
}

/**
 * The newest rows of every source. A source the viewer cannot read (or a
 * module that refuses) drops out rather than failing the timeline; the
 * kinds that failed are returned so the screen can say so.
 */
export async function fetchActivity(
  customerId: string,
  sources: readonly ActivitySource[],
  signal?: AbortSignal,
): Promise<{
  readonly events: readonly ActivityEvent[];
  readonly failed: readonly ActivityKind[];
}> {
  const failed: ActivityKind[] = [];
  const results = await Promise.all(
    sources.map(async (source) => {
      try {
        const page = await listEntities(source.entity, {
          ...(source.filter ? { filter: source.filter } : {}),
          ...(source.searchField ? { q: customerId, searchFields: [source.searchField] } : {}),
          sort: source.sort,
          size: ACTIVITY_SIZE,
          fields: source.fields,
          signal,
        });
        // A search matches substrings: keep only the rows that are this customer's.
        const field = source.searchField;
        const rows = field ? page.items.filter((row) => row[field] === customerId) : page.items;
        return { kind: source.kind, rows };
      } catch (err) {
        if (signal?.aborted) throw err;
        failed.push(source.kind);
        return { kind: source.kind, rows: [] };
      }
    }),
  );
  return { events: mergeActivity(results, sources.length * ACTIVITY_SIZE), failed };
}

const LTV_SAMPLE = 200;

/**
 * Lifetime value from the customer's documents (the latest 200 of each kind),
 * in the company currency (`opts.currency`).
 */
export async function fetchLifetimeValue(
  customerId: string,
  opts: {
    readonly invoices: boolean;
    readonly sales: boolean;
    readonly returns: boolean;
    readonly currency: string | undefined;
  },
  signal?: AbortSignal,
): Promise<LifetimeValue & { readonly sampled: boolean }> {
  const list = (entity: string, filter: Record<string, unknown>, fields: string[]) =>
    listEntities(entity, { filter, size: LTV_SAMPLE, fields, signal });
  const none = Promise.resolve({ items: [], total: 0 } as {
    items: readonly ErpRecord[];
    total: number;
  });
  const [invoices, creditNotes, sales, returns] = await Promise.all([
    opts.invoices
      ? list(
          'Invoice',
          {
            customer_id: customerId,
            invoice_type: 'sales',
            status: { $in: [...BILLED_INVOICE_STATUSES] },
          },
          ['id', 'total', 'currency', 'exchange_rate', 'sale_id', 'invoice_date', 'created_at'],
        )
      : none,
    opts.invoices
      ? list(
          'Invoice',
          {
            customer_id: customerId,
            invoice_type: 'credit_note',
            // Every issued credit note, part applied (`partially_paid`) or overdue included.
            status: { $in: [...BILLED_INVOICE_STATUSES] },
          },
          ['id', 'total', 'currency', 'exchange_rate'],
        )
      : none,
    opts.sales
      ? list('Sale', { customer_id: customerId, status: { $in: [...COUNTED_SALE_STATUSES] } }, [
          'id',
          'total',
          'sale_date',
          'created_at',
        ])
      : none,
    opts.returns ? list('Return', { customer_id: customerId }, ['id', 'total', 'voided']) : none,
  ]);
  const sampled = [invoices, creditNotes, sales, returns].some((p) => p.total > p.items.length);
  return {
    ...lifetimeValue(
      {
        invoices: invoices.items,
        sales: sales.items,
        creditNotes: creditNotes.items,
        returns: returns.items,
      },
      opts.currency,
    ),
    sampled,
  };
}

/** The customer's receivables statement (finance subledger), or null without finance. */
export async function fetchStatement(
  customerId: string,
  signal?: AbortSignal,
): Promise<StatementAging | null> {
  try {
    return parseStatement(
      await callErpFunction<unknown>('getCustomerStatement', { customer_id: customerId }, signal),
    );
  } catch (err) {
    if (err instanceof ErpApiError && (err.status === 501 || err.status === 404)) return null;
    throw err;
  }
}

/** Emails the customer their statement (the last 90 days). */
export async function emailStatement(customerId: string): Promise<string> {
  const result = await callErpFunction<{ to?: string } | null>('emailSalesDocument', {
    document: 'statement',
    id: customerId,
  });
  return result?.to ?? '';
}

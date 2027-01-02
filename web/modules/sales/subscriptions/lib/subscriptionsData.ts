import { countStatuses } from '@erp/kit/groupedCounts';
import { listEntities } from '@erp-platform/api/client';

/** The statuses the hub counts, in lifecycle order. */
export const STATUSES = ['pending', 'active', 'paused', 'overdue', 'cancelled'] as const;

const PAGE_SIZE = 200;

const FIELDS = [
  'id',
  'subscription_number',
  'customer_id',
  'customer_name',
  'plan_name',
  'amount',
  'currency',
  'billing_cycle',
  'status',
  'next_billing_date',
  'last_invoice_id',
  'current_period_end',
  'cancelled_at',
  'raw_payload',
];

async function listSubscriptions(filter: Record<string, unknown>, signal: AbortSignal) {
  const read = (page: number) =>
    listEntities('CustomerSubscription', {
      filter,
      sort: 'id',
      page,
      countMode: page === 1 ? 'exact' : 'pending',
      size: PAGE_SIZE,
      fields: FIELDS,
      signal,
    });
  const first = await read(1);
  const rows = [...first.items];
  const pageSize = first.size || PAGE_SIZE;
  for (let page = 2; (page - 1) * pageSize < first.total; page += 1) {
    const result = await read(page);
    rows.push(...result.items);
    if (result.items.length < pageSize) break;
  }
  return rows;
}

/**
 * Read every active or overdue subscription and every cancellation in the
 * window. The paused preview and status counts use bounded queries.
 */
export async function loadSubscriptions(signal: AbortSignal, churnFrom: string) {
  const [billing, paused, cancelled, { counts }] = await Promise.all([
    listSubscriptions({ status: { $in: ['active', 'overdue'] } }, signal),
    listEntities('CustomerSubscription', {
      filter: { status: 'paused' },
      sort: '-updated_at',
      size: 50,
      fields: FIELDS,
      signal,
    }),
    listSubscriptions({ status: 'cancelled', cancelled_at: { $gte: churnFrom } }, signal),
    countStatuses('CustomerSubscription', STATUSES, signal),
  ]);
  return {
    billing,
    paused: paused.items,
    cancelled,
    counts,
  };
}

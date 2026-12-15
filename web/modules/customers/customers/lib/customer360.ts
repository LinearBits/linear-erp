import type { ErpFieldOption, ErpRecord } from '@erp/kit/entity';
import { moneyAboveZero, sumMoney, type CurrencyAmount } from './money';

/**
 * Customer figures the hub and the 360 profile compute from what the ERP
 * serves (linear-erp `CustomerProfile360`, `CustomerManagementHub`). The
 * server keeps no per-customer revenue total that checkout maintains, so top
 * customers are ranked from recent sales documents, and the screen says so.
 */

const CUSTOMER_STATUSES: readonly ErpFieldOption[] = [
  { value: 'active', label: 'Active', tone: 'good' },
  { value: 'vip', label: 'VIP', tone: 'accent' },
  { value: 'inactive', label: 'Inactive', tone: 'neutral' },
  { value: 'blocked', label: 'Blocked', tone: 'bad' },
];

export function statusOption(value: unknown): ErpFieldOption {
  const status = String(value ?? '').toLowerCase() || 'active';
  return (
    CUSTOMER_STATUSES.find((option) => option.value === status) ?? {
      value: status,
      label: status.replace(/_/g, ' '),
      tone: 'neutral',
    }
  );
}

export const num = (value: unknown): number => {
  const n = Number(value);
  return Number.isFinite(n) ? n : 0;
};

export const text = (value: unknown): string =>
  typeof value === 'string' && value.trim() ? value.trim() : '';

/** The customer's contact and tax details, in the order the profile lists them. */
export function customerDetails(record: ErpRecord): readonly (readonly [string, string])[] {
  return [
    ['Email', text(record['email'])],
    ['Phone', text(record['phone']) || text(record['mobile'])],
    ['Customer number', text(record['customer_number'])],
    ['Tax ID', text(record['tax_id'])],
    ['Tax', record['tax_exempt'] === true ? 'Exempt' : 'Charged'],
    ['Payment terms', text(record['payment_terms'])],
    [
      'City',
      [text(record['shipping_city']), text(record['shipping_country'])].filter(Boolean).join(', '),
    ],
    ['Preferred contact', text(record['preferred_contact_method'])],
    ['Marketing', record['consent_marketing'] === true ? 'Opted in' : 'Not opted in'],
    ['Address', text(record['shipping_address']) || text(record['address'])],
  ];
}

/** The first day of `day`'s month (`2026-11-28` → `2026-11-01`). */
export function monthStart(day: string): string {
  return `${day.slice(0, 7)}-01`;
}

/** Invoice statuses that count as billed: issued, part paid, paid, overdue. */
export const BILLED_INVOICE_STATUSES = ['sent', 'partially_paid', 'paid', 'overdue'] as const;
/** Till sales that stand: completed, or partly refunded. */
export const COUNTED_SALE_STATUSES = ['completed', 'partially_refunded'] as const;

/** What the top-customers ranking orders by: money billed, or how often they bought. */
export type RankBy = 'revenue' | 'documents';

export interface RankedCustomer {
  readonly id: string;
  readonly name: string;
  /** In the company currency. */
  readonly revenue: number;
  /** Invoices in another currency with no exchange rate on record, per currency. */
  readonly other: readonly CurrencyAmount[];
  readonly documents: number;
}

/**
 * Sums sales invoices and till sales per customer, largest first (by revenue,
 * or by the number of documents with revenue breaking ties). An invoice POS
 * checkout raised for a sale (`sale_id`) is the same money as the sale, so it
 * is counted once, as the sale. Rows without a customer are walk-ins. Revenue
 * is in the company currency (`currency`): an invoice in another currency
 * counts at the rate it was booked at, or apart in its own currency without one.
 */
export function rankCustomers(
  invoices: readonly ErpRecord[],
  sales: readonly ErpRecord[],
  limit = 10,
  by: RankBy = 'revenue',
  currency?: string | undefined,
): RankedCustomer[] {
  const byCustomer = new Map<string, ErpRecord[]>();
  const add = (row: ErpRecord) => {
    const id = text(row['customer_id']);
    if (!id) return;
    const rows = byCustomer.get(id);
    if (rows) rows.push(row);
    else byCustomer.set(id, [row]);
  };
  for (const invoice of invoices) if (!text(invoice['sale_id'])) add(invoice);
  for (const sale of sales) add(sale);
  return [...byCustomer]
    .map(([id, rows]) => {
      const revenue = sumMoney(rows, (row) => num(row['total']), currency);
      return {
        id,
        name: rows.map((row) => text(row['customer_name'])).find(Boolean) || 'Customer',
        revenue: revenue.base,
        other: revenue.other,
        documents: rows.length,
      };
    })
    .filter((row) => moneyAboveZero({ base: row.revenue, other: row.other }))
    .sort(
      (a, b) =>
        (by === 'documents' ? b.documents - a.documents : 0) ||
        b.revenue - a.revenue ||
        a.name.localeCompare(b.name),
    )
    .slice(0, limit);
}

export interface InteractionRow {
  readonly id: string;
  readonly channel: string;
  readonly direction: string;
  readonly subject: string;
  readonly body: string;
  readonly outcome: string;
  readonly followUpAt: string;
  readonly by: string;
  readonly at: string;
}

/** `listInteractions` → rows and the total across pages. */
export function parseInteractions(raw: unknown): {
  readonly items: readonly InteractionRow[];
  readonly total: number;
} {
  const row = raw && typeof raw === 'object' ? (raw as Record<string, unknown>) : {};
  const list = Array.isArray(row['interactions']) ? (row['interactions'] as unknown[]) : [];
  const items = list
    .filter((entry): entry is Record<string, unknown> => !!entry && typeof entry === 'object')
    .map((entry) => ({
      id: text(entry['id']),
      channel: text(entry['channel']) || 'note',
      direction: text(entry['direction']) || 'internal',
      subject: text(entry['subject']),
      body: text(entry['body']),
      outcome: text(entry['outcome']),
      followUpAt: text(entry['follow_up_at']),
      by: text(entry['performed_by_name']),
      at: text(entry['created_at']),
    }));
  return { items, total: Math.max(num(row['total']), items.length) };
}

export const INTERACTION_CHANNELS = [
  { value: 'call', label: 'Call' },
  { value: 'email', label: 'Email' },
  { value: 'meeting', label: 'Meeting' },
  { value: 'visit', label: 'Visit' },
  { value: 'whatsapp', label: 'WhatsApp' },
  { value: 'sms', label: 'SMS' },
  { value: 'support', label: 'Support' },
  { value: 'note', label: 'Note' },
  { value: 'other', label: 'Other' },
] as const;

export const INTERACTION_DIRECTIONS = [
  { value: 'outbound', label: 'We reached out' },
  { value: 'inbound', label: 'They reached us' },
  { value: 'internal', label: 'Internal note' },
] as const;

type InteractionChannel = (typeof INTERACTION_CHANNELS)[number]['value'];
type InteractionDirection = (typeof INTERACTION_DIRECTIONS)[number]['value'];

export interface InteractionDraft {
  readonly channel: InteractionChannel;
  readonly direction: InteractionDirection;
  readonly subject: string;
  readonly body: string;
  readonly outcome: string;
  /** `YYYY-MM-DD` or empty. */
  readonly followUp: string;
}

/**
 * The `logInteraction` payload, or the problem that keeps it from being sent
 * and the field it belongs to.
 */
export function interactionPayload(
  customerId: string,
  draft: InteractionDraft,
):
  | { readonly ok: true; readonly payload: Record<string, unknown> }
  | {
      readonly ok: false;
      readonly field: 'subject' | 'body' | 'followUp';
      readonly error: string;
    } {
  const subject = draft.subject.trim();
  const body = draft.body.trim();
  if (!subject) return { ok: false, field: 'subject', error: 'Give the interaction a subject.' };
  if (!body) return { ok: false, field: 'body', error: 'Write what happened.' };
  if (draft.followUp && !/^\d{4}-\d{2}-\d{2}$/.test(draft.followUp)) {
    return { ok: false, field: 'followUp', error: 'The follow-up date is not a date.' };
  }
  return {
    ok: true,
    payload: {
      entity_type: 'customer',
      entity_id: customerId,
      channel: draft.channel,
      direction: draft.direction,
      subject,
      body,
      ...(draft.outcome.trim() ? { outcome: draft.outcome.trim() } : {}),
      ...(draft.followUp ? { follow_up_at: draft.followUp } : {}),
      // No author: the server records the signed-in user and their name.
    },
  };
}

export interface LoyaltyBalance {
  readonly points: number;
  readonly earned: number;
  readonly redeemed: number;
  readonly tier: string;
  readonly status: string;
  readonly joinedAt: string;
}

/** `GET /loyalty/points/{customerId}` → the account's balance. */
export function parseLoyaltyBalance(raw: unknown): LoyaltyBalance | null {
  if (!raw || typeof raw !== 'object') return null;
  const row = raw as Record<string, unknown>;
  if (!('total_points' in row) && !('customer_id' in row)) return null;
  return {
    points: num(row['total_points']),
    earned: num(row['total_earned']),
    redeemed: num(row['total_redeemed']),
    tier: text(row['tier']),
    status: text(row['status']) || 'active',
    joinedAt: text(row['joined_at']),
  };
}

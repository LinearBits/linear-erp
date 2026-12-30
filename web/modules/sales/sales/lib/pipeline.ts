import type { ErpEntityAction, ErpFieldOption, ErpRecord, ErpTone } from '@erp/kit/entity';
import { QUOTATION_ACTIONS, SALES_ORDER_ACTIONS } from './actions';
import { QUOTATION_STATUSES, SALES_ORDER_STATUSES } from './statuses';
import { dayDiff, num, text } from './documents';
import { formatMoney } from '@erp/kit/format';
import { winRate as decidedShare } from './overview';

/**
 * The sales pipeline: quotations or sales orders as a board, one column per
 * status. A card moves only by a lifecycle step the server allows (the row
 * actions in `actions.ts`), so a drop onto a column runs that step and a
 * column no step reaches is not a drop target.
 */

export type PipelineKind = 'quotations' | 'orders';

interface PipelineStage {
  readonly id: string;
  readonly title: string;
  readonly tone: ErpTone;
  /** Lost or cancelled: hidden until the viewer asks for closed stages. */
  readonly closed: boolean;
}

export interface PipelineSpec {
  readonly kind: PipelineKind;
  readonly entity: 'Quotation' | 'SalesOrder';
  /** Entity surface id in the sales module, for `?record=` links. */
  readonly surface: 'quotations' | 'orders';
  /** Permission resource of the records. */
  readonly resource: 'quotations' | 'sales_orders';
  readonly numberField: string;
  /** Date shown on a card. */
  readonly dateField: string;
  /** Server-sortable order for each column. */
  readonly sort: string;
  readonly metricsFunction: 'getQuotationMetrics' | 'getSalesOrderMetrics';
  readonly stages: readonly PipelineStage[];
  readonly actions: readonly ErpEntityAction[];
  /** The action that moves a record into each stage. */
  readonly moves: Readonly<Record<string, string>>;
  readonly fields: readonly string[];
}

function stages(options: readonly ErpFieldOption[], closed: readonly string[]): PipelineStage[] {
  return options.map((option) => ({
    id: option.value,
    title: option.label,
    tone: option.tone ?? 'neutral',
    closed: closed.includes(option.value),
  }));
}

export const PIPELINES: Readonly<Record<PipelineKind, PipelineSpec>> = {
  quotations: {
    kind: 'quotations',
    entity: 'Quotation',
    surface: 'quotations',
    resource: 'quotations',
    numberField: 'quotation_number',
    dateField: 'valid_until',
    sort: '-created_at',
    metricsFunction: 'getQuotationMetrics',
    stages: stages(QUOTATION_STATUSES, ['rejected', 'expired', 'cancelled']),
    actions: QUOTATION_ACTIONS,
    moves: {
      sent: 'send',
      accepted: 'accept',
      rejected: 'reject',
      expired: 'expire',
      converted: 'convert',
      cancelled: 'cancel',
    },
    fields: [
      'id',
      'quotation_number',
      'customer_id',
      'customer_name',
      'total',
      'currency',
      'status',
      'valid_until',
      'created_at',
      'updated_at',
    ],
  },
  orders: {
    kind: 'orders',
    entity: 'SalesOrder',
    surface: 'orders',
    resource: 'sales_orders',
    numberField: 'order_number',
    dateField: 'order_date',
    sort: '-order_date',
    metricsFunction: 'getSalesOrderMetrics',
    stages: stages(SALES_ORDER_STATUSES, ['cancelled']),
    actions: SALES_ORDER_ACTIONS,
    moves: {
      confirmed: 'confirm',
      processing: 'process',
      invoiced: 'invoice',
      cancelled: 'cancel',
    },
    fields: [
      'id',
      'order_number',
      'customer_id',
      'customer_name',
      'total',
      'currency',
      'status',
      'order_date',
      'delivery_date',
      'created_at',
      'updated_at',
    ],
  },
};

export const PIPELINE_KINDS: readonly PipelineKind[] = ['quotations', 'orders'];

export function statusOf(record: ErpRecord): string {
  return String(record['status'] ?? '').toLowerCase();
}

/** The lifecycle step that moves `record` into `stage`, when the server allows that move. */
export function moveAction(
  spec: PipelineSpec,
  record: ErpRecord,
  stage: string,
): ErpEntityAction | null {
  const id = spec.moves[stage];
  if (!id) return null;
  const action = spec.actions.find((a) => a.id === id);
  if (!action) return null;
  const from = statusOf(record);
  if (from === stage) return null;
  return !action.from || action.from.includes(from) ? action : null;
}

/** The stages shown: every open stage, plus the closed ones when asked for. */
export function visibleStages(spec: PipelineSpec, showClosed: boolean): readonly PipelineStage[] {
  return spec.stages.filter((stage) => showClosed || !stage.closed);
}

export function sumAmounts(records: readonly ErpRecord[]): number {
  return records.reduce((sum, record) => sum + num(record['total']), 0);
}

export function cardCurrency(record: ErpRecord, fallback: string | undefined): string | undefined {
  const raw = record['raw_payload'];
  const embedded =
    raw && typeof raw === 'object' ? (raw as Record<string, unknown>)['currency'] : '';
  return (text(record['currency']) || text(embedded) || fallback)?.trim().toUpperCase();
}

export function stageAmounts(records: readonly ErpRecord[], fallback: string | undefined): string {
  const groups = new Map<string | undefined, ErpRecord[]>();
  for (const record of records) {
    const currency = cardCurrency(record, fallback);
    const group = groups.get(currency) ?? [];
    group.push(record);
    groups.set(currency, group);
  }
  return Array.from(groups, ([currency, group]) => formatMoney(sumAmounts(group), currency)).join(
    ' · ',
  );
}

export const DEADLINES = ['all', 'overdue', 'soon'] as const;
export type Deadline = (typeof DEADLINES)[number];

export function deadlineFor(spec: PipelineSpec, record: ErpRecord, today: string): Deadline {
  const active =
    spec.kind === 'quotations'
      ? ['draft', 'sent']
      : ['pending', 'pending_approval', 'confirmed', 'processing'];
  if (!active.includes(statusOf(record))) return 'all';
  const days = daysUntil(
    record[spec.kind === 'quotations' ? 'valid_until' : 'delivery_date'],
    today,
  );
  if (days === null || days > 3) return 'all';
  return days < 0 ? 'overdue' : 'soon';
}

/**
 * Share of decided quotations that were won: accepted or converted, over
 * those plus the rejected and expired. Null before any was decided.
 */
export function winRate(counts: Readonly<Record<string, number>>): number | null {
  return decidedShare(
    (counts['accepted'] ?? 0) + (counts['converted'] ?? 0),
    (counts['rejected'] ?? 0) + (counts['expired'] ?? 0),
  );
}

/** Share of orders that reached an invoice, over those not cancelled. Null with no orders. */
export function invoicedRate(counts: Readonly<Record<string, number>>): number | null {
  const all = Object.entries(counts)
    .filter(([status]) => status !== 'cancelled')
    .reduce((sum, [, n]) => sum + n, 0);
  return all > 0 ? (counts['invoiced'] ?? 0) / all : null;
}

/** Whole days from `today` (YYYY-MM-DD) until `value`'s day; negative when past. Null without a date. */
export function daysUntil(value: unknown, today: string): number | null {
  if (typeof value !== 'string' || value.length < 10) return null;
  const days = dayDiff(today, value.slice(0, 10));
  return Number.isNaN(days) ? null : days;
}

interface DocumentMetrics {
  readonly total: number;
  readonly positive: number;
  readonly pending: number;
  readonly amount: number;
  readonly currencies: readonly string[];
  readonly amounts?: Readonly<Record<string, number>>;
}

/** `getQuotationMetrics` / `getSalesOrderMetrics` → one shape. */
export function parseDocumentMetrics(raw: unknown): DocumentMetrics {
  const row = raw && typeof raw === 'object' ? (raw as Record<string, unknown>) : {};
  const byCurrency = row['amounts_by_currency'];
  const amounts =
    byCurrency && typeof byCurrency === 'object' && !Array.isArray(byCurrency)
      ? Object.fromEntries(Object.entries(byCurrency).map(([key, value]) => [key, num(value)]))
      : {};
  return {
    total: num(row['total_count']),
    positive: num(row['accepted_count'] ?? row['confirmed_count']),
    pending: num(row['pending_count']),
    amount: num(row['total_amount']),
    currencies: Object.keys(amounts).sort(),
    ...(Object.keys(amounts).length > 0 ? { amounts } : {}),
  };
}

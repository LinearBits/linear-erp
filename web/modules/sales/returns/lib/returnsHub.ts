import { erpModulePath } from '@erp/erpPaths';
import {
  humanize,
  type ErpEntityAction,
  type ErpFieldOption,
  type ErpRecord,
} from '@erp/kit/entity';
import { RMA_STEPS } from './actions';
import { RMA_PRIORITIES } from './statuses';

/**
 * Returns hub figures (linear-erp `RmaHub`, `ReturnsCrossLinks`,
 * `ReturnInlineDetail`): RMA requests as a board whose moves are the
 * lifecycle steps, refunds summed by how they were paid back, and the links
 * from a return to its sale, the sale's invoice, and that invoice's credit
 * notes.
 */

const num = (value: unknown): number => {
  const n = Number(value);
  return Number.isFinite(n) ? n : 0;
};

const text = (value: unknown): string =>
  typeof value === 'string' && value.trim() ? value.trim() : '';

export const RMA_BOARD = [
  'draft',
  'submitted',
  'approved',
  'received',
  'closed',
  'rejected',
] as const;

/** The step that moves an RMA request from its status into `to`, or null when none does. */
export function rmaMove(record: ErpRecord, to: string): ErpEntityAction | null {
  const from = String(record['status'] ?? '').toLowerCase();
  const id =
    from === 'draft' && to === 'submitted'
      ? 'submit'
      : from === 'submitted'
        ? to === 'approved'
          ? 'approve'
          : to === 'rejected'
            ? 'reject'
            : ''
        : '';
  return RMA_STEPS.find((action) => action.id === id) ?? null;
}

/** A request's priority as its option; an unknown one shows as itself. */
export function priorityOption(value: unknown): ErpFieldOption {
  const key = String(value ?? '').toLowerCase();
  return (
    RMA_PRIORITIES.find((option) => option.value === key) ?? {
      value: key,
      label: key || '—',
      tone: 'neutral',
    }
  );
}

export interface RmaEligibilitySummary {
  readonly label: string;
  readonly reason?: string | undefined;
}

/**
 * Summarizes `raw_payload.eligibility_policy` persisted when an RMA request
 * is submitted (restocking fee %, preferred resolution, auto-approval, reason).
 */
export function rmaEligibilitySummary(
  row: ErpRecord | null | undefined,
): RmaEligibilitySummary | null {
  if (!row) return null;
  let raw: unknown = row['raw_payload'];
  if (typeof raw === 'string') {
    try {
      raw = JSON.parse(raw);
    } catch {
      return null;
    }
  }
  if (!raw || typeof raw !== 'object') return null;
  const pol = (raw as Record<string, unknown>)['eligibility_policy'];
  if (!pol || typeof pol !== 'object') return null;
  const policy = pol as Record<string, unknown>;
  const parts: string[] = [];
  if (
    typeof policy['restocking_fee_pct'] === 'number' &&
    Number.isFinite(policy['restocking_fee_pct'])
  ) {
    const fee = policy['restocking_fee_pct'];
    parts.push(fee > 0 ? `${fee}% restocking` : 'No restocking fee');
  }
  const resolution = text(policy['resolution']);
  if (resolution) parts.push(humanize(resolution));
  if (policy['auto_approve'] === true) parts.push('Auto-approved');
  const reason = text(policy['reason']);
  if (parts.length === 0 && !reason) return null;
  return {
    label: parts.length > 0 ? parts.join(' · ') : humanize(reason),
    reason: reason ? humanize(reason) : undefined,
  };
}

/** The next wider choice after `value` (a longer look-back window), or null at the widest. */
export function widerWindow<T extends string>(value: T, windows: readonly T[]): T | null {
  const index = windows.indexOf(value);
  return index >= 0 ? (windows[index + 1] ?? null) : null;
}

/** A payback method as words: `store_credit` reads "Store credit". */
export function methodLabel(method: string): string {
  return method.replace(/_/g, ' ').replace(/^./, (c) => c.toUpperCase());
}

export interface RefundSummary {
  readonly count: number;
  readonly refunded: number;
  readonly restockingFees: number;
  readonly voided: number;
  /** Refunded amount per payback method, largest first. */
  readonly byMethod: readonly {
    readonly method: string;
    readonly amount: number;
    readonly count: number;
  }[];
}

/** A return carries the sale currency in its own payload. */
export function returnCurrency(row: ErpRecord): string {
  const direct = text(row['currency']);
  if (direct) return direct.toUpperCase();
  let raw: unknown = row['raw_payload'];
  if (typeof raw === 'string') {
    try {
      raw = JSON.parse(raw);
    } catch {
      return '';
    }
  }
  if (!raw || typeof raw !== 'object') return '';
  return text((raw as Record<string, unknown>)['currency']).toUpperCase();
}

export function refundMethod(row: ErpRecord): string {
  return text(row['payment_method_refunded']).toLowerCase() || 'other';
}

/** Standing refunds (voided ones left out, but counted) by payback method. */
export function summarizeRefunds(rows: readonly ErpRecord[]): RefundSummary {
  let refunded = 0;
  let restockingFees = 0;
  let voided = 0;
  let count = 0;
  const methods = new Map<string, { amount: number; count: number }>();
  for (const row of rows) {
    if (row['voided'] === true) {
      voided += 1;
      continue;
    }
    count += 1;
    const total = num(row['total']);
    refunded += total;
    restockingFees += num(row['restocking_fee']);
    const method = refundMethod(row);
    const entry = methods.get(method) ?? { amount: 0, count: 0 };
    entry.amount += total;
    entry.count += 1;
    methods.set(method, entry);
  }
  return {
    count,
    refunded,
    restockingFees,
    voided,
    byMethod: [...methods.entries()]
      .map(([method, entry]) => ({ method, ...entry }))
      .sort((a, b) => b.amount - a.amount),
  };
}

/** `getReturnMetrics` window totals: every standing return since the window began. */
export interface ReturnWindowTotals {
  readonly count?: number;
  readonly refunded?: number;
  readonly restocking_fees?: number;
  readonly by_method?: readonly { method?: string; amount?: number; count?: number }[];
  readonly voided?: number;
  readonly by_currency?: readonly (ReturnWindowTotals & { readonly currency: string })[];
}

/**
 * The window's refund figures: the server's totals over every return when it
 * gave them, else the rows read (`sampled` says the rows may not be all of them).
 */
export function windowRefunds(
  sample: RefundSummary,
  totals: ReturnWindowTotals | undefined,
): RefundSummary & { readonly sampled: boolean } {
  if (!totals) return { ...sample, sampled: true };
  return {
    count: num(totals.count),
    refunded: num(totals.refunded),
    restockingFees: num(totals.restocking_fees),
    voided: totals.voided ?? sample.voided,
    byMethod: (totals.by_method ?? [])
      .map((row) => ({
        method: text(row.method).toLowerCase() || 'other',
        amount: num(row.amount),
        count: num(row.count),
      }))
      .sort((a, b) => b.amount - a.amount),
    sampled: false,
  };
}

/** Older servers only give combined amounts. Use loaded rows when those amounts mix currencies. */
export function refundGroups(
  rows: readonly ErpRecord[],
  totals: ReturnWindowTotals | undefined,
  base: string | undefined,
  allTime: Record<string, number> | undefined,
  splitUnknown = false,
) {
  const known = new Set(Object.keys(allTime ?? {}));
  for (const row of rows) {
    const code = returnCurrency(row);
    if (code && row['voided'] !== true) known.add(code);
  }
  const unknown = rows.filter((row) => row['voided'] !== true && !returnCurrency(row));
  const fallback = known.size === 1 ? ([...known][0] ?? '') : known.size > 1 ? '' : (base ?? '');
  const sample = summarizeRefunds(rows);
  const voided = totals?.voided ?? sample.voided;
  if (totals?.by_currency?.length) {
    const groups = totals.by_currency.map((group) => ({
      currency: group.currency,
      summary: windowRefunds(sample, group),
    }));
    if (unknown.length > 0 && !groups.some((group) => group.currency === '')) {
      groups.push({ currency: '', summary: windowRefunds(summarizeRefunds(unknown), undefined) });
    }
    return { voided, groups };
  }
  if (known.size <= 1 && !(splitUnknown && unknown.length > 0)) {
    return { voided, groups: [{ currency: fallback, summary: windowRefunds(sample, totals) }] };
  }
  const byCurrency = new Map<string, ErpRecord[]>();
  for (const row of rows) {
    if (row['voided'] === true) continue;
    const code = returnCurrency(row);
    const group = byCurrency.get(code) ?? [];
    group.push(row);
    byCurrency.set(code, group);
  }
  return {
    voided,
    groups: [...byCurrency].map(([currency, group]) => ({
      currency,
      summary: windowRefunds(summarizeRefunds(group), undefined),
    })),
  };
}

export interface ReturnLink {
  readonly key: 'sale' | 'invoice' | 'customer';
  readonly label: string;
  readonly to: string;
}

/**
 * Where a return leads: the till sale it refunds, the invoice raised for that
 * sale (whose page lists its credit notes and returns), and the customer.
 */
export function returnLinks(row: ErpRecord): readonly ReturnLink[] {
  const links: ReturnLink[] = [];
  const sale = text(row['sale_id']);
  if (sale) {
    links.push({
      key: 'sale',
      label: 'Sale',
      to: `${erpModulePath('pos', 'sales')}?record=${encodeURIComponent(sale)}`,
    });
    links.push({
      key: 'invoice',
      label: text(row['invoice_number']) ? `Invoice ${text(row['invoice_number'])}` : 'Invoice',
      to: `${erpModulePath('sales', 'invoices')}?f.sale_id=${encodeURIComponent(sale)}&status=all`,
    });
  }
  const customer = text(row['customer_id']);
  if (customer) {
    links.push({
      key: 'customer',
      label: text(row['customer_name']) || 'Customer',
      to: `${erpModulePath('customers', 'profile')}?id=${encodeURIComponent(customer)}`,
    });
  }
  return links;
}

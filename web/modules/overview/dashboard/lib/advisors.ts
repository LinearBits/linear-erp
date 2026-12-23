import { erpModulePath } from '@erp/erpPaths';
import { isoDayOf } from '@erp/kit/days';
import { formatCount, formatMoney, formatQuantity } from '@erp/kit/format';
import type { PlatformCategory } from '@linearbits/sdk';
import { num } from '@erp/kit/salesAnalytics';
import { plural } from '@/lib/utils/plural';
import { recordLink } from './dashboardWidgets';

/**
 * Advisors (linear-erp `domains/dashboard` Advisors page): rule-based checks
 * that read a bounded slice of the books and say what needs a look — stock to
 * reorder, invoices past due, payroll waiting on someone, contracts running
 * out, and requests waiting for approval. Each check is a pure shaper here
 * (contracts and subscriptions in `advisorRenewals.ts`, approvals in
 * `advisorApprovals.ts`); `advisorChecks.ts` fetches the rows.
 */

export type AdvisorSeverity = 'critical' | 'warning' | 'info';

export const ADVISOR_SEVERITIES = [
  { value: 'critical', label: 'Critical', noun: 'critical findings' },
  { value: 'warning', label: 'Warnings', noun: 'warnings' },
  { value: 'info', label: 'Suggestions', noun: 'suggestions' },
] as const satisfies readonly { value: AdvisorSeverity; label: string; noun: string }[];

const SEVERITY_RANK: Readonly<Record<AdvisorSeverity, number>> = {
  critical: 0,
  warning: 1,
  info: 2,
};

/** One record a finding names, opened on its own screen. */
export interface AdvisorSample {
  readonly id: string;
  readonly label: string;
  readonly detail: string;
  readonly to: string;
}

export interface AdvisorFinding {
  readonly id: string;
  readonly severity: AdvisorSeverity;
  /** The sidebar group the records belong to; it picks the card's hue. */
  readonly area: PlatformCategory;
  readonly title: string;
  readonly description: string;
  readonly count: number;
  /** `count`, with a "+" when the check read only part of the records. */
  readonly countLabel: string;
  readonly link: { readonly label: string; readonly to: string };
  readonly samples: readonly AdvisorSample[];
}

export type AdvisorRow = Readonly<Record<string, unknown>>;
type Row = AdvisorRow;

/** A list read: the rows it returned and how many records matched. */
export interface AdvisorPage {
  readonly items: readonly Row[];
  readonly total: number;
}

/** Records a finding names at most. */
export const SAMPLE_LIMIT = 3;
const DAY_MS = 86_400_000;

/** A trimmed string field, or '' for anything else. */
export const trimmedText = (value: unknown): string =>
  typeof value === 'string' ? value.trim() : '';

/** A module list screen, optionally narrowed by query parameters. */
export function listLink(
  moduleId: string,
  surface: string,
  query: Record<string, string> = {},
): string {
  const params = new URLSearchParams(query).toString();
  return params
    ? `${erpModulePath(moduleId, surface)}?${params}`
    : erpModulePath(moduleId, surface);
}

/** Whole days from `from` to `to` (YYYY-MM-DD or timestamps); null when either is missing. */
export function daysFrom(from: unknown, to: unknown): number | null {
  const a = isoDayOf(from);
  const b = isoDayOf(to);
  if (!a || !b) return null;
  return Math.round((Date.parse(`${b}T00:00:00Z`) - Date.parse(`${a}T00:00:00Z`)) / DAY_MS);
}

/** "12", or "12+" when `fetched` stopped short of `total` and more may be among the unread. */
export function boundedCount(count: number, total: number, fetched: number): string {
  return total > fetched ? `${formatCount(count)}+` : formatCount(count);
}

/**
 * Rows' amounts added up per currency ("$120.00 + €40.00"): a foreign-currency
 * document carries its own currency, so its amount never adds into another's.
 * Rows without a currency are in `fallback`, which is listed first.
 */
export function moneyByCurrency(
  rows: readonly Row[],
  field: string,
  fallback: string | undefined,
): string {
  const base = (fallback ?? '').trim().toUpperCase();
  const totals = new Map<string, number>();
  for (const row of rows) {
    const code = trimmedText(row['currency']).toUpperCase() || base;
    totals.set(code, (totals.get(code) ?? 0) + num(row[field]));
  }
  if (totals.size === 0) return formatMoney(0, fallback);
  return [...totals.entries()]
    .sort(([a], [b]) => (a === base ? -1 : b === base ? 1 : a.localeCompare(b)))
    .map(([code, amount]) => formatMoney(amount, code || fallback))
    .join(' + ');
}

/** Most severe first; within a severity, the bigger count first. */
export function sortFindings(findings: readonly AdvisorFinding[]): AdvisorFinding[] {
  return [...findings].sort(
    (a, b) =>
      SEVERITY_RANK[a.severity] - SEVERITY_RANK[b.severity] ||
      b.count - a.count ||
      a.title.localeCompare(b.title),
  );
}

export function countBySeverity(
  findings: readonly AdvisorFinding[],
): Readonly<Record<AdvisorSeverity, number>> {
  const counts: Record<AdvisorSeverity, number> = { critical: 0, warning: 0, info: 0 };
  for (const finding of findings) counts[finding.severity] += 1;
  return counts;
}

/* ── Stock ──────────────────────────────────────────────────────────────── */

export interface RawLowStock {
  readonly count?: unknown;
  readonly items?: readonly Row[] | null | undefined;
}

/** `getLowStockItems {limit, by_product}`: items at or below their reorder level. */
export function lowStockFindings(raw: RawLowStock | null | undefined): AdvisorFinding[] {
  const items = raw?.items ?? [];
  const count = Math.max(num(raw?.count), items.length);
  if (count === 0) return [];
  const empty = items.filter((item) => num(item['on_hand']) <= 0).length;
  const samples = items.slice(0, SAMPLE_LIMIT).flatMap((item) => {
    const id = trimmedText(item['product_id']);
    if (!id) return [];
    const variant = trimmedText(item['variant_name']);
    const name = trimmedText(item['name']) || trimmedText(item['sku']) || 'Product';
    return [
      {
        id,
        label: variant ? `${name} · ${variant}` : name,
        detail: `${formatQuantity(num(item['on_hand']))} on hand · reorder at ${formatQuantity(num(item['threshold']))}`,
        to: recordLink('catalog', 'products', id),
      },
    ];
  });
  return [
    {
      id: 'inventory-low-stock',
      severity: empty > 0 ? 'critical' : 'warning',
      area: 'Operations',
      title:
        count === 1
          ? 'A product is at or below its reorder level'
          : `${formatCount(count)} products are at or below their reorder level`,
      description:
        empty > 0
          ? `${formatCount(empty)} of them ${plural(empty, 'has', 'have')} nothing left on hand. Reorder before customers find the shelf empty.`
          : 'Reorder before they run out: a purchase order now arrives before the shelf is empty.',
      count,
      countLabel: formatCount(count),
      link: { label: 'Open low stock', to: erpModulePath('inventory', 'low-stock') },
      samples,
    },
  ];
}

/* ── Invoices ───────────────────────────────────────────────────────────── */

/** Invoice statuses that still expect a payment. */
export const OPEN_INVOICE_STATUSES = ['sent', 'partially_paid', 'overdue'] as const;

/**
 * Open sales invoices due before `today` with money still owed. Nothing moves
 * an invoice to "overdue" on its own, so overdue is read from the due date.
 */
export function overdueInvoiceFindings(
  page: AdvisorPage,
  today: string,
  currency: string | undefined,
): AdvisorFinding[] {
  const overdue = page.items.filter(
    (row) => num(row['balance_due']) > 0 && (daysFrom(row['due_at'], today) ?? 0) > 0,
  );
  if (overdue.length === 0) return [];
  const partial = page.total > page.items.length;
  const owed = moneyByCurrency(overdue, 'balance_due', currency);
  const oldest = Math.max(...overdue.map((row) => daysFrom(row['due_at'], today) ?? 0));
  const count = partial ? page.total : overdue.length;
  return [
    {
      id: 'finance-overdue-invoices',
      severity: 'critical',
      area: 'Sales',
      title:
        count === 1
          ? 'An invoice is past its due date'
          : `${formatCount(count)} invoices are past due`,
      description: `${partial ? 'At least ' : ''}${owed} is still owed, the oldest ${formatCount(oldest)} ${plural(oldest, 'day', 'days')} late. Follow up with the customers to collect it.`,
      count,
      countLabel: formatCount(count),
      link: { label: 'Open invoices', to: listLink('sales', 'invoices', { sort: 'due_at' }) },
      samples: overdue.slice(0, SAMPLE_LIMIT).map((row) => {
        const id = trimmedText(row['id']);
        const late = daysFrom(row['due_at'], today) ?? 0;
        return {
          id,
          label: [
            trimmedText(row['invoice_number']) || 'Invoice',
            trimmedText(row['customer_name']),
          ]
            .filter(Boolean)
            .join(' · '),
          detail: `${formatMoney(num(row['balance_due']), trimmedText(row['currency']) || currency)} · ${formatCount(late)} ${plural(late, 'day', 'days')} late`,
          to: recordLink('sales', 'invoices', id),
        };
      }),
    },
  ];
}

/* ── Payroll ────────────────────────────────────────────────────────────── */

export interface PayrollPages {
  /** Calculated runs waiting for approval. */
  readonly calculated: AdvisorPage | null;
  /** Approved runs not paid yet. */
  readonly approved: AdvisorPage | null;
  /** Runs that paid some of their employees. */
  readonly partlyPaid?: AdvisorPage | null;
  /** Runs whose calculation failed. */
  readonly failed: AdvisorPage | null;
  /** Salary advances and loans nobody decided on yet. */
  readonly loanRequests?: AdvisorPage | null;
}

function runSample(row: Row, currency: string | undefined, today: string): AdvisorSample {
  const id = trimmedText(row['id']);
  const payIn = daysFrom(today, row['pay_date']);
  const when =
    payIn === null
      ? ''
      : payIn < 0
        ? ` · pay date ${formatCount(-payIn)} ${plural(-payIn, 'day', 'days')} ago`
        : payIn === 0
          ? ' · pay date today'
          : ` · pays in ${formatCount(payIn)} ${plural(payIn, 'day', 'days')}`;
  return {
    id,
    label: trimmedText(row['run_number']) || 'Payroll run',
    detail: `${formatMoney(num(row['total_net']), trimmedText(row['currency']) || currency)} net${when}`,
    to: recordLink('payroll', 'runs', id),
  };
}

export function payrollFindings(
  pages: PayrollPages,
  today: string,
  currency: string | undefined,
): AdvisorFinding[] {
  const findings: AdvisorFinding[] = [];
  const runsLink = (status: string) => listLink('payroll', 'runs', { status });
  const { failed, approved, partlyPaid, calculated, loanRequests } = pages;
  if (failed && failed.total > 0) {
    findings.push({
      id: 'payroll-failed',
      severity: 'critical',
      area: 'People',
      title:
        failed.total === 1
          ? 'A payroll run failed to calculate'
          : `${formatCount(failed.total)} payroll runs failed to calculate`,
      description:
        'Fix what stopped the run (a missing salary or tax band) and run the period again, or nobody is paid for it.',
      count: failed.total,
      countLabel: formatCount(failed.total),
      link: { label: 'Open failed runs', to: runsLink('error') },
      samples: failed.items.slice(0, SAMPLE_LIMIT).map((row) => runSample(row, currency, today)),
    });
  }
  if (approved && approved.total > 0) {
    const late = approved.items.some((row) => (daysFrom(row['pay_date'], today) ?? 0) > 0);
    const net = moneyByCurrency(approved.items, 'total_net', currency);
    const owed = `${approved.total > approved.items.length ? 'At least ' : ''}${net}`;
    findings.push({
      id: 'payroll-unpaid',
      severity: late ? 'critical' : 'warning',
      area: 'People',
      title:
        approved.total === 1
          ? 'An approved payroll run is not paid yet'
          : `${formatCount(approved.total)} approved payroll runs are not paid yet`,
      description: late
        ? `A pay date has passed. ${owed} in net pay is approved and waiting to go out.`
        : `${owed} in net pay is approved. Mark the runs paid once the bank transfer goes out.`,
      count: approved.total,
      countLabel: formatCount(approved.total),
      link: { label: 'Open approved runs', to: runsLink('approved') },
      samples: approved.items.slice(0, SAMPLE_LIMIT).map((row) => runSample(row, currency, today)),
    });
  }
  if (partlyPaid && partlyPaid.total > 0) {
    findings.push({
      id: 'payroll-part-paid',
      severity: 'critical',
      area: 'People',
      title:
        partlyPaid.total === 1
          ? 'A payroll run has employees who are not paid yet'
          : `${formatCount(partlyPaid.total)} payroll runs have employees who are not paid yet`,
      description:
        'Part of the run is paid and the rest is still owed, or a payment came back. Open the run and pay the rest.',
      count: partlyPaid.total,
      countLabel: formatCount(partlyPaid.total),
      link: { label: 'Open partly paid runs', to: runsLink('partially_paid') },
      samples: partlyPaid.items
        .slice(0, SAMPLE_LIMIT)
        .map((row) => runSample(row, currency, today)),
    });
  }
  if (calculated && calculated.total > 0) {
    const due = calculated.items.some((row) => {
      const payIn = daysFrom(today, row['pay_date']);
      return payIn !== null && payIn <= 3;
    });
    findings.push({
      id: 'payroll-awaiting-approval',
      severity: due ? 'warning' : 'info',
      area: 'People',
      title:
        calculated.total === 1
          ? 'A payroll run is waiting for approval'
          : `${formatCount(calculated.total)} payroll runs are waiting for approval`,
      description: due
        ? 'A pay date is close. Review the payslips and approve the run so pay goes out on time.'
        : 'Review the payslips and approve the run before its pay date.',
      count: calculated.total,
      countLabel: formatCount(calculated.total),
      link: { label: 'Review runs', to: runsLink('calculated') },
      samples: calculated.items
        .slice(0, SAMPLE_LIMIT)
        .map((row) => runSample(row, currency, today)),
    });
  }
  if (loanRequests && loanRequests.total > 0) {
    findings.push({
      id: 'payroll-loan-requests',
      severity: 'info',
      area: 'People',
      title:
        loanRequests.total === 1
          ? 'A salary advance or loan is waiting for an answer'
          : `${formatCount(loanRequests.total)} salary advances and loans are waiting for an answer`,
      description: 'Approve it or turn it down. Nothing is paid out until someone approves it.',
      count: loanRequests.total,
      countLabel: formatCount(loanRequests.total),
      link: {
        label: 'Review requests',
        to: listLink('payroll', 'loans', { status: 'requested' }),
      },
      samples: loanRequests.items.slice(0, SAMPLE_LIMIT).map((row) => ({
        id: trimmedText(row['id']),
        label: row['kind'] === 'loan' ? 'Loan' : 'Salary advance',
        detail: formatMoney(num(row['principal']), currency),
        to: recordLink('payroll', 'loans', trimmedText(row['id'])),
      })),
    });
  }
  return findings;
}

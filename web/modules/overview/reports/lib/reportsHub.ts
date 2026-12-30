import { erpModulePath } from '@erp/erpPaths';
import type { PlatformCategory } from '@linearbits/sdk';
import { num } from '@erp/kit/salesAnalytics';
import type { ReportRange } from './salesReport';

/**
 * The reports overview (linear-erp `/reports` hub and ReportsDashboard): one
 * headline section per area — sales (`getSalesAnalytics`), money owed
 * (`getFinanceMetrics`), stock (`getInventoryHubStats`) and payroll
 * (`getPayrollYearSummary`) — and the library of report screens.
 */

/** The sales windows the overview offers (the sales report has the rest). */
export const HUB_RANGES = [
  { value: '7d', label: '7 days' },
  { value: '30d', label: '30 days' },
  { value: 'this_month', label: 'This month' },
  { value: 'this_year', label: 'This year' },
] as const satisfies readonly { value: ReportRange; label: string }[];

export type HubRange = (typeof HUB_RANGES)[number]['value'];

export const DEFAULT_HUB_RANGE: HubRange = '30d';

export function isHubRange(value: unknown): value is HubRange {
  return HUB_RANGES.some((r) => r.value === value);
}

/** The sales report with the same range open. */
export function salesReportPath(range: HubRange): string {
  const base = erpModulePath('reports', 'sales');
  return range === '30d' ? base : `${base}?range=${range}`;
}

/** The pivot builder opened on an entity, a row field and a measure. */
export function pivotPath(entity: string, rows: string, measure = 'count', cols?: string): string {
  const query: Record<string, string> = { entity, rows, measure };
  if (cols) query['cols'] = cols;
  return `${erpModulePath('reports', 'pivot')}?${new URLSearchParams(query).toString()}`;
}

/* ── Stock ──────────────────────────────────────────────────────────────── */

export interface RawInventoryStats {
  readonly total_products?: unknown;
  readonly low_stock_count?: unknown;
  readonly out_of_stock_count?: unknown;
  readonly total_value?: unknown;
  readonly valuation_currency?: unknown;
  readonly valuation_incomplete?: unknown;
  readonly stats_incomplete?: unknown;
}

export interface InventoryStats {
  readonly products: number;
  readonly low: number;
  readonly out: number;
  /** null when the server could not value the stock. */
  readonly value: number | null;
  readonly currency: string | undefined;
  /** The counts could not be aggregated; zeros are not to be trusted. */
  readonly incomplete: boolean;
  /** Products with stock at a healthy level, 0–1. */
  readonly healthyShare: number;
}

export function shapeInventoryStats(raw: RawInventoryStats | null | undefined): InventoryStats {
  const products = Math.max(0, num(raw?.total_products));
  const low = Math.max(0, num(raw?.low_stock_count));
  const out = Math.max(0, num(raw?.out_of_stock_count));
  const currency =
    typeof raw?.valuation_currency === 'string' && raw.valuation_currency
      ? raw.valuation_currency
      : undefined;
  return {
    products,
    low,
    out,
    value: raw?.valuation_incomplete === true ? null : num(raw?.total_value),
    currency,
    incomplete: raw?.stats_incomplete === true,
    // Low stock already counts the out-of-stock products that have a reorder
    // level, so the two counts overlap; the larger is the closest count of
    // products at or below their level the server reports.
    healthyShare:
      products > 0 ? Math.max(0, Math.min(1, (products - Math.max(low, out)) / products)) : 0,
  };
}

/* ── Payroll ────────────────────────────────────────────────────────────── */

export interface RawPayrollYear {
  readonly year?: unknown;
  readonly employees?: readonly unknown[] | null | undefined;
  readonly totals?: Readonly<Record<string, unknown>> | null | undefined;
}

export interface PayrollYear {
  readonly year: number;
  readonly gross: number;
  readonly net: number;
  readonly tax: number;
  readonly deductions: number;
  readonly employer: number;
  readonly employees: number;
  /** What the company spends per employee paid: gross plus employer contributions. */
  readonly costPerEmployee: number;
}

export function shapePayrollYear(
  raw: RawPayrollYear | null | undefined,
  year: number,
): PayrollYear {
  const totals = raw?.totals ?? {};
  const gross = num(totals['gross']);
  const employer = num(totals['employer_contributions']);
  const employees = raw?.employees?.length ?? 0;
  return {
    year: num(raw?.year) || year,
    gross,
    net: num(totals['net']),
    tax: num(totals['tax']),
    deductions: num(totals['deductions']),
    employer,
    employees,
    costPerEmployee: employees > 0 ? (gross + employer) / employees : 0,
  };
}

/* ── Library ────────────────────────────────────────────────────────────── */

export interface ReportLink {
  readonly id: string;
  readonly title: string;
  readonly description: string;
  readonly to: string;
  readonly permission: string;
  /** Further permissions the report's figures need (the sales figures ask for sales:view). */
  readonly needs?: readonly string[] | undefined;
  readonly backendModules: readonly string[];
  readonly category: PlatformCategory;
}

export const REPORT_LIBRARY: readonly ReportLink[] = [
  {
    id: 'sales',
    title: 'Sales report',
    description: 'Net sales by day, category, payment method, product and cashier.',
    to: erpModulePath('reports', 'sales'),
    permission: 'reports:view',
    needs: ['sales:view'],
    backendModules: ['reports'],
    category: 'Sales',
  },
  {
    id: 'transactions',
    title: 'Transactions',
    description: 'Ledger entries, debits and credits by account and period.',
    to: erpModulePath('reports', 'transactions'),
    permission: 'journalentry:view',
    backendModules: ['accounting'],
    category: 'Finance',
  },
  {
    id: 'pivot',
    title: 'Pivot builder',
    description: 'Group any record type by two fields and total a measure. Download as CSV.',
    to: erpModulePath('reports', 'pivot'),
    permission: 'reports:view',
    backendModules: ['reports'],
    category: 'Overview',
  },
  {
    id: 'schedules',
    title: 'Email schedules',
    description: 'Reports that go out by email at set times, to the people you choose.',
    to: erpModulePath('reports', 'schedules'),
    permission: 'reports:view',
    backendModules: ['reports'],
    category: 'Overview',
  },
  {
    id: 'audit',
    title: 'Audit log',
    description: 'Who changed what and when, with the before and after of every field.',
    to: erpModulePath('reports', 'audit-log'),
    permission: 'audit_logs:view',
    backendModules: ['reports'],
    category: 'Workspace',
  },
  {
    id: 'advisors',
    title: 'Advisors',
    description: 'Overdue invoices, stuck payroll, lapsing contracts, waiting approvals.',
    to: erpModulePath('dashboard', 'advisors'),
    permission: 'dashboard:view',
    backendModules: ['core_dashboard'],
    category: 'Overview',
  },
  {
    id: 'trial-balance',
    title: 'Trial balance',
    description: 'Debits and credits per account, checked to balance.',
    to: erpModulePath('finance', 'trial-balance'),
    permission: 'journalentry:view',
    backendModules: ['accounting'],
    category: 'Finance',
  },
  {
    id: 'low-stock',
    title: 'Low stock',
    description: 'What to reorder, with on-hand against each reorder level.',
    to: erpModulePath('inventory', 'low-stock'),
    permission: 'stocklevel:view',
    backendModules: ['inventory'],
    category: 'Operations',
  },
  {
    id: 'end-of-day',
    title: 'End of day',
    description: 'Each till’s takings, cash counted and differences.',
    to: erpModulePath('pos', 'end-of-day'),
    permission: 'end_of_day_reports:view',
    backendModules: ['pos'],
    category: 'Sales',
  },
  {
    id: 'payroll-runs',
    title: 'Payroll runs',
    description: 'Every pay period with its gross, tax and net totals.',
    to: erpModulePath('payroll', 'runs'),
    permission: 'payroll_runs:view',
    backendModules: ['payroll'],
    category: 'People',
  },
];

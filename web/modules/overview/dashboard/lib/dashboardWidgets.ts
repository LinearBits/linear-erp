import { erpModulePath } from '@erp/erpPaths';
import type { PlatformCategory } from '@linearbits/sdk';
import { num } from '@erp/kit/salesAnalytics';
import type { TrendPoint } from '@erp/kit/trendChart';
import type { DashboardPeriod } from './dashboardData';

/**
 * Figures for the dashboard widgets beyond the home functions: stock to
 * reorder (`getLowStockItems`), the sales report link, and the shortcuts.
 * What customers owe is shaped by `kit/insightsMetrics.ts`.
 */

type Row = Readonly<Record<string, unknown>>;

interface LowStockRow {
  readonly key: string;
  readonly productId: string;
  readonly name: string;
  readonly sku: string;
  readonly onHand: number;
  readonly threshold: number;
  /** on hand against the reorder level, 0–1 (0 = none left). */
  readonly fill: number;
}

export interface LowStockView {
  readonly count: number;
  readonly rows: readonly LowStockRow[];
}

export function shapeLowStock(
  raw: { readonly count?: unknown; readonly items?: readonly Row[] | null } | null | undefined,
): LowStockView {
  const rows = (raw?.items ?? []).map((item, i): LowStockRow => {
    const productId = typeof item['product_id'] === 'string' ? item['product_id'] : '';
    const variant = typeof item['variant_name'] === 'string' ? item['variant_name'].trim() : '';
    const base =
      typeof item['name'] === 'string' && item['name'].trim() ? item['name'].trim() : 'Product';
    const onHand = num(item['on_hand']);
    const threshold = num(item['threshold']);
    return {
      key: `${productId}-${typeof item['variant_id'] === 'string' ? item['variant_id'] : i}`,
      productId,
      name: variant ? `${base} · ${variant}` : base,
      sku: typeof item['sku'] === 'string' ? item['sku'] : '',
      onHand,
      threshold,
      fill: threshold > 0 ? Math.min(1, Math.max(0, onHand / threshold)) : onHand > 0 ? 1 : 0,
    };
  });
  return { count: Math.max(num(raw?.count), rows.length), rows };
}

/** A record opened on its own list screen (`?record=`). */
export function recordLink(moduleId: string, surface: string, id: string): string {
  return `${erpModulePath(moduleId, surface)}?record=${encodeURIComponent(id)}`;
}

/** The best day of a trend, or null when no day sold anything. */
export function peakPoint(trend: readonly TrendPoint[]): TrendPoint | null {
  let best: TrendPoint | null = null;
  for (const point of trend)
    if (point.value > 0 && (!best || point.value > best.value)) best = point;
  return best;
}

/**
 * The sales report link for a dashboard period: the report's own preset when
 * it has one, else the same days as a custom range.
 */
export function salesReportLink(
  period: DashboardPeriod,
  from: string,
  to: string,
  exact = false,
): string {
  const base = erpModulePath('reports', 'sales');
  if (exact && from && to) {
    return `${base}?${new URLSearchParams({ range: 'custom', from, to }).toString()}`;
  }
  if (period === 'today') return `${base}?range=today`;
  if (period === '7d') return `${base}?range=7d`;
  if (period === '30d') return base;
  if (!from || !to) return base;
  return `${base}?${new URLSearchParams({ range: 'custom', from, to }).toString()}`;
}

export interface DashboardShortcut {
  readonly id: string;
  readonly label: string;
  readonly hint: string;
  readonly to: string;
  readonly permission: string;
  readonly backendModules: readonly string[];
  /** Picks the tile's hue. */
  readonly category: PlatformCategory;
}

export const DASHBOARD_SHORTCUTS: readonly DashboardShortcut[] = [
  {
    id: 'till',
    label: 'Open the till',
    hint: 'Ring up a sale',
    to: erpModulePath('pos', 'sell'),
    permission: 'sale:create',
    backendModules: ['pos'],
    category: 'Sales',
  },
  {
    id: 'invoices',
    label: 'Invoices',
    hint: 'Bill a customer',
    to: erpModulePath('sales', 'invoices'),
    permission: 'invoices:view',
    backendModules: ['sales'],
    category: 'Sales',
  },
  {
    id: 'customers',
    label: 'Customers',
    hint: 'Who buys from you',
    to: erpModulePath('customers', 'directory'),
    permission: 'customers:view',
    backendModules: ['customers'],
    category: 'Customers',
  },
  {
    id: 'products',
    label: 'Products',
    hint: 'Prices and catalog',
    to: erpModulePath('catalog', 'products'),
    permission: 'product:view',
    backendModules: ['catalog'],
    category: 'Operations',
  },
  {
    id: 'stock',
    label: 'Stock levels',
    hint: 'On hand per warehouse',
    to: erpModulePath('inventory', 'stock'),
    permission: 'stocklevel:view',
    backendModules: ['inventory'],
    category: 'Operations',
  },
  {
    id: 'purchase-orders',
    label: 'Purchase orders',
    hint: 'Restock from suppliers',
    to: erpModulePath('purchasing', 'orders'),
    permission: 'purchaseorder:view',
    backendModules: ['purchasing'],
    category: 'Operations',
  },
  {
    id: 'reports',
    label: 'Reports',
    hint: 'Headline reports',
    to: erpModulePath('reports'),
    permission: 'reports:view',
    backendModules: ['reports'],
    category: 'Overview',
  },
  {
    id: 'advisors',
    label: 'Advisors',
    hint: 'What needs a look',
    to: erpModulePath('dashboard', 'advisors'),
    permission: 'dashboard:view',
    backendModules: ['core_dashboard'],
    category: 'Overview',
  },
];

import { callErpFunction } from '@erp-platform/api/client';
import { ErpApiError } from '@erp-platform/api/http';
import {
  COVER_PERIOD,
  type DashboardPeriod,
  type DashboardSources,
  type RawDashboardData,
  type RawDashboardSales,
  type RawKpiMetrics,
} from './dashboardData';
import type { RawFinanceMetrics } from '@erp/kit/insightsMetrics';

export interface DashboardLoad extends DashboardSources {
  /** A figure failed for a reason other than access (403) or a disabled module (404). */
  readonly partial: boolean;
}

const OPTIONAL_STATUS = new Set([403, 404]);

export interface DashboardLoadOptions {
  /** Whether the caller holds `sales:view`; when false, sales endpoints are skipped to avoid 403s. */
  readonly includeSales?: boolean;
}

/** The dashboard reads for `period`, side by side; refusals leave their figure out. */
export async function loadDashboard(
  period: DashboardPeriod,
  signal: AbortSignal,
  options: DashboardLoadOptions = {},
): Promise<DashboardLoad> {
  const { includeSales = true } = options;
  const payload = { period };
  const results = await Promise.allSettled([
    callErpFunction<RawDashboardData>('getDashboardData', payload, signal),
    includeSales
      ? callErpFunction<RawDashboardSales>('getDashboardSales', payload, signal)
      : Promise.resolve(null),
    includeSales
      ? callErpFunction<RawKpiMetrics>('getKPIMetrics', payload, signal)
      : Promise.resolve(null),
  ]);
  const failures = results.flatMap((r) => (r.status === 'rejected' ? [r.reason as unknown] : []));
  const hard = failures.filter(
    (err) => !(err instanceof ErpApiError && OPTIONAL_STATUS.has(err.status)),
  );
  const [data, sales, kpi] = results;
  if (
    hard.length &&
    data.status === 'rejected' &&
    (!includeSales || (sales.status === 'rejected' && kpi.status === 'rejected'))
  )
    throw hard[0];
  return {
    data: data.status === 'fulfilled' ? (data.value ?? {}) : null,
    sales: includeSales && sales.status === 'fulfilled' ? (sales.value ?? {}) : null,
    kpi: includeSales && kpi.status === 'fulfilled' ? (kpi.value ?? {}) : null,
    partial: hard.length > 0,
  };
}

/**
 * Daily sales over the longer period that also covers the one before the
 * dashboard's, for the sales-count and average-sale compare; null for "today".
 */
export async function loadCompareSales(
  period: DashboardPeriod,
  signal: AbortSignal,
): Promise<RawDashboardSales | null> {
  const cover = COVER_PERIOD[period];
  if (!cover) return null;
  return callErpFunction<RawDashboardSales>('getDashboardSales', { period: cover }, signal);
}

/** What customers owe: `getFinanceMetrics` (needs report:view and the accounting module). */
export function loadReceivables(signal: AbortSignal): Promise<RawFinanceMetrics> {
  return callErpFunction<RawFinanceMetrics>('getFinanceMetrics', {}, signal);
}

/** Products at or below their reorder level, one row per product. */
export function loadLowStock(
  signal: AbortSignal,
  limit = 6,
): Promise<{ count?: unknown; items?: readonly Record<string, unknown>[] | null }> {
  return callErpFunction('getLowStockItems', { limit, by_product: true }, signal);
}

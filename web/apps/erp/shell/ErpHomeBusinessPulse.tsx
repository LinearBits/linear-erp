import { useMemo } from 'react';
import {
  ActivityIcon,
  BoxesIcon,
  HandCoinsIcon,
  PackageSearchIcon,
  ShoppingCartIcon,
  TrendingUpIcon,
  UsersIcon,
} from 'lucide-react';
import { areBackendCodesEnabled, hueForCategory, type ModuleHue } from '@linearbits/sdk';
import { erpModulePath } from '@erp/erpPaths';
import { formatCount, formatMoney } from '@erp/kit/format';
import { shapeReceivables, type RawFinanceMetrics } from '@erp/kit/insightsMetrics';
import { num } from '@erp/kit/salesAnalytics';
import { callErpFunction } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpBootstrap, useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import type { ErpModuleMenu } from '@erp/kit/moduleMenu';
import { ErpHomePulse, ErpHomePulseCard } from './ErpHomePulse';

interface RawDashboardMetrics {
  readonly total_customers?: unknown;
  readonly pending_orders?: unknown;
  readonly low_stock_count?: unknown;
  readonly revenue?: unknown;
  readonly total_sales?: unknown;
}

interface RawHomeDashboardData {
  readonly availability?: {
    readonly customers?: boolean;
    readonly open_orders?: boolean;
    readonly low_stock?: boolean;
  };
  readonly metrics?: RawDashboardMetrics | null;
}

interface RawHomeKpiMetrics {
  readonly revenue?: unknown;
  readonly orders_count?: unknown;
  readonly average_order?: unknown;
}

export interface BusinessPulseSnapshot {
  readonly dashboard: RawHomeDashboardData | null;
  readonly kpi: RawHomeKpiMetrics | null;
  readonly receivables: RawFinanceMetrics | null;
}

function moduleLandingHref(
  accessibleModules: readonly ErpModuleMenu[],
  moduleId: string,
  preferredSubpath?: string,
  fallbackHref?: string,
): string | null {
  const mod = accessibleModules.find((candidate) => candidate.id === moduleId);
  if (!mod) return fallbackHref ?? null;
  if (preferredSubpath) {
    const hasPage =
      mod.pages?.some((p) => p.path === preferredSubpath) ||
      mod.entities?.some((e) => e.id === preferredSubpath);
    if (hasPage) return erpModulePath(mod.id, preferredSubpath);
  }
  return erpModulePath(mod.id);
}

/**
 * Live ERP module summary shown at the top of ERP Home when a company workspace
 * is active, pulling only ERP metrics the viewer's modules and permissions expose.
 */
export default function ErpHomeBusinessPulse({
  accessibleModules,
}: {
  readonly accessibleModules: readonly ErpModuleMenu[];
}) {
  const bootstrap = useErpBootstrap();
  const can = useErpCan();
  const currency = useErpCurrency() ?? 'USD';
  const enabledModules = bootstrap.data?.enabledModules;

  const canQueryDashboard =
    accessibleModules.some((m) =>
      ['dashboard', 'sales', 'orders', 'inventory', 'customers'].includes(m.id),
    ) && can('reports:view');
  const canQuerySales = canQueryDashboard && can('sales:view');
  const canQueryFinance =
    (!enabledModules || areBackendCodesEnabled(['accounting'], enabledModules)) &&
    can('reports:view') &&
    accessibleModules.some((m) => m.id === 'finance' || m.id === 'sales');

  const resource = useErpResource<BusinessPulseSnapshot>(
    canQueryDashboard || canQueryFinance
      ? `erp:home-pulse:${canQueryDashboard ? 1 : 0}:${canQuerySales ? 1 : 0}:${canQueryFinance ? 1 : 0}`
      : null,
    async (signal) => {
      const [dashboardRes, kpiRes, financeRes] = await Promise.allSettled([
        canQueryDashboard
          ? callErpFunction<RawHomeDashboardData>('getDashboardData', { period: '30d' }, signal)
          : Promise.resolve(null),
        canQuerySales
          ? callErpFunction<RawHomeKpiMetrics>('getKPIMetrics', { period: '30d' }, signal)
          : Promise.resolve(null),
        canQueryFinance
          ? callErpFunction<RawFinanceMetrics>('getFinanceMetrics', {}, signal)
          : Promise.resolve(null),
      ]);
      return {
        dashboard: dashboardRes.status === 'fulfilled' ? dashboardRes.value : null,
        kpi: kpiRes.status === 'fulfilled' ? kpiRes.value : null,
        receivables: financeRes.status === 'fulfilled' ? financeRes.value : null,
      };
    },
  );

  const cards = useMemo(() => {
    const dashboardHref =
      moduleLandingHref(accessibleModules, 'dashboard') ?? erpModulePath('reports');
    const salesHref = moduleLandingHref(accessibleModules, 'sales', undefined, dashboardHref)!;
    const ordersHref = moduleLandingHref(accessibleModules, 'sales', 'orders', salesHref)!;
    const inventoryHref = moduleLandingHref(
      accessibleModules,
      'inventory',
      undefined,
      dashboardHref,
    )!;
    const financeHref =
      moduleLandingHref(accessibleModules, 'finance') ??
      moduleLandingHref(accessibleModules, 'sales', 'invoices', dashboardHref)!;
    const customersHref = moduleLandingHref(
      accessibleModules,
      'customers',
      undefined,
      dashboardHref,
    )!;

    const dash = resource.data?.dashboard ?? null;
    const metrics = dash?.metrics ?? null;
    const availability = dash?.availability;
    const kpi = resource.data?.kpi ?? null;
    const receivables = resource.data?.receivables
      ? shapeReceivables(resource.data.receivables)
      : null;
    const settled = !resource.loading && resource.data !== undefined;

    const list: Array<{
      readonly key: string;
      readonly icon: typeof TrendingUpIcon;
      readonly href: string;
      readonly label: string;
      readonly value: string;
      readonly hint?: string | undefined;
      readonly hue: ModuleHue;
    }> = [];

    if (canQueryDashboard && (!settled || kpi !== null || metrics?.revenue !== undefined)) {
      const revenue = num(kpi?.revenue ?? metrics?.revenue);
      const ordersCount = num(kpi?.orders_count);
      const avgOrder = num(kpi?.average_order);
      list.push({
        key: 'revenue',
        icon: TrendingUpIcon,
        href: salesHref,
        label: '30-day revenue',
        value: kpi || metrics?.revenue !== undefined ? formatMoney(revenue, currency) : '—',
        hint:
          kpi && ordersCount > 0
            ? `${formatCount(ordersCount)} ${ordersCount === 1 ? 'order' : 'orders'} · Avg ${formatMoney(avgOrder, currency)}`
            : 'Sales & order intake',
        hue: hueForCategory('Sales'),
      });
    }

    if (
      canQueryDashboard &&
      availability?.open_orders !== false &&
      (!settled || metrics?.pending_orders !== undefined)
    ) {
      const pending = num(metrics?.pending_orders);
      list.push({
        key: 'open-orders',
        icon: ShoppingCartIcon,
        href: ordersHref,
        label: 'Open orders',
        value: metrics ? formatCount(pending) : '—',
        hint: pending > 0 ? 'Pending fulfillment' : 'Fulfillment queue clear',
        hue: hueForCategory('Operations'),
      });
    }

    if (
      canQueryDashboard &&
      availability?.low_stock !== false &&
      (!settled || metrics?.low_stock_count !== undefined)
    ) {
      const lowStock = num(metrics?.low_stock_count);
      list.push({
        key: 'low-stock',
        icon: lowStock > 0 ? PackageSearchIcon : BoxesIcon,
        href: inventoryHref,
        label: 'Low stock items',
        value: metrics ? formatCount(lowStock) : '—',
        hint: lowStock > 0 ? 'At or below reorder level' : 'None at their reorder level',
        hue: hueForCategory('Operations'),
      });
    }

    if (canQueryFinance && (!settled || receivables !== null)) {
      const moneyCurrency = receivables?.currency ?? currency;
      list.push({
        key: 'receivables',
        icon: HandCoinsIcon,
        href: financeHref,
        label: 'Receivables',
        value: receivables ? formatMoney(receivables.unpaid, moneyCurrency) : '—',
        hint: receivables
          ? receivables.overdue > 0
            ? `${formatMoney(receivables.overdue, moneyCurrency)} overdue`
            : `${Math.round(receivables.collectionRate)}% collected`
          : 'Invoices & collections',
        hue: hueForCategory('Finance'),
      });
    } else if (
      canQueryDashboard &&
      availability?.customers !== false &&
      (!settled || metrics?.total_customers !== undefined)
    ) {
      const customers = num(metrics?.total_customers);
      list.push({
        key: 'customers',
        icon: UsersIcon,
        href: customersHref,
        label: 'Customers',
        value: metrics ? formatCount(customers) : '—',
        hint: 'Active directory accounts',
        hue: hueForCategory('Customers'),
      });
    }

    return list;
  }, [
    accessibleModules,
    canQueryDashboard,
    canQueryFinance,
    currency,
    resource.data,
    resource.loading,
  ]);

  if ((!canQueryDashboard && !canQueryFinance) || cards.length === 0) {
    return null;
  }

  const headerHref =
    moduleLandingHref(accessibleModules, 'dashboard') ??
    moduleLandingHref(accessibleModules, 'reports') ??
    cards[0]!.href;

  return (
    <ErpHomePulse
      id="erp-home-business-pulse-heading"
      title="Business pulse"
      category="Overview"
      icon={ActivityIcon}
      href={headerHref}
      action="Open Dashboard"
    >
      {cards.map((card) => (
        <ErpHomePulseCard
          key={card.key}
          icon={card.icon}
          href={card.href}
          label={card.label}
          value={card.value}
          hint={card.hint}
          hue={card.hue}
        />
      ))}
    </ErpHomePulse>
  );
}

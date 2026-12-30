import { useState } from 'react';
import { Link } from 'react-router-dom';
import { PackageSearchIcon, ReceiptTextIcon, WalletIcon } from 'lucide-react';
import { Chip, chromeText, cn, EmptyState, focusRing } from '@linearbits/sdk/ui';
import { hueForName } from '@linearbits/sdk';
import { erpModulePath } from '@erp/erpPaths';
import { humanize } from '@erp/kit/entity';
import { ErpStack } from '@erp/components/PageKit';
import { Segments } from '@erp/components/Segments';
import { Timestamp } from '@erp/components/Timestamp';
import { BreakdownList } from '@erp/components/charts/StatParts';
import { shareOfMax } from '@erp/kit/salesAnalytics';
import { formatMoney, formatPercent, formatQuantity } from '@erp/kit/format';
import { useErpCan } from '@erp/hooks/useErpSession';
import type { DashboardView, RecentSale } from '../lib/dashboardData';
import { recordLink } from '../lib/dashboardWidgets';
import { useModuleOn } from '../hooks/useModuleOn';
import type { SalesWidgetProps } from './SalesWidgets';
import { RankedLinkList, WidgetFrame } from '@erp/components/customWidgets/WidgetFrame';
import { WIDGET_ICONS } from './widgetIcons';

const SALE_TONE: Readonly<Record<string, 'good' | 'warn' | 'bad' | 'muted'>> = {
  completed: 'good',
  partially_refunded: 'warn',
  refunded: 'warn',
  pending: 'muted',
  voided: 'bad',
  cancelled: 'bad',
};

export function BestSellersWidget({ ctx, span }: SalesWidgetProps) {
  const { view, currency } = ctx;
  const can = useErpCan();
  const on = useModuleOn();
  const catalog = on(['catalog']) && can('product:view');
  const [rank, setRank] = useState<'revenue' | 'quantity'>('revenue');
  const products =
    rank === 'quantity'
      ? [...view.topProducts].sort((a, b) => b.quantity - a.quantity)
      : view.topProducts;
  const values = products.map((p) => p[rank]);
  return (
    <WidgetFrame
      icon={WIDGET_ICONS['best-sellers']}
      title="Best sellers"
      span={span}
      meta={rank === 'quantity' ? 'Units among top earners' : 'By net revenue'}
      more={catalog ? { label: 'Products', to: erpModulePath('catalog', 'products') } : undefined}
    >
      {products.length > 0 ? (
        <ErpStack tight>
          {products.length > 1 && (
            <Segments<'revenue' | 'quantity'>
              label="Rank best sellers"
              value={rank}
              onChange={setRank}
              options={[
                { value: 'revenue', label: 'Revenue' },
                { value: 'quantity', label: 'Units sold' },
              ]}
            />
          )}
          <RankedLinkList
            label="Best-selling products"
            rows={products.map((p, i) => ({
              key: p.id || `${p.name}-${i}`,
              name: p.name,
              detail: `${rank === 'quantity' ? formatMoney(p.revenue, currency) : `${formatQuantity(p.quantity)} sold`}${p.sku ? ` · ${p.sku}` : ''}`,
              value:
                rank === 'quantity' ? formatQuantity(p.quantity) : formatMoney(p.revenue, currency),
              share: shareOfMax(p[rank], values),
              to: catalog && p.id ? recordLink('catalog', 'products', p.id) : undefined,
            }))}
          />
        </ErpStack>
      ) : (
        <EmptyState
          icon={<PackageSearchIcon />}
          title="No products sold"
          hint="Products sold in this period are ranked here."
        />
      )}
    </WidgetFrame>
  );
}

/** `part` as a whole-number share of `total` ("42%"). */
const shareOf = (part: number, total: number) => formatPercent((part / total) * 100, 0);

/** The payment mix as one stacked bar, each method in its own hue. */
function PaymentMix({
  tenders,
  total,
}: {
  readonly tenders: DashboardView['tenders'];
  readonly total: number;
}) {
  const parts = tenders.filter((t) => t.net > 0);
  return (
    <div className="flex flex-col gap-1.5">
      <div aria-hidden="true" className="flex h-2.5 w-full overflow-hidden rounded-full bg-panel2">
        {parts.map((t) => (
          <span
            key={t.method}
            data-erp-hue={hueForName(t.method)}
            className="h-full bg-[var(--eh)] first:rounded-s-full last:rounded-e-full"
            style={{ width: `${(t.net / total) * 100}%` }}
          />
        ))}
      </div>
      <ul
        aria-label="Payment mix"
        className={cn(chromeText.xs, 'flex flex-wrap gap-x-2.5 gap-y-0.5 text-ink3')}
      >
        {parts.map((t) => (
          <li key={t.method} className="inline-flex items-center gap-1">
            <span
              aria-hidden="true"
              data-erp-hue={hueForName(t.method)}
              className="size-2 rounded-full bg-[var(--eh)]"
            />
            {t.label}
            <span className="font-medium text-ink2 tabular-nums">{shareOf(t.net, total)}</span>
          </li>
        ))}
      </ul>
    </div>
  );
}

export function TendersWidget({ ctx, span }: SalesWidgetProps) {
  const { view, currency, reportLink } = ctx;
  const values = view.tenders.map((t) => t.net);
  const total = values.reduce((sum, n) => sum + Math.max(0, n), 0);
  return (
    <WidgetFrame
      icon={WIDGET_ICONS.tenders}
      title="Payment methods"
      span={span}
      meta="Net of refunds"
      more={reportLink ? { label: 'Breakdown', to: reportLink } : undefined}
    >
      {view.tenders.length > 0 ? (
        <ErpStack tight>
          {total > 0 && <PaymentMix tenders={view.tenders} total={total} />}
          <BreakdownList
            label="Takings by payment method"
            tone="good"
            rows={view.tenders.map((t) => ({
              key: t.method,
              name: t.label,
              detail: total > 0 && t.net > 0 ? `${shareOf(t.net, total)} of takings` : undefined,
              value: formatMoney(t.net, currency),
              share: shareOfMax(t.net, values),
            }))}
          />
        </ErpStack>
      ) : (
        <EmptyState
          icon={<WalletIcon />}
          title="No payments taken"
          hint="Cash, card and other tenders taken in this period appear here."
        />
      )}
    </WidgetFrame>
  );
}

const SALE_ROW = 'flex min-w-0 items-center gap-2 rounded-[calc(var(--radius)-2px)] px-1.5 py-1.5';

function RecentSaleRow({
  sale,
  currency,
  linked,
}: {
  readonly sale: RecentSale;
  readonly currency: string | undefined;
  readonly linked: boolean;
}) {
  const body = (
    <>
      <span className="min-w-0 flex-1">
        <span className={cn(chromeText.sm, 'block truncate font-medium text-ink')}>
          {sale.number} · {sale.customer}
        </span>
        <span className={cn(chromeText.xs, 'block truncate text-ink3')}>
          <Timestamp value={sale.at} />
        </span>
      </span>
      {sale.status && (
        <Chip tone={SALE_TONE[sale.status] ?? 'muted'} className="shrink-0">
          {humanize(sale.status)}
        </Chip>
      )}
      <span className={cn(chromeText.sm, 'erp-num shrink-0 font-medium text-ink')}>
        {formatMoney(sale.total, sale.currency ?? currency)}
      </span>
    </>
  );
  return linked && sale.id ? (
    <Link
      to={recordLink('pos', 'sales', sale.id)}
      className={cn(SALE_ROW, focusRing, 'hover:bg-[var(--eh-soft)]')}
    >
      {body}
    </Link>
  ) : (
    <div className={SALE_ROW}>{body}</div>
  );
}

export function LatestSalesWidget({ ctx, span }: SalesWidgetProps) {
  const { view, currency, posSalesLink } = ctx;
  const [status, setStatus] = useState('');
  const statuses = [...new Set(view.recentSales.map((sale) => sale.status).filter(Boolean))];
  const selected = statuses.includes(status) ? status : '';
  const visible = view.recentSales.filter((sale) => !selected || sale.status === selected);
  return (
    <WidgetFrame
      icon={WIDGET_ICONS['latest-sales']}
      title="Latest sales"
      span={span}
      more={posSalesLink ? { label: 'All sales', to: posSalesLink } : undefined}
    >
      {view.recentSales.length === 0 ? (
        <EmptyState
          icon={<ReceiptTextIcon />}
          title="No sales to show"
          hint="The latest sales you can view appear here."
        />
      ) : (
        <ErpStack tight>
          {statuses.length > 1 && (
            <Segments<string>
              label="Latest sale status"
              value={selected}
              onChange={setStatus}
              options={[
                { value: '', label: 'All' },
                ...statuses.map((value) => ({ value, label: humanize(value) })),
              ]}
            />
          )}
          <ul className="flex flex-col gap-0.5">
            {visible.map((sale) => (
              <li key={sale.id || sale.number}>
                <RecentSaleRow sale={sale} currency={currency} linked={Boolean(posSalesLink)} />
              </li>
            ))}
          </ul>
        </ErpStack>
      )}
    </WidgetFrame>
  );
}

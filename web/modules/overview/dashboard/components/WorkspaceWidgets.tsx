import { useMemo } from 'react';
import { Link } from 'react-router-dom';
import {
  ArrowUpRightIcon,
  BarChart3Icon,
  BellRingIcon,
  BoxesIcon,
  PackageIcon,
  ReceiptTextIcon,
  ShieldCheckIcon,
  ShoppingCartIcon,
  StoreIcon,
  UsersIcon,
  type LucideIcon,
} from 'lucide-react';
import { Chip, chromeText, cn, focusRing, Meter } from '@linearbits/sdk/ui';
import { hueForCategory } from '@linearbits/sdk';
import { erpModulePath } from '@erp/erpPaths';
import { ErpStack } from '@erp/components/PageKit';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { shapeReceivables } from '@erp/kit/insightsMetrics';
import { countOf, formatCount, formatMoney, formatPercent, formatQuantity } from '@erp/kit/format';
import { loadLowStock, loadReceivables } from '../lib/data';
import { countBySeverity } from '../lib/advisors';
import type { WidgetSpan } from '../lib/dashboardLayout';
import { DASHBOARD_SHORTCUTS, recordLink, shapeLowStock } from '../lib/dashboardWidgets';
import type { AdvisorsState } from '../hooks/useAdvisors';
import { useModuleOn } from '../hooks/useModuleOn';
import { AdvisorRows } from './AdvisorCards';
import { WidgetFrame } from '@erp/components/customWidgets/WidgetFrame';
import { WidgetError, WidgetSkeleton } from '@erp/components/customWidgets/WidgetStates';
import { WIDGET_ICONS } from './widgetIcons';

const ATTENTION_ROWS = 5;

export function AttentionWidget({
  advisors,
  span,
}: {
  readonly advisors: AdvisorsState;
  readonly span: WidgetSpan;
}) {
  if (!advisors.pending && advisors.checks.length === 0) return null;
  const run = advisors.data;
  const counts = countBySeverity(run?.findings ?? []);
  return (
    <WidgetFrame
      icon={WIDGET_ICONS.attention}
      title="Needs attention"
      hue={counts.critical > 0 ? 'rose' : counts.warning > 0 ? 'amber' : 'teal'}
      span={span}
      more={{ label: 'All advisors', to: erpModulePath('dashboard', 'advisors') }}
    >
      {run ? (
        run.findings.length === 0 && run.failed.length === 0 && run.ran > 0 ? (
          <p className={cn(chromeText.sm, 'flex items-center gap-2 font-medium text-good')}>
            <ShieldCheckIcon aria-hidden="true" className="size-4" />
            All clear · {countOf(run.ran, 'check')} passed
          </p>
        ) : (
          <div className="flex flex-col gap-2">
            {run.ran === 0 && <p role="status">No checks ran. Open Advisors for details.</p>}
            {run.failed.length > 0 && (
              <p role="status" className={cn(chromeText.sm, 'text-warn')}>
                {countOf(run.failed.length, 'check')} could not run. Open Advisors for details.
              </p>
            )}
            <div className="flex flex-wrap gap-1.5">
              {counts.critical > 0 && (
                <Chip tone="bad">{`${formatCount(counts.critical)} critical`}</Chip>
              )}
              {counts.warning > 0 && <Chip tone="warn">{countOf(counts.warning, 'warning')}</Chip>}
              {counts.info > 0 && <Chip tone="accent">{countOf(counts.info, 'suggestion')}</Chip>}
            </div>
            <AdvisorRows findings={run.findings.slice(0, ATTENTION_ROWS)} />
          </div>
        )
      ) : advisors.error ? (
        <WidgetError message={advisors.error} onRetry={advisors.reload} />
      ) : (
        <WidgetSkeleton />
      )}
    </WidgetFrame>
  );
}

export function LowStockWidget({ span }: { readonly span: WidgetSpan }) {
  const resource = useErpResource('dashboard:widget:low-stock', (signal) => loadLowStock(signal));
  const view = useMemo(
    () => (resource.data ? shapeLowStock(resource.data) : null),
    [resource.data],
  );
  return (
    <WidgetFrame
      icon={WIDGET_ICONS['low-stock']}
      title="Stock to reorder"
      hue="sky"
      span={span}
      meta={
        view && view.count > 0
          ? `${countOf(view.count, 'product')} · On hand / reorder level`
          : undefined
      }
      more={{ label: 'Low stock', to: erpModulePath('inventory', 'low-stock') }}
    >
      {view ? (
        view.rows.length === 0 ? (
          <p className={cn(chromeText.sm, 'text-ink3')}>Nothing to reorder</p>
        ) : (
          <ul className="flex flex-col gap-1">
            {view.rows.map((row) => {
              const tone = row.onHand <= 0 ? 'bad' : 'warn';
              const body = (
                <>
                  <span className="flex min-w-0 items-baseline gap-2">
                    <span className={cn(chromeText.sm, 'min-w-0 flex-1 wrap-anywhere text-ink')}>
                      <bdi>{row.name}</bdi>
                    </span>
                    <span
                      dir="ltr"
                      className={cn(
                        chromeText.xs,
                        'erp-num shrink-0 font-medium',
                        tone === 'bad' ? 'text-bad' : 'text-warn',
                      )}
                    >
                      {formatQuantity(row.onHand)} / {formatQuantity(row.threshold)}
                    </span>
                  </span>
                  <Meter
                    value={row.fill}
                    max={1}
                    tone={tone}
                    height={4}
                    label={`${row.name}: ${formatQuantity(row.onHand)} on hand, reorder at ${formatQuantity(row.threshold)}`}
                  />
                </>
              );
              return (
                <li key={row.key}>
                  {row.productId ? (
                    <Link
                      to={recordLink('catalog', 'products', row.productId)}
                      className={cn(
                        focusRing,
                        'flex flex-col gap-1 rounded-[calc(var(--radius)-2px)] px-1.5 py-1 hover:bg-[var(--eh-soft)]',
                      )}
                    >
                      {body}
                    </Link>
                  ) : (
                    <div className="flex flex-col gap-1 px-1.5 py-1">{body}</div>
                  )}
                </li>
              );
            })}
          </ul>
        )
      ) : resource.error ? (
        <WidgetError message={resource.error} onRetry={resource.reload} />
      ) : (
        <WidgetSkeleton />
      )}
    </WidgetFrame>
  );
}

function OwedFigure({
  label,
  value,
  note,
  bad = false,
}: {
  readonly label: string;
  readonly value: string;
  readonly note: string;
  readonly bad?: boolean;
}) {
  return (
    <div className="flex min-w-0 flex-col gap-0.5">
      <dt className={cn(chromeText.xs, 'text-ink3')}>{label}</dt>
      <dd
        className={cn(
          'm-0 text-[length:var(--fs-lg)] font-semibold tabular-nums [overflow-wrap:anywhere]',
          bad ? 'text-bad' : 'text-ink',
        )}
      >
        {value}
      </dd>
      <dd className={cn(chromeText.xs, 'm-0 text-ink3')}>{note}</dd>
    </div>
  );
}

export function ReceivablesWidget({
  currency,
  span,
}: {
  readonly currency: string | undefined;
  readonly span: WidgetSpan;
}) {
  const resource = useErpResource('dashboard:widget:receivables', loadReceivables);
  const view = useMemo(
    () => (resource.data ? shapeReceivables(resource.data) : null),
    [resource.data],
  );
  const money = (value: number) => formatMoney(value, view?.currency ?? currency);
  return (
    <WidgetFrame
      icon={WIDGET_ICONS.receivables}
      title="Money owed to you"
      hue="emerald"
      span={span}
      more={{ label: 'Invoices', to: `${erpModulePath('sales', 'invoices')}?sort=due_at` }}
    >
      {view ? (
        <ErpStack tight>
          <dl className="m-0 grid grid-cols-2 gap-[var(--erp-gap,0.5rem)]">
            <OwedFigure
              label="Unpaid"
              value={money(view.unpaid)}
              note={countOf(view.unpaidCount, 'invoice')}
            />
            <OwedFigure
              label="Overdue"
              value={money(view.overdue)}
              note={`${formatCount(view.overdueCount)} past due`}
              bad={view.overdue > 0}
            />
          </dl>
          <div className="flex flex-col gap-1">
            <span className={cn(chromeText.xs, 'flex justify-between text-ink3')}>
              <span>Collection rate</span>
              <span className="erp-num font-medium text-ink">
                {formatPercent(view.collectionRate, 0)}
              </span>
            </span>
            <Meter
              value={view.collectionRate}
              max={100}
              tone={view.collectionRate >= 80 ? 'good' : view.collectionRate >= 50 ? 'warn' : 'bad'}
              height={6}
              label={`${formatPercent(view.collectionRate, 0)} collected`}
            />
          </div>
          <p className={cn(chromeText.xs, 'text-ink3')}>
            {money(Math.max(0, view.invoiced - view.unpaid))} collected of {money(view.invoiced)}{' '}
            invoiced.
          </p>
        </ErpStack>
      ) : resource.error ? (
        <WidgetError message={resource.error} onRetry={resource.reload} />
      ) : (
        <WidgetSkeleton rows={3} />
      )}
    </WidgetFrame>
  );
}

const SHORTCUT_ICONS: Readonly<Record<string, LucideIcon>> = {
  till: StoreIcon,
  invoices: ReceiptTextIcon,
  customers: UsersIcon,
  products: PackageIcon,
  stock: BoxesIcon,
  'purchase-orders': ShoppingCartIcon,
  reports: BarChart3Icon,
  advisors: BellRingIcon,
};

export function ShortcutsWidget({ span }: { readonly span: WidgetSpan }) {
  const can = useErpCan();
  const on = useModuleOn();
  const shortcuts = DASHBOARD_SHORTCUTS.filter((s) => on(s.backendModules) && can(s.permission));
  if (shortcuts.length === 0) return null;
  return (
    <WidgetFrame icon={WIDGET_ICONS.shortcuts} title="Shortcuts" hue="violet" span={span}>
      <ul className="grid grid-cols-2 gap-1.5 @min-[38rem]/widget:grid-cols-4">
        {shortcuts.map((shortcut) => {
          const Icon = SHORTCUT_ICONS[shortcut.id] ?? ArrowUpRightIcon;
          return (
            <li key={shortcut.id} data-erp-hue={hueForCategory(shortcut.category)}>
              <Link
                to={shortcut.to}
                title={shortcut.hint}
                className={cn(
                  focusRing,
                  chromeText.sm,
                  'flex h-full min-h-9 items-center gap-2 rounded-[var(--radius)] bg-surface-200/60 px-2 py-1.5 font-medium text-ink transition-colors hover:bg-[var(--eh-soft-2)] motion-reduce:transition-none pointer-coarse:min-h-11',
                )}
              >
                <Icon aria-hidden="true" className="size-4 shrink-0 text-[var(--eh-ink)]" />
                <span className="min-w-0 wrap-anywhere">
                  {shortcut.label}
                  <span
                    className={cn(
                      chromeText.xs,
                      'block font-normal text-ink3 @max-[48rem]/widget:sr-only',
                    )}
                  >
                    {shortcut.hint}
                  </span>
                </span>
              </Link>
            </li>
          );
        })}
      </ul>
    </WidgetFrame>
  );
}

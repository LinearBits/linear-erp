import type { ReactNode } from 'react';
import { announce } from '@linearbits/sdk/ui';
import { useErpCan } from '@erp/hooks/useErpSession';
import { ErpEmpty } from '@erp/components/PageKit';
import type { PeriodCompare } from '../lib/dashboardData';
import {
  DEFAULT_DASHBOARD_LAYOUT,
  placeWidget,
  resizeWidget,
  toggleWidget,
  visibleWidgets,
  widgetMeta,
  widgetSpan,
  type DashboardLayout,
  type DashboardWidgetId,
  type DashboardWidgetMeta,
  type WidgetSpan,
} from '../lib/dashboardLayout';
import { widgetBlock } from '../lib/widgetAccess';
import type { AdvisorsState } from '../hooks/useAdvisors';
import { useModuleOn } from '../hooks/useModuleOn';
import { ArrangeCell } from './ArrangeCell';
import { announceMove } from './ArrangeControls';
import {
  KpiWidget,
  NoSalesYet,
  RevenueWidget,
  SalesCountWidget,
  type CompareRead,
  type SalesContext,
} from './SalesWidgets';
import { BestSellersWidget, LatestSalesWidget, TendersWidget } from './SalesListWidgets';
import { WidgetBoardGrid, WidgetBoundary } from '@erp/components/customWidgets/WidgetFrame';
import { WIDGET_ICONS } from './widgetIcons';
import {
  AttentionWidget,
  LowStockWidget,
  ReceivablesWidget,
  ShortcutsWidget,
} from './WorkspaceWidgets';

/** Widgets drawn from the sales functions; a workspace without sales shows "No sales yet" instead. */
const SALES_WIDGETS = new Set<DashboardWidgetId>([
  'revenue',
  'sales-count',
  'best-sellers',
  'tenders',
  'latest-sales',
]);

/** The viewer's widgets in their order, each drawn or (while arranging) wrapped in its arrange bar. */
export function WidgetBoard({
  ctx,
  compare,
  compareRead,
  advisors,
  layout,
  updateLayout,
  arranging,
}: {
  readonly ctx: SalesContext;
  readonly compare: PeriodCompare | null;
  readonly compareRead: CompareRead;
  readonly advisors: AdvisorsState;
  readonly layout: DashboardLayout;
  readonly updateLayout: (change: (layout: DashboardLayout) => DashboardLayout) => void;
  readonly arranging: boolean;
}) {
  const can = useErpCan();
  const on = useModuleOn();
  const { view, currency } = ctx;
  const shown = visibleWidgets(layout);
  const firstChart = shown.find(
    (id) => (id === 'revenue' && view.salesVisible) || (id === 'sales-count' && view.trendVisible),
  );
  const allowed = (id: DashboardWidgetId) =>
    widgetBlock(id, { can, on, hasChecks: advisors.checks.length > 0 }) === null;

  const render = (id: DashboardWidgetId, span: WidgetSpan): ReactNode => {
    if (view.neverSold && SALES_WIDGETS.has(id)) return null;
    switch (id) {
      case 'kpis':
        return <KpiWidget ctx={ctx} compare={compare} compareRead={compareRead} />;
      case 'revenue':
        return view.salesVisible ? (
          <RevenueWidget ctx={ctx} span={span} offerLonger={firstChart === id} />
        ) : null;
      case 'sales-count':
        return view.trendVisible ? (
          <SalesCountWidget ctx={ctx} span={span} offerLonger={firstChart === id} />
        ) : null;
      case 'best-sellers':
        return view.salesBreakdownVisible ? <BestSellersWidget ctx={ctx} span={span} /> : null;
      case 'tenders':
        return view.salesBreakdownVisible ? <TendersWidget ctx={ctx} span={span} /> : null;
      case 'latest-sales':
        return view.recentSalesVisible ? <LatestSalesWidget ctx={ctx} span={span} /> : null;
      case 'attention':
        return advisors.pending || allowed(id) ? (
          <AttentionWidget advisors={advisors} span={span} />
        ) : null;
      case 'low-stock':
        return allowed(id) ? <LowStockWidget span={span} /> : null;
      case 'receivables':
        return allowed(id) ? <ReceivablesWidget currency={currency} span={span} /> : null;
      case 'shortcuts':
        return allowed(id) ? <ShortcutsWidget span={span} /> : null;
    }
  };

  const widgets = shown.map((id) => {
    const span = widgetSpan(layout, id);
    const { title, group } = widgetMeta(id);
    const content = render(id, span);
    const widget = content && (
      <WidgetBoundary key={id} title={title} span={span} resetKeys={[view]}>
        {content}
      </WidgetBoundary>
    );
    return { id, span, title, group, widget };
  });
  const showWelcome = view.neverSold && shown.some((id) => SALES_WIDGETS.has(id));
  if (!arranging && !showWelcome && widgets.every(({ widget }) => !widget)) {
    return (
      <ErpEmpty
        title="No configured widgets are available"
        hint="Use Customize to choose other widgets for this workspace."
      />
    );
  }

  const standardOrder = layout.order.every((id, i) => id === DEFAULT_DASHBOARD_LAYOUT.order[i]);
  if (!arranging && standardOrder) {
    const sections = new Map<DashboardWidgetMeta['group'], typeof widgets>();
    for (const card of widgets) {
      if (!card.widget || card.id === 'kpis') continue;
      const cards = sections.get(card.group) ?? [];
      cards.push(card);
      sections.set(card.group, cards);
    }
    return (
      <div className="flex min-w-0 flex-col gap-5">
        {widgets.find(({ id }) => id === 'kpis')?.widget}
        {showWelcome && <NoSalesYet />}
        {Array.from(sections, ([title, cards]) => {
          const sales = title === 'Sales performance';
          const customWidths = cards.some(({ id }) => layout.sizes[id]);
          return (
            <section key={title} aria-label={title} className="min-w-0">
              <div className="mb-2.5 flex items-center gap-3 text-base font-semibold tracking-tight text-foreground">
                {title}
                <span aria-hidden="true" className="h-px flex-1 bg-border-muted" />
              </div>
              <WidgetBoardGrid
                className={customWidths ? undefined : 'erp-dashboard-group'}
                data-quiet={(sales && !view.periodActive) || undefined}
                data-trends={
                  (sales && view.periodActive && ctx.charts && ctx.period !== 'today') || undefined
                }
              >
                {cards.map(({ widget }) => widget)}
              </WidgetBoardGrid>
            </section>
          );
        })}
      </div>
    );
  }

  return (
    <WidgetBoardGrid>
      {showWelcome && !arranging && <NoSalesYet />}
      {widgets.map(({ id, span, title, widget }, index) => {
        if (!arranging) return widget;
        return (
          <ArrangeCell
            key={id}
            id={id}
            title={title}
            icon={WIDGET_ICONS[id]}
            span={span}
            first={index === 0}
            last={index === shown.length - 1}
            onMove={(delta) => {
              // Step past hidden widgets so every press visibly moves it.
              const target = shown[index + delta];
              if (!target) return;
              updateLayout((current) =>
                placeWidget(current, id, current.order.indexOf(target) + (delta > 0 ? 1 : 0)),
              );
              announceMove(title, index + delta + 1, shown.length);
            }}
            onPlaceBefore={(dragged) =>
              updateLayout((current) => placeWidget(current, dragged, current.order.indexOf(id)))
            }
            onResize={(next) => updateLayout((current) => resizeWidget(current, id, next))}
            onHide={() => {
              updateLayout((current) => toggleWidget(current, id));
              announce(`${title} hidden. Bring it back from Customize.`);
            }}
          >
            {widget}
          </ArrangeCell>
        );
      })}
    </WidgetBoardGrid>
  );
}

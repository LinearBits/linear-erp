import { useEffect, useMemo, useRef, useState, type ReactNode, type RefObject } from 'react';
import {
  BarChart3Icon,
  BoxesIcon,
  CheckIcon,
  FilePlus2Icon,
  LayoutDashboardIcon,
  LayoutTemplateIcon,
  MoveIcon,
  MoreHorizontalIcon,
  PackagePlusIcon,
  Settings2Icon,
  ShieldAlertIcon,
  ShoppingCartIcon,
} from 'lucide-react';
import { Link } from 'react-router-dom';
import { Btn, chromeText, cn, focusRing, LiveButton, Skeleton } from '@linearbits/sdk/ui';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpMenu } from '@erp/components/ErpMenu';
import { KpiStripSkeleton } from '@erp/components/CommerceBlocks';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { useFocusRescue } from '@erp/components/focusRescue';
import { usePageKeys } from '@erp/components/pageKeys';
import { ErpEmpty, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import type { StudioQuickAction } from '@erp/components/StudioStatBar';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import {
  useErpBootstrap,
  useErpCan,
  useErpCurrency,
  useErpSession,
} from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { Segments } from '@erp/components/Segments';
import { dayRangeLabel, localIsoDay } from '@erp/kit/days';
import { formatCount } from '@erp/kit/format';
import { loadCompareSales, loadDashboard } from '../lib/data';
import {
  comparePeriods,
  COVER_PERIOD,
  DASHBOARD_PERIODS,
  DEFAULT_DASHBOARD_PERIOD,
  dashboardPeriod,
  serverComparison,
  shapeDashboard,
  type DashboardPeriod,
} from '../lib/dashboardData';
import { visibleWidgets } from '../lib/dashboardLayout';
import { salesReportLink } from '../lib/dashboardWidgets';
import { DashboardTemplatesDialog } from '../components/DashboardTemplatesDialog';
import { CustomWidgetsSection } from '@erp/components/customWidgets/CustomWidgetsSection';
import { MlInsightsPanel } from '@erp/components/charts/MlInsightsPanel';
import type { SalesContext } from '../components/SalesWidgets';
import { WidgetBoard } from '../components/WidgetBoard';
import { WidgetCatalogSheet } from '../components/WidgetCatalogSheet';
import { SPAN_CLASS, WidgetBoardGrid } from '@erp/components/customWidgets/WidgetFrame';
import { useAdvisors } from '../hooks/useAdvisors';
import { useDashboardDisplay } from '../hooks/useDashboardDisplay';
import { useDashboardLayout } from '../hooks/useDashboardLayout';
import { useModuleOn } from '../hooks/useModuleOn';
import { erpModulePath } from '@erp/erpPaths';

const PERIOD_VALUES = DASHBOARD_PERIODS.map((p) => p.value);
const FLAGS = ['0', '1'] as const;

function DashboardActions({ actions }: { readonly actions: readonly StudioQuickAction[] }) {
  const primary = actions.find((action) => action.primary);
  const other = actions.filter((action) => action !== primary);
  return (
    <nav aria-label="Dashboard quick actions" className="flex items-center gap-1.5">
      {primary?.to && (
        <ButtonLink
          to={primary.to}
          variant="primary"
          icon={<primary.icon aria-hidden="true" className="size-4" />}
        >
          {primary.label}
        </ButtonLink>
      )}
      <ErpMenu
        label="Dashboard actions"
        text="Actions"
        icon={<MoreHorizontalIcon aria-hidden="true" className="size-4" />}
      >
        {(close) => (
          <ul className="flex flex-col gap-0.5">
            {other.map(({ id, label, to, icon: Icon }) =>
              to ? (
                <li key={id}>
                  <Link
                    to={to}
                    onClick={close}
                    className={cn(
                      chromeText.sm,
                      focusRing,
                      'flex min-h-9 items-center gap-2.5 rounded-[var(--radius)] px-2.5 font-medium text-ink hover:bg-panel2 pointer-coarse:min-h-11',
                    )}
                  >
                    <Icon aria-hidden="true" className="size-4 text-ink3" strokeWidth={1.6} />
                    {label}
                  </Link>
                </li>
              ) : null,
            )}
          </ul>
        )}
      </ErpMenu>
    </nav>
  );
}

function LoadingBody({ figures }: { readonly figures: boolean }) {
  return (
    <ErpStack>
      {figures && <KpiStripSkeleton count={6} />}
      <WidgetBoardGrid role="status" aria-label="Loading the dashboard">
        <Skeleton className={cn('h-64', SPAN_CLASS.wide)} />
        <Skeleton className="h-64" />
      </WidgetBoardGrid>
    </ErpStack>
  );
}

function EmptyBoard({
  onCustomise,
  onTemplates,
  customiseRef,
}: {
  readonly onCustomise: () => void;
  readonly onTemplates: () => void;
  readonly customiseRef: RefObject<HTMLButtonElement | null>;
}) {
  return (
    <ErpEmpty
      className="py-6"
      illustration="empty-board"
      title="Your dashboard is empty"
      hint="Every widget is hidden. Pick the ones you want back, or start from a template."
      action={
        <div className="flex flex-wrap justify-center gap-2">
          <Btn ref={customiseRef} variant="primary" onClick={onCustomise}>
            Customize
          </Btn>
          <Btn onClick={onTemplates}>Use a template</Btn>
        </div>
      }
    />
  );
}

function ArrangeHint() {
  return (
    <p
      role="status"
      data-print="hide"
      className={cn(
        chromeText.sm,
        'flex flex-wrap items-center gap-2 rounded-[var(--radius)] border border-border-default bg-surface-100 px-3 py-2 text-foreground-light',
      )}
    >
      <MoveIcon aria-hidden="true" className="size-4 shrink-0 text-accent" strokeWidth={1.5} />
      Drag a widget by its bar to move it, or use its arrows. S, M and L set its width. Hidden
      widgets come back from Customize.
    </p>
  );
}

/** `/erp/dashboard`: the period's takings, best sellers, and what needs attention, arranged by the viewer. */
export default function DashboardPage() {
  const [period, setPeriodParam] = useQueryParam<DashboardPeriod>(
    'period',
    DEFAULT_DASHBOARD_PERIOD,
    { allowed: PERIOD_VALUES },
  );
  const [arrangeFlag, setArrangeFlag] = useQueryParam<(typeof FLAGS)[number]>('arrange', '0', {
    allowed: FLAGS,
  });
  const currency = useErpCurrency();
  const session = useErpSession();
  const bootstrap = useErpBootstrap();
  const can = useErpCan();
  const canSales = can('sales:view');
  const permissionsReady = session.status !== 'ready' || Boolean(bootstrap.data);
  const on = useModuleOn();
  const display = useDashboardDisplay();
  const [layout, updateLayout] = useDashboardLayout();
  const [customising, setCustomising] = useState(false);
  const [templating, setTemplating] = useState(false);
  const templatesRef = useRef<HTMLButtonElement>(null);
  const [templatesLink, setTemplatesLink] = useQueryParam<(typeof FLAGS)[number]>(
    'templates',
    '0',
    { allowed: FLAGS },
  );
  useEffect(() => {
    if (templatesLink !== '1') return;
    setTemplating(true);
    setTemplatesLink(null);
  }, [templatesLink, setTemplatesLink]);
  const [live, setLive] = useState(false);
  const shown = visibleWidgets(layout);
  const arranging = arrangeFlag === '1' && shown.length > 0;
  const strandedArrange = arrangeFlag === '1' && shown.length === 0;
  useEffect(() => {
    if (strandedArrange) setArrangeFlag(null);
  }, [strandedArrange, setArrangeFlag]);
  const boardRef = useRef<HTMLElement>(null);
  const customiseRef = useRef<HTMLButtonElement>(null);
  // A hidden widget's cell leaves the board: carry on from the hide button of
  // the one now in its place (or the last), else the empty board's Customise.
  useFocusRescue(boardRef, {
    rows: '[data-arrange-cell]',
    control: 'button[data-control="hide"]',
    fallback: customiseRef,
  });
  const today = localIsoDay();
  const resource = useErpResource(
    permissionsReady ? `dashboard:home:${period}:${canSales ? 1 : 0}:${today}` : null,
    (signal) => loadDashboard(period, signal, { includeSales: canSales }),
  );
  const advisors = useAdvisors(shown.includes('attention'));
  const view = useMemo(
    () => (resource.data ? shapeDashboard(resource.data, period, today) : null),
    [resource.data, period, today],
  );
  const sales = resource.data?.sales;
  const changes = display.comparisons && shown.includes('kpis');
  const compareResource = useErpResource(
    changes && sales && !sales.window && COVER_PERIOD[period]
      ? `dashboard:compare:${period}:${today}`
      : null,
    (signal) => loadCompareSales(period, signal),
  );
  const compare = useMemo(() => {
    const rows = compareResource.data?.daily_sales;
    return sales?.window
      ? serverComparison(sales)
      : rows && !compareResource.lastError && !compareResource.data?.comparison_failed
        ? comparePeriods(rows, dashboardPeriod(period).days, today)
        : null;
  }, [compareResource.data, compareResource.lastError, sales, period, today]);
  const setArranging = (next: boolean) => setArrangeFlag(next ? '1' : null, { push: true });
  const setPeriod = (next: DashboardPeriod) => setPeriodParam(next, { push: true });

  const ctx: SalesContext | null = view && {
    view,
    period,
    currency,
    windowLabel:
      period === 'today' && !view.exactWindow
        ? 'Today'
        : dayRangeLabel(view.window.from, view.window.to),
    reportLink:
      on(['reports']) && can('reports:view')
        ? salesReportLink(period, view.window.from, view.window.to, view.exactWindow)
        : undefined,
    posSalesLink:
      on(['pos']) && on(['sales']) && can('sales:view') ? erpModulePath('pos', 'sales') : undefined,
    charts: display.charts,
    comparisons: display.comparisons,
    setPeriod,
  };

  const refresh = () => {
    resource.reload();
    compareResource.reload();
    if (shown.includes('attention')) advisors.reload();
    invalidateErpResources('dashboard:widget:');
    invalidateErpResources('dashboard:custom:');
  };

  const quickActions: StudioQuickAction[] = [
    ...(on(['pos']) && can('sale:create')
      ? [
          {
            id: 'sell',
            label: 'Open till',
            icon: ShoppingCartIcon,
            to: erpModulePath('pos', 'sell'),
            primary: true,
          },
        ]
      : []),
    ...(on(['sales']) && can('quotations:create')
      ? [
          {
            id: 'doc',
            label: 'New document',
            icon: FilePlus2Icon,
            to: erpModulePath('sales', 'compose'),
          },
        ]
      : []),
    ...(on(['catalog']) && can('product:create')
      ? [
          {
            id: 'product',
            label: 'Add product',
            icon: PackagePlusIcon,
            to: `${erpModulePath('catalog', 'products')}?new=1`,
          },
        ]
      : []),
    ...(on(['inventory']) && can('stocklevel:edit')
      ? [
          {
            id: 'adjust',
            label: 'Adjust stock',
            icon: BoxesIcon,
            to: erpModulePath('inventory', 'adjust'),
          },
        ]
      : []),
    ...(on(['reports']) && can('reports:view')
      ? [{ id: 'reports', label: 'Reports', icon: BarChart3Icon, to: erpModulePath('reports', '') }]
      : []),
    {
      id: 'advisors',
      label: 'Advisors',
      icon: ShieldAlertIcon,
      to: erpModulePath('dashboard', 'advisors'),
    },
  ];

  let body: ReactNode;
  if (shown.length === 0) {
    body = (
      <EmptyBoard
        onCustomise={() => setCustomising(true)}
        onTemplates={() => setTemplating(true)}
        customiseRef={customiseRef}
      />
    );
  } else if (ctx) {
    body = (
      <ErpStack tight ref={arranging ? boardRef : undefined}>
        {arranging && <ArrangeHint />}
        <WidgetBoard
          ctx={ctx}
          compare={compare}
          compareRead={
            sales?.comparison_failed
              ? { lastError: 'Refresh to retry the comparison.', reload: resource.reload }
              : compareResource
          }
          advisors={advisors}
          layout={layout}
          updateLayout={updateLayout}
          arranging={arranging}
        />
      </ErpStack>
    );
  } else if (resource.error) {
    body = <LoadFailed what="the dashboard" error={resource.error} onRetry={resource.reload} />;
  } else {
    body = <LoadingBody figures={shown.includes('kpis')} />;
  }

  const hiddenCount = layout.hidden.length;
  usePageKeys({ r: { run: refresh, label: 'Refresh dashboard' } });
  return (
    <ErpPage
      size="full"
      icon={LayoutDashboardIcon}
      eyebrow="Overview"
      title="Dashboard"
      description="Sales, stock and outstanding invoices"
      actions={
        <>
          <DashboardActions actions={quickActions} />
          <LiveButton
            live={live}
            onToggle={setLive}
            onRefresh={refresh}
            refreshOnStart={false}
            intervalMs={30_000}
            label={live ? 'Live (30s)' : 'Live'}
            className="text-[12px]"
          />
          <RefreshButton
            loading={
              resource.loading ||
              compareResource.loading ||
              (shown.includes('attention') && advisors.loading)
            }
            onClick={refresh}
            updatedAt={resource.updatedAt}
          />
        </>
      }
    >
      <ErpStack tight>
        <ErpToolbar
          label="Dashboard controls"
          sticky
          stickyFrom="lg"
          className="gap-y-1.5 lg:px-2 lg:py-1"
          print="params"
          start={
            <>
              <Segments
                label="Period"
                options={DASHBOARD_PERIODS}
                value={period}
                onChange={setPeriod}
              />
              {ctx && (
                <span className={cn(chromeText.xs, 'text-ink3')}>
                  {ctx.windowLabel}
                  {view?.window.timezone && ` · ${view.window.timezone}`}
                </span>
              )}
            </>
          }
          end={
            <div className="flex flex-wrap items-center gap-0.5">
              <Btn
                variant={arranging ? 'primary' : 'quiet'}
                size="sm"
                icon={
                  arranging ? <CheckIcon className="size-3.5" /> : <MoveIcon className="size-3.5" />
                }
                aria-pressed={arranging}
                onClick={() => setArranging(!arranging)}
                disabled={shown.length === 0}
              >
                {arranging ? 'Done arranging' : 'Arrange'}
              </Btn>
              <Btn
                ref={templatesRef}
                variant="quiet"
                size="sm"
                icon={<LayoutTemplateIcon className="size-3.5" />}
                aria-haspopup="dialog"
                onClick={() => setTemplating(true)}
              >
                Templates
              </Btn>
              <Btn
                variant="quiet"
                size="sm"
                icon={<Settings2Icon className="size-3.5" />}
                onClick={() => setCustomising(true)}
                aria-haspopup="dialog"
                aria-label={
                  hiddenCount > 0
                    ? `Customize the dashboard (${formatCount(hiddenCount)} hidden)`
                    : 'Customize the dashboard'
                }
              >
                Customize
                <span
                  dir="ltr"
                  title={`${shown.length} of ${shown.length + hiddenCount} widgets shown`}
                  className={cn(
                    chromeText.xs,
                    'ms-1 hidden font-normal text-ink3 tabular-nums xl:inline',
                  )}
                >
                  {formatCount(shown.length)}/{formatCount(shown.length + hiddenCount)} widgets
                </span>
              </Btn>
            </div>
          }
        />
        {ctx && (resource.lastError || resource.data?.partial || view?.inconsistentWindows) && (
          <LoadFailed
            quiet
            what={resource.lastError ? 'the latest dashboard figures' : 'some dashboard figures'}
            error={
              resource.lastError
                ? 'Showing the last loaded figures.'
                : view?.inconsistentWindows
                  ? 'Some reads use a different company period. Refresh to align them.'
                  : undefined
            }
            onRetry={resource.reload}
          />
        )}
        {body}
        <MlInsightsPanel title="ML insights" />
        <CustomWidgetsSection period={period} currency={currency} />
      </ErpStack>
      <WidgetCatalogSheet
        open={customising}
        onClose={() => setCustomising(false)}
        layout={layout}
        onChange={updateLayout}
        display={display}
        onTemplates={() => {
          setCustomising(false);
          setTemplating(true);
        }}
      />
      <DashboardTemplatesDialog
        open={templating}
        onClose={() => setTemplating(false)}
        board={{ layout, updateLayout, period, setPeriod, display }}
        viewer={{ can, on, hasChecks: advisors.pending || advisors.checks.length > 0 }}
        canConfigure={can('settings:configure')}
        restoreFocusTo={templatesRef}
      />
    </ErpPage>
  );
}

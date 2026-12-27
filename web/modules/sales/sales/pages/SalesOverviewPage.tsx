import { useMemo } from 'react';
import {
  AlarmClockIcon,
  ReceiptTextIcon,
  ScrollTextIcon,
  TargetIcon,
  TrendingUpIcon,
  UsersIcon,
} from 'lucide-react';
import { EmptyState, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { addDays, dayRangeLabel, localIsoDay } from '@erp/kit/days';
import { formatCount, formatMoney } from '@erp/kit/format';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { ButtonLink } from '@erp/components/ButtonLink';
import { TrendChart } from '@erp/components/charts/TrendChart';
import { ErpPage } from '@erp/components/ErpPage';
import { CustomWidgetsSection } from '@erp/components/customWidgets/CustomWidgetsSection';
import { NewButton } from '@erp/components/NewButton';
import { ErpColumns, ErpSection, ErpStack } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { LoadFailed as SectionLoadFailed } from '@erp/components/HubParts';
import { Segments } from '@erp/components/Segments';
import { StudioQuickActions, type StudioQuickAction } from '@erp/components/StudioStatBar';
import { KpiStripSkeleton, LoadFailed, SeeAll } from '@erp/components/CommerceBlocks';
import {
  funnelSteps,
  grainFor,
  invoicedTrend,
  latestDocuments,
  overdueAging,
  overdueInvoices,
  sumOf,
  topCustomers,
  winRate,
} from '../lib/overview';
import { BILLED_PAGE, BILLED_PAGES } from '../lib/overviewLoad';
import { FootNote, HeaderNote } from '../components/layout';
import { SalesKpis } from '../components/OverviewKpis';
import { PastDuePanel } from '../components/PastDuePanel';
import {
  CommercialSnapshot,
  FunnelList,
  LatestDocuments,
  SalesToolLinks,
  TopCustomerList,
} from '../components/OverviewLists';
import { useOverviewLoads } from '../components/useOverviewLoads';

type Span = '30' | '90' | '365';
const SPANS: readonly Span[] = ['30', '90', '365'];
const WINDOWS: readonly { value: Span; label: string }[] = [
  { value: '30', label: '30 days' },
  { value: '90', label: '90 days' },
  { value: '365', label: '12 months' },
];
const WIDE_LEFT = 'minmax(0, 3fr) minmax(0, 2fr)';

/**
 * `/erp/sales`: the sales overview (linear-erp `registerSalesDashboardWidgets`
 * and the sales lists' KPI strips): what is in the pipeline, how quotes turn
 * into orders, invoices, and payments, what was billed and to whom, and what
 * is past due.
 */
export default function SalesOverviewPage() {
  const can = useErpCan();
  const currency = useErpCurrency();
  const money = (value: number) => formatMoney(value, currency);
  const compact = (value: number) => formatMoney(value, currency, true);
  const [span, setSpan] = useQueryParam<Span>('window', '90', { allowed: SPANS });
  const days = Number(span);
  const today = localIsoDay();
  const from = addDays(today, -(days - 1));
  const windowLabel = dayRangeLabel(from, today);
  const {
    quotesOn,
    ordersOn,
    invoicesOn,
    quotes,
    orders,
    billed,
    unpaid,
    orderMetrics,
    quoteMetrics,
    recentTillSales,
    updatedAt,
    refresh,
  } = useOverviewLoads(from);

  const grain = grainFor(days);
  const trend = useMemo(
    () => (billed.data ? invoicedTrend(billed.data.rows, from, today, grain) : []),
    [billed.data, from, today, grain],
  );
  const leaders = useMemo(() => (billed.data ? topCustomers(billed.data.rows) : []), [billed.data]);
  const unpaidRows = useMemo(() => unpaid.data?.items ?? [], [unpaid.data]);
  const aging = useMemo(() => overdueAging(unpaidRows, today), [unpaidRows, today]);
  const overdueRows = useMemo(() => overdueInvoices(unpaidRows, today), [unpaidRows, today]);
  const overdueTotal = aging.reduce((sum, bucket) => sum + bucket.amount, 0);
  const outstanding = useMemo(() => sumOf(unpaidRows, 'balance_due'), [unpaidRows]);
  const billedTotal = useMemo(() => (billed.data ? sumOf(billed.data.rows) : 0), [billed.data]);
  const stepSources = {
    quoted: quotesOn && quotes,
    won: quotesOn && quotes,
    ordered: ordersOn && orders,
    invoiced: invoicesOn && billed,
    paid: invoicesOn && billed,
  };
  const steps = funnelSteps({
    quoted: quotes.data?.quoted ?? 0,
    won: quotes.data?.won ?? 0,
    ordered: orders.data?.ordered ?? 0,
    invoiced: billed.data?.total ?? 0,
    paid: billed.data?.paid ?? 0,
  }).filter((step) => {
    const source = stepSources[step.key];
    return source && source.data !== undefined;
  });
  const tillSales = recentTillSales.data?.sales ?? recentTillSales.data?.items ?? [];

  const latest = useMemo(
    () =>
      latestDocuments([
        { kind: 'quotation', rows: quotes.data?.latest ?? [], dateKey: 'created_at' },
        { kind: 'order', rows: orders.data?.latest ?? [], dateKey: 'order_date' },
        { kind: 'invoice', rows: billed.data?.latest ?? [], dateKey: 'invoice_date' },
      ]),
    [quotes.data, orders.data, billed.data],
  );
  const documentLoads = [
    quotesOn ? quotes : null,
    ordersOn ? orders : null,
    invoicesOn ? billed : null,
  ].filter((load) => load !== null);
  const latestLoading = documentLoads.some((load) => load.loading && !load.data);
  const latestFailed = documentLoads.filter((load) => load.error !== null);

  const firstLoad =
    documentLoads.length > 0 && documentLoads.every((read) => !read.data && !read.error);
  const figureCount = Number(quotesOn || ordersOn) + Number(quotesOn) + (invoicesOn ? 4 : 0);
  const reading = quotes.loading || orders.loading || billed.loading || unpaid.loading;
  const windowNote = <HeaderNote>{windowLabel}</HeaderNote>;
  const billedFailed = billed.error !== null && !billed.data;

  return (
    <ErpPage
      size="large"
      icon={TrendingUpIcon}
      eyebrow="Sales"
      title="Sales overview"
      description="What is in the pipeline, how quotes become orders, invoices, and payments, and what customers still owe."
      actions={
        <>
          <Segments<Span>
            label="Window"
            value={span}
            onChange={(next) => setSpan(next, { push: true })}
            options={WINDOWS}
          />
          <RefreshButton loading={reading} onClick={refresh} updatedAt={updatedAt} />
          {can('quotations:create') && (
            <NewButton noun="document" to={erpModulePath('sales', 'compose')} />
          )}
        </>
      }
    >
      <ErpStack>
        <StudioQuickActions
          label="Sales quick actions"
          actions={
            [
              ...(can('quotations:create')
                ? [
                    {
                      id: 'new-doc',
                      label: 'New quote / order',
                      icon: ScrollTextIcon,
                      to: erpModulePath('sales', 'compose'),
                      primary: true,
                    },
                  ]
                : []),
              ...(can('sale:create')
                ? [
                    {
                      id: 'pos',
                      label: 'Open till',
                      icon: ReceiptTextIcon,
                      to: erpModulePath('pos', 'sell'),
                    },
                  ]
                : []),
              ...(quotesOn
                ? [
                    {
                      id: 'pipeline',
                      label: 'Pipeline',
                      icon: TargetIcon,
                      to: erpModulePath('sales', 'pipeline'),
                    },
                  ]
                : []),
              ...(ordersOn
                ? [
                    {
                      id: 'promising',
                      label: 'Order promising',
                      icon: AlarmClockIcon,
                      to: erpModulePath('sales', 'promising'),
                    },
                  ]
                : []),
              ...(can('customers:view')
                ? [
                    {
                      id: 'customers',
                      label: 'Customers',
                      icon: UsersIcon,
                      to: erpModulePath('customers', ''),
                    },
                  ]
                : []),
            ] satisfies StudioQuickAction[]
          }
        />
        {quotes.error && (
          <LoadFailed
            what="quotations"
            error={quotes.error}
            onRetry={quotes.reload}
            quiet={quotes.data !== undefined}
          />
        )}
        {orders.error && (
          <LoadFailed
            what="sales orders"
            error={orders.error}
            onRetry={orders.reload}
            quiet={orders.data !== undefined}
          />
        )}
        {billed.error && (
          <LoadFailed
            what="invoices"
            error={billed.error}
            onRetry={billed.reload}
            quiet={billed.data !== undefined}
          />
        )}

        {figureCount === 0 ? null : firstLoad ? (
          <KpiStripSkeleton count={figureCount} />
        ) : (
          <SalesKpis
            reads={{ quotes, orders, billed, unpaid }}
            figures={{
              pipelineValue: sumOf(quotes.data?.open ?? []) + sumOf(orders.data?.open ?? []),
              openQuotes: quotes.data?.openTotal ?? 0,
              openOrders: orders.data?.openTotal ?? 0,
              sampledPipeline:
                (quotes.data?.openTotal ?? 0) > (quotes.data?.open.length ?? 0) ||
                (orders.data?.openTotal ?? 0) > (orders.data?.open.length ?? 0),
              billedTotal,
              billedInvoices: billed.data?.total ?? 0,
              billedRead: billed.data?.rows.length ?? 0,
              billedSpark: trend.length > 1 ? trend.map((p) => p.value) : undefined,
              outstanding,
              unpaidInvoices: unpaid.data?.total ?? 0,
              unpaidSampled: (unpaid.data?.total ?? 0) > unpaidRows.length,
              overdueTotal,
              overdueCount: overdueRows.length,
              win: quotes.data ? winRate(quotes.data.won, quotes.data.lost) : null,
              won: quotes.data?.won ?? 0,
              lost: quotes.data?.lost ?? 0,
            }}
            windowLabel={windowLabel}
            money={money}
            quotesOn={quotesOn}
            ordersOn={ordersOn}
            invoicesOn={invoicesOn}
            busy={reading}
          />
        )}

        {documentLoads.length > 0 && (
          <ErpColumns template={invoicesOn ? WIDE_LEFT : 'minmax(0, 1fr)'}>
            {invoicesOn && (
              <ErpSection
                title="Invoiced"
                icon={ReceiptTextIcon}
                actions={windowNote}
                padded
                landmark
                resetKeys={[span]}
              >
                {billedFailed ? (
                  <SectionLoadFailed
                    title="Invoices did not load"
                    onRetry={billed.reload}
                    bare
                    quiet
                  />
                ) : billed.loading && !billed.data ? (
                  <Skeleton className="h-48 w-full" />
                ) : billedTotal > 0 ? (
                  <TrendChart
                    points={trend}
                    title={`Invoiced per ${grain}, ${windowLabel}`}
                    description={`Issued sales invoices by ${grain}, ${money(billedTotal)} in all.`}
                    valueLabel="Invoiced"
                    formatValue={money}
                    formatAxis={compact}
                  />
                ) : (
                  <EmptyState
                    className="py-8"
                    icon={<ReceiptTextIcon />}
                    title="Nothing invoiced in this window"
                    hint="Create an invoice from a confirmed order, or issue a draft invoice."
                    action={
                      ordersOn ? (
                        <ButtonLink to={`${erpModulePath('sales', 'orders')}?status=confirmed`}>
                          Orders to invoice
                        </ButtonLink>
                      ) : undefined
                    }
                  />
                )}
                {billed.data?.capped && (
                  <FootNote className="mt-2">
                    {`Drawn from the latest ${formatCount(BILLED_PAGE * BILLED_PAGES)} invoices of ${formatCount(billed.data.total)}.`}
                  </FootNote>
                )}
              </ErpSection>
            )}

            <ErpSection
              title="Quote to cash"
              icon={TargetIcon}
              actions={windowNote}
              padded
              landmark
              resetKeys={[span]}
            >
              {steps.length > 0 ? (
                <FunnelList steps={steps} />
              ) : latestLoading ? (
                <Skeleton className="h-32 w-full" />
              ) : (
                <FootNote>
                  Sales figures are unavailable. Try again using the controls above.
                </FootNote>
              )}
            </ErpSection>
          </ErpColumns>
        )}

        {invoicesOn && (
          <ErpColumns>
            <ErpSection
              title="Top customers"
              icon={UsersIcon}
              count={billed.data ? leaders.length : undefined}
              actions={<SeeAll to={erpModulePath('customers', 'directory')}>All customers</SeeAll>}
              bodyClassName="p-1.5"
              landmark
              resetKeys={[span]}
            >
              {billedFailed ? (
                <SectionLoadFailed
                  title="Invoices did not load"
                  onRetry={billed.reload}
                  bare
                  quiet
                />
              ) : billed.loading && !billed.data ? (
                <Skeleton className="m-1.5 h-32" />
              ) : leaders.length === 0 ? (
                <EmptyState
                  className="py-6"
                  icon={<UsersIcon />}
                  title="No billed customers in this window"
                  hint="Customers appear here once their invoices are issued."
                  action={
                    <ButtonLink to={`${erpModulePath('sales', 'invoices')}?status=draft`}>
                      Draft invoices
                    </ButtonLink>
                  }
                />
              ) : (
                <TopCustomerList leaders={leaders} money={money} />
              )}
            </ErpSection>

            <ErpSection
              title="Past due"
              icon={AlarmClockIcon}
              count={unpaid.data ? overdueRows.length : undefined}
              actions={<SeeAll to={erpModulePath('finance', 'ar-aging')}>Receivables aging</SeeAll>}
              padded
              bodyClassName="flex flex-col gap-[var(--erp-gap,0.5rem)]"
              landmark
            >
              <PastDuePanel
                unpaid={unpaid}
                aging={aging}
                rows={overdueRows}
                today={today}
                currency={currency}
                compact={compact}
              />
            </ErpSection>
          </ErpColumns>
        )}

        <ErpColumns template={WIDE_LEFT}>
          <ErpSection
            title="Latest documents"
            icon={ScrollTextIcon}
            count={
              latestLoading || (latest.length === 0 && latestFailed.length > 0)
                ? undefined
                : latest.length
            }
            bodyClassName="p-1.5"
            landmark
          >
            <LatestDocuments
              items={latest}
              currency={currency}
              loading={latestLoading}
              onRetry={
                latestFailed.length > 0
                  ? () => {
                      for (const load of latestFailed) load.reload();
                    }
                  : undefined
              }
              canCompose={can('quotations:create')}
            />
          </ErpSection>

          <ErpSection title="Sales tools" bodyClassName="p-2">
            <SalesToolLinks can={can} />
          </ErpSection>

          {(orderMetrics.data || quoteMetrics.data || recentTillSales.data) && (
            <ErpSection
              title="Live commercial snapshot"
              actions={<SeeAll to={erpModulePath('pos', 'sales')}>All till sales</SeeAll>}
              padded
            >
              <CommercialSnapshot
                orders={orderMetrics.data ?? undefined}
                quotes={quoteMetrics.data ?? undefined}
                sales={tillSales}
                money={money}
              />
            </ErpSection>
          )}
        </ErpColumns>

        <CustomWidgetsSection dashboardKey="sales" currency={currency} />
      </ErpStack>
    </ErpPage>
  );
}
